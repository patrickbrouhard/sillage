package mcp

import (
	"context"
	_ "embed"
	"errors"
	"strconv"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/patrickbrouhard/sillage/internal/auth"
	"github.com/patrickbrouhard/sillage/internal/note"
	"github.com/patrickbrouhard/sillage/internal/transcript"
	"github.com/patrickbrouhard/sillage/internal/video"
)

// Writers réunit uniquement les mutations explicitement exposées aux intégrations.
type Writers struct {
	Videos interface {
		AddVideo(context.Context, string) (video.AddVideoResult, error)
	}
	Transcripts interface {
		Ensure(context.Context, video.VideoID, video.VideoSourceID) (transcript.Result, bool, error)
	}
	Tags interface {
		Add(context.Context, video.VideoID, []string) ([]video.Tag, error)
	}
	Notes interface {
		Save(context.Context, video.VideoID, string, int64) (note.SaveResult, error)
	}
}

type importArgs struct {
	URL string `json:"url"`
}
type importReceipt struct {
	VideoID  video.VideoID       `json:"video_id"`
	SourceID video.VideoSourceID `json:"source_id"`
	Created  bool                `json:"created"`
}
type sourceArgs struct {
	VideoID  video.VideoID       `json:"video_id"`
	SourceID video.VideoSourceID `json:"source_id"`
}
type acquisitionReceipt struct {
	VideoID       video.VideoID       `json:"video_id"`
	SourceID      video.VideoSourceID `json:"source_id"`
	TranscriptID  int64               `json:"transcript_id"`
	Language      string              `json:"language"`
	Provenance    string              `json:"provenance"`
	LastFetchedAt string              `json:"last_fetched_at"`
	Status        string              `json:"status"`
}
type tagArgs struct {
	VideoID video.VideoID `json:"video_id"`
	Names   []string      `json:"names"`
}
type tagReceipt struct {
	VideoID video.VideoID `json:"video_id"`
	Tags    []tagDTO      `json:"tags"`
}
type noteArgs struct {
	VideoID  video.VideoID `json:"video_id"`
	Content  string        `json:"content_md"`
	Revision int64         `json:"expected_revision"`
}
type noteReceipt struct {
	VideoID   video.VideoID `json:"video_id"`
	Revision  int64         `json:"revision"`
	Created   bool          `json:"created"`
	UpdatedAt string        `json:"updated_at"`
}

// noteSyntax est également exercé par le parseur Markdown du frontend.
//
//go:embed note_syntax.md
var noteSyntax string

const createNote = "mcp:note:create"
const replaceNote = "mcp:note:replace"
const noteBudget = 1 << 20

var errNoteCreateDenied = errors.New("note creation not permitted")
var errNoteReplaceDenied = errors.New("note replacement not permitted")

// noteJSONBytes compte les octets du JSON compact produit par JSON.stringify dans l'éditeur.
func noteJSONBytes(content string, revision int64) int {
	size := len(`{"content_md":"","expected_revision":}`) + len(strconv.FormatInt(revision, 10)) + len(content)
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '"', '\\', '\b', '\f', '\r', '\n', '\t':
			size++
		default:
			if content[i] < 32 {
				size += 5
			}
		}
	}
	return size
}

// addWrites construit le catalogue propre aux droits vérifiés sur la requête.
func (h *Handler) addWrites(server *sdk.Server, w Writers, key auth.APIKey) {
	if key.Allows("mcp:video:add") {
		register(server, h, "add_video", "Import metadata for one YouTube URL. Returns the matching Sillage source even for an existing video.", positiveIDs, func(ctx context.Context, in importArgs) (importReceipt, error) {
			r, err := w.Videos.AddVideo(ctx, in.URL)
			return importReceipt{r.Video.ID, r.SourceID, r.Created}, err
		})
	}
	if key.Allows("mcp:transcript:ensure") {
		register(server, h, "ensure_transcript", "Reuse readable local captions or acquire the original automatic track. Read the text with get_transcript.", positiveIDs, func(ctx context.Context, in sourceArgs) (acquisitionReceipt, error) {
			r, fetched, err := w.Transcripts.Ensure(ctx, in.VideoID, in.SourceID)
			t := r.Transcript
			status := "already_available"
			if fetched {
				status = "fetched"
			}
			return acquisitionReceipt{
				VideoID:       in.VideoID,
				SourceID:      in.SourceID,
				TranscriptID:  int64(t.ID),
				Language:      t.Language,
				Provenance:    t.Provenance,
				LastFetchedAt: utc(t.LastFetchedAt),
				Status:        status,
			}, err
		})
	}
	if key.Allows("mcp:tags:add") {
		register(server, h, "add_tags", "Add direct tags atomically. Supply names such as tech and python without hashtag formatting.", func(s *jsonschema.Schema) {
			positiveIDs(s)
			s.Properties["names"].MinItems = ptr(1)
			s.Properties["names"].MaxItems = ptr(32)
		}, func(ctx context.Context, in tagArgs) (tagReceipt, error) {
			names, err := video.NormalizeTagNames(in.Names)
			if err != nil {
				return tagReceipt{}, err
			}
			tags, err := w.Tags.Add(ctx, in.VideoID, in.Names)
			if err != nil {
				return tagReceipt{}, err
			}
			byKey := make(map[string]tagDTO, len(tags))
			for _, t := range tags {
				n, _ := video.NormalizeTagName(t.Name)
				byKey[n.Key] = tagDTO{t.ID, t.Name}
			}
			result := tagReceipt{VideoID: in.VideoID}
			for _, n := range names {
				result.Tags = append(result.Tags, byKey[n.Key])
			}
			return result, nil
		})
	}
	canCreate, canReplace := key.Allows(createNote), key.Allows(replaceNote)
	if canCreate || canReplace {
		usage := "This key can create a missing note with expected_revision 0 or replace an existing note with its current positive revision."
		if !canReplace {
			usage = "This key can only create a missing note with expected_revision 0. Existing notes cannot be replaced with this key."
		} else if !canCreate {
			usage = "This key can only replace an existing note with its current positive expected_revision. Creating a missing note requires a different permission."
		}
		register(server, h, "save_note", "Save complete Markdown. "+usage+" Reread the note on conflict or uncertain outcome.", func(s *jsonschema.Schema) {
			positiveIDs(s)
			r := s.Properties["expected_revision"]
			r.Minimum = ptr(0.0)
			r.Description = usage
			s.Properties["content_md"].Description = noteSyntax
		}, func(ctx context.Context, in noteArgs) (noteReceipt, error) {
			if noteJSONBytes(in.Content, in.Revision) > noteBudget {
				return noteReceipt{}, video.ErrInvalidInput
			}
			if in.Revision == 0 && !canCreate {
				return noteReceipt{}, errNoteCreateDenied
			}
			if in.Revision > 0 && !canReplace {
				return noteReceipt{}, errNoteReplaceDenied
			}
			r, err := w.Notes.Save(ctx, in.VideoID, in.Content, in.Revision)
			return noteReceipt{in.VideoID, r.Note.Revision, r.Created, utc(r.Note.UpdatedAt)}, err
		}, func(s *jsonschema.Schema) {
			r := s.Properties["expected_revision"]
			if !canReplace {
				r.Maximum = ptr(0.0)
			}
			if !canCreate {
				r.Minimum = ptr(1.0)
			}
		})
	}
}
