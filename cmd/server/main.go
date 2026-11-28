package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pep-po-tool/internal/config"
	"pep-po-tool/internal/db"
	"pep-po-tool/internal/repository/postgres"
	"pep-po-tool/internal/service"
	"pep-po-tool/internal/storage"
	httptransport "pep-po-tool/internal/transport/http"
	"pep-po-tool/internal/transport/http/handler"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config_load_failed", "error", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var pool *pgxpool.Pool
	runtimeDBURL := cfg.DatabaseURL
	if runtimeDBURL == "" {
		runtimeDBURL = cfg.DatabaseURLUnpooled
	}
	if runtimeDBURL != "" {
		pool, err = db.NewPool(ctx, runtimeDBURL)
		if err != nil {
			logger.Error("db_pool_init_failed", "error", err.Error())
		} else {
			defer pool.Close()
			if cfg.AutoMigrate {
				if migErr := db.RunMigrations(cfg.MigrationDatabaseURL()); migErr != nil {
					logger.Error("auto_migrate_failed", "error", migErr.Error())
				} else {
					logger.Info("migrations_applied")
				}
			}
		}
	} else {
		logger.Warn("database_url_missing", "message", "DATABASE_URL is not set; /health will report 503")
	}

	if cfg.AuthSecret == "" {
		logger.Warn("auth_secret_ephemeral", "message", "AUTH_SECRET not set; using ephemeral key for development")
	}

	var objStorage service.ObjectStorage
	switch {
	case cfg.IsS3Configured():
		s3Client, s3Err := storage.NewS3Storage(cfg.AWSEndpointURLS3, cfg.AWSRegion, cfg.AWSAccessKeyID, cfg.AWSSecretAccessKey, cfg.S3Bucket)
		if s3Err != nil {
			logger.Error("s3_storage_init_failed", "error", s3Err.Error())
			os.Exit(1)
		}
		objStorage = s3Client
		logger.Info("object_storage_configured", "provider", "neon_s3", "bucket", cfg.S3Bucket, "region", cfg.AWSRegion)
	case cfg.SupabaseURL != "" && cfg.SupabaseServiceKey != "":
		objStorage = storage.NewSupabaseStorage(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.SupabaseBucket)
		logger.Info("object_storage_configured", "provider", "supabase", "bucket", cfg.SupabaseBucket)
	default:
		logger.Warn("object_storage_unconfigured", "message", "Neither AWS_ENDPOINT_URL_S3 nor SUPABASE_URL is set; PDF upload disabled")
	}

	userRepo := postgres.NewUserRepo(pool)
	refreshTokenRepo := postgres.NewRefreshTokenRepo(pool)
	poRepo := postgres.NewPORepo(pool)
	historyRepo := postgres.NewHistoryRepo(pool)
	txRunner := postgres.NewPostgresTxRunner(db.NewTxManager(pool))

	authSvc, err := service.NewAuthService(userRepo, refreshTokenRepo, txRunner, cfg.AuthSecret)
	if err != nil {
		logger.Error("auth_service_init_failed", "error", err.Error())
		os.Exit(1)
	}
	poSvc := service.NewPOService(poRepo, historyRepo, txRunner, objStorage, logger)

	healthHandler := handler.NewHealthHandler(pool, logger)
	authHandler := handler.NewAuthHandler(authSvc, cfg.CookieSecure, cfg.AllowDemoReset, logger)
	poHandler := handler.NewPOHandler(poSvc, cfg.AllowDemoReset, logger)
	uiHandler := handler.NewUIHandler()

	router := httptransport.NewRouter(logger, authSvc, healthHandler, authHandler, poHandler, uiHandler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("server_starting", "port", cfg.Port, "env", cfg.AppEnv)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Error("server_listen_failed", "error", serveErr.Error())
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("server_shutting_down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("server_shutdown_failed", "error", err.Error())
	}
	logger.Info("server_stopped")
}
