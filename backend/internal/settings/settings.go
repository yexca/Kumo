package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"image-host/backend/internal/config"
)

type Service struct {
	db  *sql.DB
	cfg config.Config
}

type AccessSettings struct {
	GlobalAccessMode          string `json:"global_access_mode"`
	AnonymousRateLimit        int    `json:"anonymous_rate_limit"`
	AnonymousRateWindow       int    `json:"anonymous_rate_window"`
	RateLimitExceededBehavior string `json:"rate_limit_exceeded_behavior"`
	NoRefererBehavior         string `json:"no_referer_behavior"`
	BlockResponseMode         string `json:"block_response_mode"`
	BlockRedirectURL          string `json:"block_redirect_url"`
	AccessLogEnabled          bool   `json:"access_log_enabled"`
}

func NewService(db *sql.DB, cfg config.Config) *Service {
	return &Service{db: db, cfg: cfg}
}

func SeedDefaults(ctx context.Context, conn *sql.DB, cfg config.Config) error {
	defaults := map[string]any{
		"public_base_url":              cfg.PublicBaseURL,
		"default_access_mode":          cfg.DefaultAccessMode,
		"global_access_mode":           cfg.DefaultAccessMode,
		"registration_enabled":         cfg.RegistrationEnabled,
		"default_locale":               cfg.DefaultLocale,
		"allow_no_referer":             true,
		"no_referer_behavior":          "allow",
		"anonymous_rate_limit":         120,
		"anonymous_rate_window":        60,
		"rate_limit_exceeded_behavior": "429",
		"block_response_mode":          "404",
		"block_redirect_url":           "",
		"access_log_enabled":           false,
		"svg_upload_enabled":           false,
		"access_logging_enabled":       false,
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

func (s *Service) Access(ctx context.Context) (AccessSettings, error) {
	values, err := s.Values(ctx, []string{
		"global_access_mode",
		"default_access_mode",
		"anonymous_rate_limit",
		"anonymous_rate_window",
		"rate_limit_exceeded_behavior",
		"no_referer_behavior",
		"allow_no_referer",
		"block_response_mode",
		"block_redirect_url",
		"access_log_enabled",
		"access_logging_enabled",
	})
	if err != nil {
		return AccessSettings{}, err
	}
	result := AccessSettings{
		GlobalAccessMode:          s.cfg.DefaultAccessMode,
		AnonymousRateLimit:        120,
		AnonymousRateWindow:       60,
		RateLimitExceededBehavior: "429",
		NoRefererBehavior:         "allow",
		BlockResponseMode:         "404",
		BlockRedirectURL:          "",
	}
	if value, ok := stringValue(values["global_access_mode"]); ok {
		result.GlobalAccessMode = value
	} else if value, ok := stringValue(values["default_access_mode"]); ok {
		result.GlobalAccessMode = value
	}
	if value, ok := intValue(values["anonymous_rate_limit"]); ok {
		result.AnonymousRateLimit = value
	}
	if value, ok := intValue(values["anonymous_rate_window"]); ok {
		result.AnonymousRateWindow = value
	}
	if value, ok := stringValue(values["rate_limit_exceeded_behavior"]); ok {
		result.RateLimitExceededBehavior = value
	}
	if value, ok := stringValue(values["no_referer_behavior"]); ok {
		result.NoRefererBehavior = value
	} else if value, ok := boolValue(values["allow_no_referer"]); ok && !value {
		result.NoRefererBehavior = "deny"
	}
	if value, ok := stringValue(values["block_response_mode"]); ok {
		result.BlockResponseMode = value
	}
	if value, ok := stringValue(values["block_redirect_url"]); ok {
		result.BlockRedirectURL = value
	}
	if value, ok := boolValue(values["access_log_enabled"]); ok {
		result.AccessLogEnabled = value
	} else if value, ok := boolValue(values["access_logging_enabled"]); ok {
		result.AccessLogEnabled = value
	}
	result = NormalizeAccessSettings(result)
	return result, nil
}

func (s *Service) Values(ctx context.Context, keys []string) (map[string]json.RawMessage, error) {
	values := map[string]json.RawMessage{}
	for _, key := range keys {
		var raw string
		err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&raw)
		if err == sql.ErrNoRows {
			continue
		}
		if err != nil {
			return nil, err
		}
		values[key] = json.RawMessage(raw)
	}
	return values, nil
}

func (s *Service) SetMany(ctx context.Context, values map[string]any, actorID *string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for key, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode setting %s: %w", key, err)
		}
		if _, err := s.db.ExecContext(ctx, `INSERT INTO settings(key, value, updated_by_user_id, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_by_user_id = excluded.updated_by_user_id, updated_at = excluded.updated_at`,
			key, string(encoded), actorID, now); err != nil {
			return fmt.Errorf("set setting %s: %w", key, err)
		}
	}
	return nil
}

func NormalizeAccessSettings(input AccessSettings) AccessSettings {
	if input.GlobalAccessMode != "private" {
		input.GlobalAccessMode = "public"
	}
	if input.AnonymousRateLimit < 0 {
		input.AnonymousRateLimit = 0
	}
	if input.AnonymousRateWindow <= 0 {
		input.AnonymousRateWindow = 60
	}
	if input.RateLimitExceededBehavior == "" {
		input.RateLimitExceededBehavior = "429"
	}
	if input.NoRefererBehavior != "deny" {
		input.NoRefererBehavior = "allow"
	}
	switch input.BlockResponseMode {
	case "403", "301":
	default:
		input.BlockResponseMode = "404"
	}
	return input
}

func stringValue(raw json.RawMessage) (string, bool) {
	if len(raw) == 0 {
		return "", false
	}
	var value string
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, true
	}
	return "", false
}

func intValue(raw json.RawMessage) (int, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	var value int
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, true
	}
	return 0, false
}

func boolValue(raw json.RawMessage) (bool, bool) {
	if len(raw) == 0 {
		return false, false
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, true
	}
	return false, false
}
