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

func TestEffectiveQueueSize(t *testing.T) {
	tests := []struct {
		name     string
		explicit int
		wantMin  int
	}{
		{"explicit value used", 2048, 2048},
		{"zero falls back to auto", 0, 4096},
		{"negative falls back to auto", -1, 4096},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.QueueSize = tt.explicit
			got := cfg.EffectiveQueueSize()
			if tt.explicit > 0 {
				if got != tt.explicit {
					t.Fatalf("expected %d, got %d", tt.explicit, got)
				}
			} else {
				if got < tt.wantMin {
					t.Fatalf("expected at least %d, got %d", tt.wantMin, got)
				}
			}
		})
	}
}

func TestEffectiveWorkerPoolSize(t *testing.T) {
	tests := []struct {
		name     string
		explicit int
		wantMin  int
		wantMax  int
	}{
		{"explicit value used", 32, 32, 32},
		{"zero falls back to auto", 0, 8, 64},
		{"negative falls back to auto", -1, 8, 64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := Default()
			cfg.WorkerPoolSize = tt.explicit
			got := cfg.EffectiveWorkerPoolSize()
			if tt.explicit > 0 {
				if got != tt.explicit {
					t.Fatalf("expected %d, got %d", tt.explicit, got)
				}
			} else {
				if got < tt.wantMin || got > tt.wantMax {
					t.Fatalf("expected [%d, %d], got %d", tt.wantMin, tt.wantMax, got)
				}
			}
		})
	}
}

func TestConfigRoundTripNewFields(t *testing.T) {
	dir := t.TempDir()
	cfg := Default()
	cfg.QueueSize = 8192
	cfg.WorkerPoolSize = 16
	if err := cfg.Save(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.QueueSize != 8192 {
		t.Fatalf("expected QueueSize 8192, got %d", loaded.QueueSize)
	}
	if loaded.WorkerPoolSize != 16 {
		t.Fatalf("expected WorkerPoolSize 16, got %d", loaded.WorkerPoolSize)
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
