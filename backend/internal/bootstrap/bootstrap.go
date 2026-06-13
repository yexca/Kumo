package bootstrap

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"image-host/backend/internal/auth"
	"image-host/backend/internal/config"
	"image-host/backend/internal/logging"
)

func InitialSuperAdmin(ctx context.Context, conn *sql.DB, cfg config.Config, logger *logging.Logger) error {
	var count int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("count users: %w", err)
	}
	if count > 0 {
		return nil
	}
	if cfg.InitialAdminUsername == "" || cfg.InitialAdminPassword == "" {
		logger.App().Println("warning: no users exist and APP_INITIAL_ADMIN_USERNAME or APP_INITIAL_ADMIN_PASSWORD is missing; initial Super Admin was not created")
		return nil
	}
	hash, err := auth.HashPassword(cfg.InitialAdminPassword)
	if err != nil {
		return fmt.Errorf("hash initial admin password: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err = conn.ExecContext(ctx, `INSERT INTO users(id, username, display_name, email, password_hash, role, status, created_at, updated_at)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, 'super_admin', 'active', ?, ?)`,
		uuid.NewString(), cfg.InitialAdminUsername, cfg.InitialAdminUsername, cfg.InitialAdminEmail, hash, now, now)
	if err != nil {
		return fmt.Errorf("create initial super admin: %w", err)
	}
	logger.App().Printf("created initial Super Admin account: %s", cfg.InitialAdminUsername)
	return nil
}
