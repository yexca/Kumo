package config

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	HTTPAddr               string
	PublicBaseURL          string
	DBPath                 string
	UploadPath             string
	LogPath                string
	ConfigPath             string
	MigrationsPath         string
	BlockRulesSeedPath     string
	BlockRulesConfigPath   string
	MaxUploadBytes         int64
	MaxBatchFiles          int
	DefaultAccessMode      string
	RegistrationEnabled    bool
	DefaultLocale          string
	InitialAdminUsername   string
	InitialAdminPassword   string
	InitialAdminEmail      string
	SigningSecret          string
	SigningSecretGenerated bool
}

func Load() (Config, error) {
	cfg := Defaults()

	cfgFile := filepath.Join(cfg.ConfigPath, "config.yaml")
	if envPath := strings.TrimSpace(os.Getenv("APP_CONFIG_PATH")); envPath != "" {
		cfg.ConfigPath = envPath
		cfgFile = filepath.Join(envPath, "config.yaml")
	}
	if err := applyConfigFile(&cfg, cfgFile); err != nil {
		return Config{}, err
	}
	applyEnv(&cfg)

	if cfg.HTTPAddr == "" {
		return Config{}, errors.New("APP_HTTP_ADDR cannot be empty")
	}
	if cfg.DBPath == "" {
		return Config{}, errors.New("APP_DB_PATH cannot be empty")
	}
	if cfg.DefaultAccessMode != "public" && cfg.DefaultAccessMode != "private" {
		return Config{}, fmt.Errorf("APP_DEFAULT_ACCESS_MODE must be public or private")
	}
	if cfg.SigningSecret == "" {
		secret, err := randomSecret()
		if err != nil {
			return Config{}, fmt.Errorf("generate signing secret: %w", err)
		}
		cfg.SigningSecret = secret
		cfg.SigningSecretGenerated = true
	}
	return cfg, nil
}

func Defaults() Config {
	return Config{
		HTTPAddr:             ":8080",
		PublicBaseURL:        "http://localhost:7651",
		DBPath:               "/app/data/app.db",
		UploadPath:           "/app/uploads",
		LogPath:              "/app/logs",
		ConfigPath:           "/app/config",
		MigrationsPath:       "migrations",
		BlockRulesSeedPath:   "seeds/default_block_rules.sql",
		BlockRulesConfigPath: "config/default_block_rules.yaml",
		MaxUploadBytes:       20 * 1024 * 1024,
		MaxBatchFiles:        100,
		DefaultAccessMode:    "public",
		RegistrationEnabled:  false,
		DefaultLocale:        "en",
	}
}

func applyEnv(cfg *Config) {
	setString(&cfg.HTTPAddr, "APP_HTTP_ADDR")
	setString(&cfg.PublicBaseURL, "APP_PUBLIC_BASE_URL")
	setString(&cfg.DBPath, "APP_DB_PATH")
	setString(&cfg.UploadPath, "APP_UPLOAD_PATH")
	setString(&cfg.LogPath, "APP_LOG_PATH")
	setString(&cfg.ConfigPath, "APP_CONFIG_PATH")
	setString(&cfg.MigrationsPath, "APP_MIGRATIONS_PATH")
	setString(&cfg.BlockRulesSeedPath, "APP_BLOCK_RULES_SEED_PATH")
	setString(&cfg.BlockRulesConfigPath, "APP_BLOCK_RULES_CONFIG_PATH")
	setInt64(&cfg.MaxUploadBytes, "APP_MAX_UPLOAD_BYTES")
	setInt(&cfg.MaxBatchFiles, "APP_MAX_BATCH_FILES")
	setString(&cfg.DefaultAccessMode, "APP_DEFAULT_ACCESS_MODE")
	setBool(&cfg.RegistrationEnabled, "APP_REGISTRATION_ENABLED")
	setString(&cfg.DefaultLocale, "APP_DEFAULT_LOCALE")
	setString(&cfg.InitialAdminUsername, "APP_INITIAL_ADMIN_USERNAME")
	setString(&cfg.InitialAdminPassword, "APP_INITIAL_ADMIN_PASSWORD")
	setString(&cfg.InitialAdminEmail, "APP_INITIAL_ADMIN_EMAIL")
	setString(&cfg.SigningSecret, "APP_SIGNING_SECRET")
}

func applyConfigFile(cfg *Config, path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("read config file: %w", err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		value := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		applyKeyValue(cfg, key, value)
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan config file: %w", err)
	}
	return nil
}

func applyKeyValue(cfg *Config, key, value string) {
	switch key {
	case "http_addr":
		cfg.HTTPAddr = value
	case "public_base_url":
		cfg.PublicBaseURL = value
	case "db_path":
		cfg.DBPath = value
	case "upload_path":
		cfg.UploadPath = value
	case "log_path":
		cfg.LogPath = value
	case "default_access_mode":
		cfg.DefaultAccessMode = value
	case "max_upload_bytes":
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			cfg.MaxUploadBytes = parsed
		}
	case "max_batch_files":
		if parsed, err := strconv.Atoi(value); err == nil {
			cfg.MaxBatchFiles = parsed
		}
	case "registration_enabled":
		if parsed, err := strconv.ParseBool(value); err == nil {
			cfg.RegistrationEnabled = parsed
		}
	case "default_locale":
		cfg.DefaultLocale = value
	}
}

func setString(target *string, key string) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		*target = value
	}
}

func setBool(target *bool, key string) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := strconv.ParseBool(value); err == nil {
			*target = parsed
		}
	}
}

func setInt64(target *int64, key string) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := strconv.ParseInt(value, 10, 64); err == nil {
			*target = parsed
		}
	}
}

func setInt(target *int, key string) {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			*target = parsed
		}
	}
}

func randomSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}
