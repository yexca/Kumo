package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"image-host/backend/internal/config"
)

func SeedDefaults(ctx context.Context, conn *sql.DB, cfg config.Config) error {
	defaults := map[string]any{
		"public_base_url":       cfg.PublicBaseURL,
		"default_access_mode":   cfg.DefaultAccessMode,
		"registration_enabled":  cfg.RegistrationEnabled,
		"default_locale":        cfg.DefaultLocale,
		"allow_no_referer":      true,
		"block_response_mode":   "404",
		"block_redirect_url":    "",
		"svg_upload_enabled":    false,
		"access_logging_enabled": false,
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for key, value := range defaults {
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode setting %s: %w", key, err)
		}
		if _, err := conn.ExecContext(ctx, `INSERT OR IGNORE INTO settings(key, value, updated_at) VALUES (?, ?, ?)`, key, string(encoded), now); err != nil {
			return fmt.Errorf("seed setting %s: %w", key, err)
		}
	}
	return nil
}
