package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Clear any env that would interfere
	os.Unsetenv("API_TOKEN")
	os.Unsetenv("TOTAL_CPUS")
	os.Unsetenv("TOTAL_MEM_MB")
	os.Unsetenv("MAX_CONTAINERS")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != "8080" {
		t.Errorf("expected port 8080, got %s", cfg.Port)
	}
	if cfg.APIToken == "" {
		t.Error("expected auto-generated token, got empty")
	}
	if len(cfg.APIToken) != 64 {
		t.Errorf("expected 64-char hex token, got %d chars", len(cfg.APIToken))
	}
	if cfg.TotalCPUs <= 0 {
		t.Errorf("expected TotalCPUs > 0, got %d", cfg.TotalCPUs)
	}
	if cfg.TotalMemMB <= 0 {
		t.Errorf("expected TotalMemMB > 0, got %d", cfg.TotalMemMB)
	}
}

func TestLoadFromEnv(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("API_TOKEN", "testtoken123")
	t.Setenv("TOTAL_CPUS", "8")
	t.Setenv("TOTAL_MEM_MB", "16384")
	t.Setenv("MAX_CONTAINERS", "50")
	t.Setenv("SHARED_CORES", "true")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error: %v", err)
	}

	if cfg.Port != "9090" {
		t.Errorf("expected port 9090, got %s", cfg.Port)
	}
	if cfg.APIToken != "testtoken123" {
		t.Errorf("expected token testtoken123, got %s", cfg.APIToken)
	}
	if cfg.TotalCPUs != 8 {
		t.Errorf("expected 8 CPUs, got %d", cfg.TotalCPUs)
	}
	if cfg.TotalMemMB != 16384 {
		t.Errorf("expected 16384 MB, got %d", cfg.TotalMemMB)
	}
	if cfg.MaxContainers != 50 {
		t.Errorf("expected 50 max containers, got %d", cfg.MaxContainers)
	}
	if !cfg.SharedCores {
		t.Error("expected SharedCores true")
	}
}

func TestLoadInvalidEnv(t *testing.T) {
	t.Setenv("TOTAL_CPUS", "notanumber")
	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid TOTAL_CPUS")
	}
}

func TestEnvOrDefault(t *testing.T) {
	os.Unsetenv("TEST_ENVORD_KEY")
	if v := envOrDefault("TEST_ENVORD_KEY", "fallback"); v != "fallback" {
		t.Errorf("expected fallback, got %s", v)
	}
	t.Setenv("TEST_ENVORD_KEY", "custom")
	if v := envOrDefault("TEST_ENVORD_KEY", "fallback"); v != "custom" {
		t.Errorf("expected custom, got %s", v)
	}
}
