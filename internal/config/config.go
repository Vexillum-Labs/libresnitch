package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
)

type DNSConfig struct {
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listen_addr"`
	Protocol   string `json:"protocol"` // "doh", "dot", "plain"
	Upstream   string `json:"upstream"`
	Fallback   string `json:"fallback"`
}

type BlocklistEntryConfig struct {
	Name    string `json:"name"`
	URL     string `json:"url"`
	Enabled bool   `json:"enabled"`
	Format  string `json:"format"`
}

type BlocklistConfig struct {
	Enabled     bool                   `json:"enabled"`
	ListsDir    string                 `json:"lists_dir"`
	Lists       []BlocklistEntryConfig `json:"lists"`
	Allowlist   []string               `json:"allowlist"`
	UpdateHours int                    `json:"update_hours"`
}

type Config struct {
	LogLevel       string          `json:"log_level"`
	RulesDir       string          `json:"rules_dir"`
	UISocket       string          `json:"ui_socket"`
	DefaultAction  string          `json:"default_action"`
	DefaultTimeout int             `json:"default_timeout"`
	Interceptor    string          `json:"interceptor"`
	DBPath         string          `json:"db_path"`
	DBMaxSizeMB    int             `json:"db_max_size_mb"`
	DNS            DNSConfig       `json:"dns"`
	Blocklist      BlocklistConfig `json:"blocklist"`

	QueueSize      int `json:"queue_size"`
	WorkerPoolSize int `json:"worker_pool_size"`
}

func Default() *Config {
	return &Config{
		LogLevel:       "info",
		RulesDir:       "/etc/libresnitch/rules",
		UISocket:       "unix:///var/run/libresnitch.sock",
		DefaultAction:  "prompt",
		DefaultTimeout: 15,
		Interceptor:    "ebpf",
		DBPath:         "/var/lib/libresnitch/libresnitch.db",
		DBMaxSizeMB:    256,
		DNS: DNSConfig{
			Enabled:    false,
			ListenAddr: "127.0.0.53:53",
			Protocol:   "doh",
			Upstream:   "https://cloudflare-dns.com/dns-query",
			Fallback:   "1.1.1.1:53",
		},
		Blocklist: BlocklistConfig{
			Enabled:     false,
			ListsDir:    "/var/lib/libresnitch/blocklists",
			UpdateHours: 24,
		},
		QueueSize:      0,
		WorkerPoolSize: 0,
	}
}

func Load(dir string) (*Config, error) {
	cfg := Default()

	path := filepath.Join(dir, "config.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}

	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// EffectiveQueueSize returns the NFQueue/channel size, auto-scaling when not
// explicitly configured. See #45.
func (c *Config) EffectiveQueueSize() int {
	if c.QueueSize > 0 {
		return c.QueueSize
	}
	cores := runtime.NumCPU()
	switch {
	case cores >= 16:
		return 16384
	case cores >= 8:
		return 8192
	default:
		return 4096
	}
}

// EffectiveWorkerPoolSize returns the concurrent PID-resolution limit,
// auto-scaling when not explicitly configured. See #45.
func (c *Config) EffectiveWorkerPoolSize() int {
	if c.WorkerPoolSize > 0 {
		return c.WorkerPoolSize
	}
	n := runtime.NumCPU() * 2
	if n > 64 {
		return 64
	}
	if n < 8 {
		return 8
	}
	return n
}

func (c *Config) Save(dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, "config.json"), data, 0644)
}
