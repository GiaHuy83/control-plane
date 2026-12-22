package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/lib/pq"

	httpserver "control-plane/internal/adapter/http"
	"control-plane/internal/adapter/mcp"
	"control-plane/internal/adapter/provisioner"
	"control-plane/internal/adapter/storage/memory"
	"control-plane/internal/adapter/storage/postgres"
	"control-plane/internal/config"
	"control-plane/internal/crypto"
	"control-plane/internal/domain"
	"control-plane/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "err", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	// 1. Storage (Supabase PostgreSQL isolated `svc_control_plane` schema)
	var repo domain.Repository
	if cfg.DatabaseURL != "" {
		db, err := sql.Open("postgres", cfg.DatabaseURL)
		if err != nil {
			logger.Error("open postgres failed", "err", err)
			os.Exit(1)
		}
		db.SetMaxOpenConns(cfg.DBMaxOpen)
		db.SetMaxIdleConns(cfg.DBMaxIdle)
		db.SetConnMaxLifetime(30 * time.Minute)
		defer db.Close()

		pgStore, err := postgres.New(db, cfg.DBSchema)
		if err != nil {
			logger.Error("init store failed", "err", err)
			os.Exit(1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		if err := pgStore.Ping(ctx); err != nil {
			cancel()
			logger.Error("postgres ping failed", "err", err)
			os.Exit(1)
		}
		if cfg.DBAutoMigrate {
			if err := pgStore.Migrate(ctx); err != nil {
				cancel()
				logger.Error("migrate failed", "err", err)
				os.Exit(1)
			}
		}
		cancel()
		repo = pgStore
	} else {
		logger.Warn("DATABASE_URL not set; using ephemeral in-memory storage")
		repo = memory.New()
	}

	// 2. Wire Downstream HTTP Provisioner, AES-256-GCM Encryptor, Core Service & MCP
	downstream := provisioner.NewHTTPClient(cfg.Services, cfg.InternalAdminSecret, nil)
	enc := crypto.NewEncryptor(cfg.EncryptionKey)
	cpSvc := service.NewControlPlaneService(repo, downstream, enc, cfg.RedisKeyPrefix, logger)

	apiServer := httpserver.New(cpSvc, cfg.AdminToken, cfg.InternalAdminSecret, logger)
	apiServer.MountMCP(mcp.NewServer(mcp.Config{
		BaseURL:    cfg.AppURL,
		AdminToken: cfg.AdminToken,
		GuidePath:  "AI_GUIDE.md",
	}, mcp.NewInProcessClient(apiServer)))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Second,
	}

	go func() {
		logger.Info("control plane listening", "addr", srv.Addr, "schema", cfg.DBSchema, "console", cfg.AppURL+"/console")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func newLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(format, "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
