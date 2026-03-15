package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoadConfig(t *testing.T) {
	dir := t.TempDir()
	origHome := os.Getenv("HOME")
	t.Setenv("HOME", dir)
	defer os.Setenv("HOME", origHome)

	cfg := Config{Host: "http://myhost:9090", Token: "secret123"}
	if err := saveConfig(cfg); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}

	// Verify file exists with restricted permissions
	info, err := os.Stat(filepath.Join(dir, ".launcher", "config.json"))
	if err != nil {
		t.Fatalf("config file not found: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("expected permissions 0600, got %o", info.Mode().Perm())
	}

	loaded := loadConfig()
	if loaded.Host != cfg.Host {
		t.Errorf("host: got %q, want %q", loaded.Host, cfg.Host)
	}
	if loaded.Token != cfg.Token {
		t.Errorf("token: got %q, want %q", loaded.Token, cfg.Token)
	}
}

func TestLoadConfigDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	cfg := loadConfig()
	if cfg.Host != "http://localhost:8080" {
		t.Errorf("default host: got %q, want %q", cfg.Host, "http://localhost:8080")
	}
	if cfg.Token != "" {
		t.Errorf("default token: got %q, want empty", cfg.Token)
	}
}

func TestLoadConfigEmptyHost(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	// Save config with empty host
	cfg := Config{Host: "", Token: "tok"}
	if err := saveConfig(cfg); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}

	loaded := loadConfig()
	if loaded.Host != "http://localhost:8080" {
		t.Errorf("empty host should default: got %q", loaded.Host)
	}
}
