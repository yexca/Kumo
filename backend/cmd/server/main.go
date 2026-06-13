package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"image-host/backend/internal/blocklist"
	"image-host/backend/internal/bootstrap"
	"image-host/backend/internal/config"
	"image-host/backend/internal/db"
	"image-host/backend/internal/httpapi"
	"image-host/backend/internal/logging"
	"image-host/backend/internal/settings"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("startup failed: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}

	logger, err := logging.New(cfg.LogPath)
	if err != nil {
		return fmt.Errorf("logging: %w", err)
	}
	defer logger.Close()
	if cfg.SigningSecretGenerated {
		logger.App().Println("warning: APP_SIGNING_SECRET is not set; generated a temporary signing secret for this process")
	}

	conn, err := db.Open(cfg.DBPath)
	if err != nil {
		return fmt.Errorf("database: %w", err)
	}
	defer conn.Close()

	if err := db.RunMigrations(conn, cfg.MigrationsPath); err != nil {
		return fmt.Errorf("migrations: %w", err)
	}
	if err := blocklist.SeedFromSQL(context.Background(), conn, cfg.BlockRulesSeedPath); err != nil {
		return fmt.Errorf("block rules seed: %w", err)
	}
	if err := blocklist.ImportYAML(context.Background(), conn, cfg.BlockRulesConfigPath); err != nil {
		return fmt.Errorf("block rules config: %w", err)
	}

	if err := settings.SeedDefaults(context.Background(), conn, cfg); err != nil {
		return fmt.Errorf("settings seed: %w", err)
	}

	if err := bootstrap.InitialSuperAdmin(context.Background(), conn, cfg, logger); err != nil {
		return fmt.Errorf("bootstrap super admin: %w", err)
	}

	api := httpapi.New(httpapi.Dependencies{
		DB:     conn,
		Config: cfg,
		Logger: logger,
	})

	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.App().Printf("backend listening on %s", cfg.HTTPAddr)
		errCh <- server.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-stop:
		logger.App().Printf("shutdown requested: %s", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(ctx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("listen: %w", err)
	}
}
