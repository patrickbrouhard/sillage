package mcp

import (
	"context"
	"encoding/json"

	"github.com/google/jsonschema-go/jsonschema"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	libraryapp "github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/video"
)

// LibraryReader consulte les mêmes sélections paginées que REST.
type LibraryReader interface {
	Browse(context.Context, libraryapp.Query) (libraryapp.Page, error)
}

// CatalogReader découvre les identifiants locaux et leurs associations vidéo.
type CatalogReader interface {
	DiscoverTags(context.Context, string, int64) (video.CatalogPage[video.TagDiscovery], error)
	DiscoverPublishers(context.Context, string, int64) (video.CatalogPage[video.PublisherDiscovery], error)
}

type listVideosInput struct {
	TagIDs        []video.TagID      `json:"tag_ids,omitempty"`
	PublisherID   *video.PublisherID `json:"publisher_id,omitempty"`
	HasMedia      *bool              `json:"has_media,omitempty"`
	HasTranscript *bool              `json:"has_transcript,omitempty"`
	HasNote       *bool              `json:"has_note,omitempty"`
	Sort          libraryapp.Sort    `json:"sort,omitempty"`
	Page          int64              `json:"page,omitempty"`
}

type catalogInput struct {
	Query string `json:"query,omitempty"`
	Page  int64  `json:"page,omitempty"`
}

type listPageDTO[T any] struct {
	Items    []T   `json:"items"`
	Page     int64 `json:"page"`
	PageSize int   `json:"page_size"`
	Total    int64 `json:"total"`
	HasMore  bool  `json:"has_more"`
}

type libraryVideoDTO struct {
	ID            video.VideoID      `json:"id"`
	CreatedAt     string             `json:"created_at"`
	Sources       []librarySourceDTO `json:"sources"`
	Tags          []tagDTO           `json:"tags"`
	HasMedia      bool               `json:"has_media"`
	HasTranscript bool               `json:"has_transcript"`
	HasNote       bool               `json:"has_note"`
}

type librarySourceDTO struct {
	ID            video.VideoSourceID  `json:"id"`
	Provider      string               `json:"provider"`
	Title         string               `json:"title"`
	DurationMS    *int64               `json:"duration_ms"`
	Publisher     *libraryPublisherDTO `json:"publisher"`
	HasMedia      bool                 `json:"has_media"`
	HasTranscript bool                 `json:"has_transcript"`
}

type libraryPublisherDTO struct {
	ID         video.PublisherID `json:"id"`
	Provider   string            `json:"provider"`
	ExternalID string            `json:"external_id"`
	Name       *string           `json:"name"`
}

type publisherDiscoveryDTO struct {
	libraryPublisherDTO
	VideoCount int64 `json:"video_count"`
}

type tagDiscoveryDTO struct {
	tagDTO
	VideoCount int64 `json:"video_count"`
}

func libraryPublisherOutput(p video.Publisher) libraryPublisherDTO {
	out := libraryPublisherDTO{ID: p.ID, Provider: p.Provider, ExternalID: p.ExternalID}
	if p.Name != "" {
		out.Name = ptr(p.Name)
	}
	return out
}

// libraryOutput adapte le résumé commun sans projeter les miniatures ni chemins locaux.
func libraryOutput(page libraryapp.Page) listPageDTO[libraryVideoDTO] {
	items := make([]libraryVideoDTO, 0, len(page.Items))
	for _, item := range page.Items {
		out := libraryVideoDTO{
			ID: item.ID, CreatedAt: utc(item.CreatedAt), Tags: tagsDTO(item.Tags),
			Sources:  make([]librarySourceDTO, 0, len(item.Sources)),
			HasMedia: item.HasMedia, HasTranscript: item.HasTranscript, HasNote: item.HasNote,
		}
		for _, source := range item.Sources {
			var publisher *libraryPublisherDTO
			if source.Publisher != nil {
				publisher = ptr(libraryPublisherOutput(*source.Publisher))
			}
			out.Sources = append(out.Sources, librarySourceDTO{
				ID: source.ID, Provider: source.Provider, Title: source.Title,
				DurationMS: source.DurationMS, Publisher: publisher,
				HasMedia: source.HasMedia, HasTranscript: source.HasTranscript,
			})
		}
		items = append(items, out)
	}
	return listPageDTO[libraryVideoDTO]{items, page.Number, libraryapp.PageSize, page.Total, page.HasMore()}
}

// setSchemaType exclut null pour les propriétés facultatives et les éléments de tableau.
func setSchemaType(property *jsonschema.Schema, kind string) {
	property.Type, property.Types = kind, nil
}

func listPageInput(schema *jsonschema.Schema, max int64) {
	page := schema.Properties["page"]
	page.Minimum = ptr(1.0)
	page.Maximum = ptr(float64(max))
	page.Default = json.RawMessage("1")
}

func catalogPageInput(schema *jsonschema.Schema) {
	listPageInput(schema, video.MaxCatalogPage)
	schema.Properties["query"].Description = "Optional literal substring, at most 200 Unicode code points after trimming whitespace."
}

func (h *Handler) addLibraryTools(server *sdk.Server, readers Readers) {
	register(server, h, "list_videos",
		"Browse local videos, 24 per page. All selected direct tags and other criteria are combined with AND. Publisher matches any associated source. Sort defaults to newest (recently added), and title/duration refer to the first returned source. Media and transcripts indicate stored records, without checking files. Source flags identify explicit provenance; media can also exist only at video level. has_note=false includes saved blank notes; use get_note to determine the revision before writing."+dataWarning,
		func(schema *jsonschema.Schema) {
			listPageInput(schema, libraryapp.MaxPage)
			properties := schema.Properties
			setSchemaType(properties["tag_ids"], "array")
			setSchemaType(properties["tag_ids"].Items, "integer")
			properties["tag_ids"].Items.Minimum = ptr(1.0)
			properties["tag_ids"].MaxItems = ptr(libraryapp.MaxTags)
			setSchemaType(properties["publisher_id"], "integer")
			properties["publisher_id"].Minimum = ptr(1.0)
			for _, name := range []string{"has_media", "has_transcript", "has_note"} {
				setSchemaType(properties[name], "boolean")
			}
			properties["sort"].Enum = []any{
				string(libraryapp.Newest), string(libraryapp.Oldest), string(libraryapp.TitleAsc), string(libraryapp.TitleDesc), string(libraryapp.DurationAsc), string(libraryapp.DurationDesc),
			}
			properties["sort"].Default = json.RawMessage(`"newest"`)
		},
		func(ctx context.Context, in listVideosInput) (listPageDTO[libraryVideoDTO], error) {
			page, err := readers.Library.Browse(ctx, libraryapp.Query{
				TagIDs: in.TagIDs, PublisherID: in.PublisherID,
				HasMedia: in.HasMedia, HasTranscript: in.HasTranscript, HasNote: in.HasNote,
				Sort: in.Sort, Page: in.Page,
			})
			return libraryOutput(page), err
		})
	register(server, h, "list_tags",
		"Discover local tags including unused ones. 50 per page. Literal substring uses canonical Unicode case folding with significant accents. Exact matches precede prefixes and other matches. Counts describe direct video associations."+dataWarning,
		catalogPageInput,
		func(ctx context.Context, in catalogInput) (listPageDTO[tagDiscoveryDTO], error) {
			page, err := readers.Catalog.DiscoverTags(ctx, in.Query, in.Page)
			items := make([]tagDiscoveryDTO, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, tagDiscoveryDTO{tagDTO{ID: item.ID, Name: item.Name}, item.VideoCount})
			}
			return listPageDTO[tagDiscoveryDTO]{items, page.Number, video.CatalogPageSize, page.Total, page.HasMore()}, err
		})
	register(server, h, "list_publishers",
		"Discover local publication accounts including accounts with no videos. 50 per page. Search names or case-sensitive external IDs; exact matches rank first. Names may be null. Counts use distinct videos across associated sources."+dataWarning,
		catalogPageInput,
		func(ctx context.Context, in catalogInput) (listPageDTO[publisherDiscoveryDTO], error) {
			page, err := readers.Catalog.DiscoverPublishers(ctx, in.Query, in.Page)
			items := make([]publisherDiscoveryDTO, 0, len(page.Items))
			for _, item := range page.Items {
				items = append(items, publisherDiscoveryDTO{libraryPublisherOutput(item.Publisher), item.VideoCount})
			}
			return listPageDTO[publisherDiscoveryDTO]{items, page.Number, video.CatalogPageSize, page.Total, page.HasMore()}, err
		})
}
