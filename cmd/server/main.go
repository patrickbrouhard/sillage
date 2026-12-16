// Command server expose la bibliothèque Sillage via HTTP.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/patrickbrouhard/sillage/internal/adapter/filesystem"

	"encoding/json"
	mcpa "github.com/patrickbrouhard/sillage/internal/adapter/mcp"
	externaloidc "github.com/patrickbrouhard/sillage/internal/adapter/oidc"
	"github.com/patrickbrouhard/sillage/internal/adapter/sqlite"
	"github.com/patrickbrouhard/sillage/internal/adapter/ytdlp"
	"github.com/patrickbrouhard/sillage/internal/asset"
	"github.com/patrickbrouhard/sillage/internal/auth"
	"github.com/patrickbrouhard/sillage/internal/deletion"
	api "github.com/patrickbrouhard/sillage/internal/http"
	"github.com/patrickbrouhard/sillage/internal/library"
	"github.com/patrickbrouhard/sillage/internal/logging"
	"github.com/patrickbrouhard/sillage/internal/media"
	"github.com/patrickbrouhard/sillage/internal/note"
	"github.com/patrickbrouhard/sillage/internal/playback"
	"github.com/patrickbrouhard/sillage/internal/search"
	"github.com/patrickbrouhard/sillage/internal/transcript"
	"github.com/patrickbrouhard/sillage/internal/video"
)

// databasePath est relatif au répertoire de travail, également dans le conteneur.
const databasePath = "data/sillage.db"

type config struct {
	provisioning         *auth.Provisioning
	oidcProvider         *externaloidc.Provider
	publicURL            string
	sessionLifetime      time.Duration
	sessionRenewInterval time.Duration
	mcpEnabled           bool
	addr                 string
	postTimeout          time.Duration
	downloadTimeout      time.Duration
	webDir               string
	logLevel             string
	logFormat            string
}

func loadConfig() (config, error) {
	cfg := config{mcpEnabled: true, addr: "127.0.0.1:8080", postTimeout: 60 * time.Second, downloadTimeout: 6 * time.Hour}
	cfg.logLevel, cfg.logFormat = "INFO", "text"
	if value, ok := os.LookupEnv("SILLAGE_LOG_LEVEL"); ok {
		cfg.logLevel = value
	}
	if value, ok := os.LookupEnv("SILLAGE_LOG_FORMAT"); ok {
		cfg.logFormat = value
	}
	if _, err := logging.New(os.Stdout, cfg.logLevel, cfg.logFormat); err != nil {
		return config{}, err
	}
	cfg.webDir = os.Getenv("SILLAGE_WEB_DIR")
	if v, ok := os.LookupEnv("SILLAGE_HTTP_ADDR"); ok {
		cfg.addr = v
	}
	if v, ok := os.LookupEnv("SILLAGE_POST_TIMEOUT"); ok {
		duration, err := time.ParseDuration(v)
		if err != nil || duration <= 0 {
			return config{}, fmt.Errorf("SILLAGE_POST_TIMEOUT must be a positive duration")
		}
		cfg.postTimeout = duration
	}
	if value, ok := os.LookupEnv("SILLAGE_DOWNLOAD_TIMEOUT"); ok {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return config{}, fmt.Errorf("SILLAGE_DOWNLOAD_TIMEOUT must be a positive duration")
		}
		cfg.downloadTimeout = duration
	}
	if _, _, err := net.SplitHostPort(cfg.addr); err != nil {
		return config{}, fmt.Errorf("invalid SILLAGE_HTTP_ADDR")
	}
	if value, ok := os.LookupEnv("SILLAGE_MCP_ENABLED"); ok {
		enabled, err := strconv.ParseBool(value)
		if err != nil {
			return config{}, fmt.Errorf("SILLAGE_MCP_ENABLED must be a boolean")
		}
		cfg.mcpEnabled = enabled
	}

	cfg.publicURL = os.Getenv("SILLAGE_PUBLIC_URL")
	if cfg.publicURL == "" {
		_, port, _ := net.SplitHostPort(cfg.addr)
		cfg.publicURL = "http://127.0.0.1:" + port
	}
	if _, present := os.LookupEnv("SILLAGE_SESSION_IDLE_TIMEOUT"); present {
		return config{}, fmt.Errorf("SILLAGE_SESSION_IDLE_TIMEOUT is no longer supported; remove it and configure SILLAGE_SESSION_LIFETIME and SILLAGE_SESSION_RENEW_INTERVAL for sliding sessions")
	}
	cfg.sessionLifetime, cfg.sessionRenewInterval = 30*24*time.Hour, 24*time.Hour
	for name, target := range map[string]*time.Duration{
		"SILLAGE_SESSION_LIFETIME":       &cfg.sessionLifetime,
		"SILLAGE_SESSION_RENEW_INTERVAL": &cfg.sessionRenewInterval,
	} {
		if value, ok := os.LookupEnv(name); ok {
			duration, err := time.ParseDuration(value)
			if err != nil || duration < time.Minute || duration > 30*24*time.Hour {
				return config{}, fmt.Errorf("%s must be between 1m and 720h", name)
			}
			*target = duration
		}
	}
	if cfg.sessionRenewInterval >= cfg.sessionLifetime {
		return config{}, fmt.Errorf("session renewal interval must be shorter than session lifetime")
	}

	if err := api.ValidatePublicURL(cfg.publicURL); err != nil {
		return config{}, err
	}
	if path, present := os.LookupEnv("SILLAGE_CONFIG_FILE"); present {
		if path == "" {
			return config{}, errProvisionConfig
		}
		desired, err := readProvisioning(path, func(p *auth.Provisioning, root map[string]json.RawMessage) error {
			var err error
			cfg.oidcProvider, err = loadOIDCConfig(p, strings.TrimSuffix(cfg.publicURL, "/"), path, root)
			return err
		})
		if err != nil {
			return config{}, err
		}
		cfg.provisioning = desired
	}

	return cfg, nil
}

func main() {
	if err := runMain(); err != nil {
		os.Exit(1)
	}
}

func runMain() error {
	if len(os.Args) > 1 {
		if os.Args[1] == "security-reset" {
			err := runSecurityReset()
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			return err
		}
		if os.Args[1] == "owner" {
			err := runOwner(os.Args[2:])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			return err
		}
		fmt.Fprintln(os.Stderr, "usage: sillage [owner init|recover|recover-auth|release | security-reset]")
		return fmt.Errorf("unknown command")
	}

	cfg, err := loadConfig()
	if err != nil {
		// Le format de secours est déterministe si la configuration est invalide.
		logger, _ := logging.New(os.Stdout, "INFO", "json")
		logger.Error("Server configuration failed", "event", "server.configuration_failed", "reason", err.Error())
		return err
	}
	logger, _ := logging.New(os.Stdout, cfg.logLevel, cfg.logFormat)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return run(logging.WithLogger(ctx, logger), cfg)
}

// newHTTPServer borne les lectures sans couper la réponse du timeout applicatif.
// WriteTimeout reste désactivé : le contexte du POST borne le traitement,
// y compris lorsque son délai configurable dépasse une minute.
func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		WriteTimeout:      0,
	}
}

// run crée le dossier de données fixe ; aucune ancienne base n'est déplacée.
func run(ctx context.Context, cfg config) (result error) {
	logger := logging.From(ctx).With("component", "server")
	phase := "configuration"
	publicURL := cfg.publicURL
	if publicURL == "" {
		publicURL = "http://" + cfg.addr
	}
	if err := api.ValidatePublicURL(publicURL); err != nil {
		return err
	}
	if cfg.provisioning != nil {
		if err := cfg.provisioning.Validate(); err != nil {
			return err
		}
	}
	if cfg.provisioning != nil && cfg.provisioning.Authentication != nil && cfg.provisioning.Authentication.Policy != "local" && cfg.oidcProvider == nil {
		return errProvisionConfig
	}
	phase = "database"
	logger.InfoContext(ctx, "Server starting", "event", "server.starting")
	defer func() {
		if result != nil {
			logger.ErrorContext(ctx, "Server failed", "event", "server.failed", "stage", phase, logging.Error(result))
		} else {
			logger.InfoContext(ctx, "Server stopped", "event", "server.stopped")
		}
	}()

	if err := os.MkdirAll(filepath.Dir(databasePath), 0700); err != nil {
		return fmt.Errorf("create database directory: %w", err)
	}
	db, err := sqlite.Open(ctx, databasePath)
	if err != nil {
		return err
	}
	defer db.Close()

	phase = "authentication"
	identity := auth.NewService(sqlite.NewAuthRepository(db), cfg.sessionLifetime, cfg.sessionRenewInterval)
	provisionErr := identity.Provision(ctx, cfg.provisioning)
	if cfg.provisioning != nil {
		cfg.provisioning.Password = ""
	}
	if err := provisionErr; err != nil {
		if errors.Is(err, auth.ErrUninitialized) {
			logger.ErrorContext(ctx, "Configure declarative provisioning or initialize with sillage owner init", "event", "owner.uninitialized")
		}
		if errors.Is(err, auth.ErrManaged) || errors.Is(err, auth.ErrAdoption) || errors.Is(err, auth.ErrProvision) {
			logger.ErrorContext(ctx, err.Error(), "event", "owner.configuration_refused")
		}
		return err
	}

	activity := &video.Activity{}
	deletions := deletion.NewService(sqlite.NewDeletionRepository(db),
		filesystem.NewPurge("data/media", "data/assets", "data/transcripts"), activity)
	phase = "video_purge_recovery"
	if err := deletions.Recover(ctx); err != nil {
		return fmt.Errorf("recover video purges: %w", err)
	}
	videos := sqlite.NewVideoRepository(db)
	provider := ytdlp.Client{}
	service := video.NewService(videos, provider)
	transcripts := transcript.NewService(
		videos,
		sqlite.NewTranscriptRepository(db),
		provider,
		filesystem.NewTranscripts("data/transcripts", ytdlp.ParseJSON3),
		activity,
	)
	phase = "media_recovery"
	downloads, err := media.NewService(
		ctx, videos, sqlite.NewMediaRepository(db), filesystem.NewMedia("data/media"),
		ytdlp.MediaClient{}, cfg.downloadTimeout, activity,
	)
	if err != nil {
		return fmt.Errorf("initialize media: %w", err)
	}
	defer downloads.Close()
	phase = "capture_recovery"
	captures, err := asset.NewService(ctx, videos, sqlite.NewAssetRepository(db), downloads, ytdlp.CaptureClient{}, filesystem.NewAssets("data/assets"), 2*time.Minute, activity)
	if err != nil {
		return fmt.Errorf("initialize captures: %w", err)
	}
	defer captures.Close()
	tagRepository := sqlite.NewTagRepository(db)
	publisherRepository := sqlite.NewPublisherRepository(db)
	tags := video.NewTagService(tagRepository)
	notes := note.NewService(sqlite.NewNoteRepository(db))
	searches := search.NewService(sqlite.NewSearchRepository(db))
	browse := library.NewService(sqlite.NewLibraryRepository(db))
	var handler http.Handler = api.NewRouter(
		downloads,
		video.NewPublisherService(publisherRepository, provider),
		video.NewPersonService(sqlite.NewPersonRepository(db)),
		notes,
		tags,
		transcripts,
		service,
		cfg.postTimeout,
		captures,
	)
	handler = api.WithDeletion(handler, deletions)
	handler = api.WithChapters(handler, video.NewChapterService(videos, provider, activity), cfg.postTimeout)
	handler = api.WithSearch(handler, searches)
	handler = api.WithLibrary(handler, browse)
	handler = api.WithPlayback(handler, playback.NewService(sqlite.NewPlaybackRepository(db)))
	var transport http.Handler
	if cfg.mcpEnabled {
		mcp, err := mcpa.New(ctx, mcpa.Readers{
			Library:     browse,
			Catalog:     video.NewDiscoveryService(tagRepository, publisherRepository),
			Search:      searches,
			Videos:      service,
			Transcripts: transcripts,
			Notes:       notes,
		}, []string{publicURL}, mcpa.Writers{Videos: service, Transcripts: transcripts, Tags: tags, Notes: notes})
		if err != nil {
			return err
		}
		defer mcp.Close()
		transport = mcp
	}
	handler = api.WithMCP(handler, transport)
	// Le build est facultatif pour garder le lancement API seul indépendant de Node.
	phase = "frontend"
	if cfg.webDir != "" {
		root, err := os.OpenRoot(cfg.webDir)
		if err != nil {
			return fmt.Errorf("open frontend directory: %w", err)
		}
		defer root.Close()
		handler, err = api.NewWebHandler(handler, root.FS())
		if err != nil {
			return err
		}
	}
	var external []api.ExternalIdentity
	if cfg.oidcProvider != nil {
		external = append(external, cfg.oidcProvider)
	}
	handler, err = api.WithAuthentication(handler, identity, publicURL, external...)
	if err != nil {
		return err
	}
	handler = api.WithAPIKeys(handler, auth.NewAPIKeys(sqlite.NewAuthRepository(db)), cfg.mcpEnabled)
	server := newHTTPServer(cfg.addr, api.WithLogging(logging.From(ctx), handler))
	server.ErrorLog = api.ServerErrorLog(logger)
	server.BaseContext = func(net.Listener) context.Context { return ctx }
	phase = "listen"
	listener, err := net.Listen("tcp", cfg.addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	phase = "serve"
	logger.InfoContext(ctx, "Server ready", "event", "server.ready")
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		phase = "shutdown"
		logger.InfoContext(ctx, "Server stopping", "event", "server.stopping")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			server.Close()
			<-done
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}
		<-done
		return nil
	}
}
