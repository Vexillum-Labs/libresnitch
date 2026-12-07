package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := Default()
	if cfg.LogLevel != "info" {
		t.Fatalf("expected info, got %s", cfg.LogLevel)
	}
	if cfg.DefaultTimeout != 15 {
		t.Fatalf("expected 15, got %d", cfg.DefaultTimeout)
	}
}

func TestLoadMissing(t *testing.T) {
	cfg, err := Load(t.TempDir())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("expected defaults, got log_level=%s", cfg.LogLevel)
	}
}

func TestLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	cfg := &Config{
		LogLevel:       "debug",
		RulesDir:       "/tmp/rules",
		UISocket:       "tcp://localhost:9999",
		DefaultAction:  "deny",
		DefaultTimeout: 30,
		Interceptor:    "nfqueue",
	}

	if err := cfg.Save(dir); err != nil {
		t.Fatalf("save: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "config.json")); err != nil {
		t.Fatalf("config file not created: %v", err)
	}

	loaded, err := Load(dir)
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	if loaded.LogLevel != "debug" {
		t.Fatalf("expected debug, got %s", loaded.LogLevel)
	}
	if loaded.DefaultTimeout != 30 {
		t.Fatalf("expected 30, got %d", loaded.DefaultTimeout)
	}
	if loaded.Interceptor != "nfqueue" {
		t.Fatalf("expected nfqueue, got %s", loaded.Interceptor)
	}
}

func TestLoadInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.json"), []byte("{invalid"), 0644)

	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
