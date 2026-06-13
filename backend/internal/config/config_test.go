package config

import "testing"

func TestDefaultsAndEnvOverride(t *testing.T) {
	t.Setenv("APP_HTTP_ADDR", ":9090")
	t.Setenv("APP_REGISTRATION_ENABLED", "true")
	t.Setenv("APP_DEFAULT_ACCESS_MODE", "private")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":9090" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if !cfg.RegistrationEnabled {
		t.Fatal("RegistrationEnabled was not overridden")
	}
	if cfg.DefaultAccessMode != "private" {
		t.Fatalf("DefaultAccessMode = %q", cfg.DefaultAccessMode)
	}
}
