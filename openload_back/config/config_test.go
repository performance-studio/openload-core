package config

import "testing"

func TestLoadConfig(t *testing.T) {
	t.Parallel()

	cfg := Load()
	if cfg.Host == "" || cfg.Port == "" || cfg.DatabaseURL == "" {
		t.Fatal("Load() returned empty config")
	}
}
