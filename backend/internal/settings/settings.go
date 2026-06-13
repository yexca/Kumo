package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"image-host/backend/internal/config"
)

type Service struct {
	db  *sql.DB
	cfg config.Config
}

type AccessSettings struct {
	PublicBaseURL             string                  `json:"public_base_url"`
	GlobalAccessMode          string                  `json:"global_access_mode"`
	RegistrationEnabled       bool                    `json:"registration_enabled"`
	AnonymousRateLimit        int                     `json:"anonymous_rate_limit"`
	AnonymousRateWindow       int                     `json:"anonymous_rate_window"`
	RateLimitExceededBehavior string                  `json:"rate_limit_exceeded_behavior"`
	NoRefererBehavior         string                  `json:"no_referer_behavior"`
	BlockResponseMode         string                  `json:"block_response_mode"`
	BlockRedirectURL          string                  `json:"block_redirect_url"`
	ImageProcessing           ImageProcessingSettings `json:"image_processing"`
	SVGUploadPolicy           string                  `json:"svg_upload_policy"`
	AccessLogEnabled          bool                    `json:"access_log_enabled"`
	DefaultLocale             string                  `json:"default_locale"`
}

type ImageProcessingSettings struct {
	Enabled            bool `json:"enabled"`
	GenerateThumbnails bool `json:"generate_thumbnails"`
	ConvertWebP        bool `json:"convert_webp"`
	ConvertAVIF        bool `json:"convert_avif"`
	StripEXIF          bool `json:"strip_exif"`
	Compress           bool `json:"compress"`
	Resize             bool `json:"resize"`
	Watermark          bool `json:"watermark"`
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
		"image_processing":             ImageProcessingSettings{},
		"svg_upload_policy":            "disabled",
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
		"public_base_url",
		"global_access_mode",
		"default_access_mode",
		"registration_enabled",
		"anonymous_rate_limit",
		"anonymous_rate_window",
		"rate_limit_exceeded_behavior",
		"no_referer_behavior",
		"allow_no_referer",
		"block_response_mode",
		"block_redirect_url",
		"image_processing",
		"svg_upload_policy",
		"svg_upload_enabled",
		"access_log_enabled",
		"access_logging_enabled",
		"default_locale",
	})
	if err != nil {
		return AccessSettings{}, err
	}
	result := AccessSettings{
		PublicBaseURL:             s.cfg.PublicBaseURL,
		GlobalAccessMode:          s.cfg.DefaultAccessMode,
		RegistrationEnabled:       s.cfg.RegistrationEnabled,
		AnonymousRateLimit:        120,
		AnonymousRateWindow:       60,
		RateLimitExceededBehavior: "429",
		NoRefererBehavior:         "allow",
		BlockResponseMode:         "404",
		BlockRedirectURL:          "",
		ImageProcessing:           ImageProcessingSettings{},
		SVGUploadPolicy:           "disabled",
		DefaultLocale:             s.cfg.DefaultLocale,
	}
	if value, ok := stringValue(values["public_base_url"]); ok {
		result.PublicBaseURL = value
	}
	if value, ok := stringValue(values["global_access_mode"]); ok {
		result.GlobalAccessMode = value
	} else if value, ok := stringValue(values["default_access_mode"]); ok {
		result.GlobalAccessMode = value
	}
	if value, ok := boolValue(values["registration_enabled"]); ok {
		result.RegistrationEnabled = value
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
	if value, ok := imageProcessingValue(values["image_processing"]); ok {
		result.ImageProcessing = value
	}
	if value, ok := stringValue(values["svg_upload_policy"]); ok {
		result.SVGUploadPolicy = value
	} else if value, ok := boolValue(values["svg_upload_enabled"]); ok && value {
		result.SVGUploadPolicy = "sanitize"
	}
	if value, ok := boolValue(values["access_log_enabled"]); ok {
		result.AccessLogEnabled = value
	} else if value, ok := boolValue(values["access_logging_enabled"]); ok {
		result.AccessLogEnabled = value
	}
	if value, ok := stringValue(values["default_locale"]); ok {
		result.DefaultLocale = value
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
	input.PublicBaseURL = strings.TrimSpace(input.PublicBaseURL)
	if input.PublicBaseURL == "" {
		input.PublicBaseURL = "http://localhost:7651"
	}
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
	input.BlockRedirectURL = strings.TrimSpace(input.BlockRedirectURL)
	input.SVGUploadPolicy = "disabled"
	input.ImageProcessing.Enabled = false
	input.DefaultLocale = normalizeLocale(input.DefaultLocale)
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

func imageProcessingValue(raw json.RawMessage) (ImageProcessingSettings, bool) {
	if len(raw) == 0 {
		return ImageProcessingSettings{}, false
	}
	var value ImageProcessingSettings
	if err := json.Unmarshal(raw, &value); err == nil {
		return value, true
	}
	return ImageProcessingSettings{}, false
}

func normalizeLocale(value string) string {
	switch value {
	case "zh-CN", "en":
		return value
	default:
		return "en"
	}
}
