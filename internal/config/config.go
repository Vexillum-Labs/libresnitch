package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type Config struct {
	LogLevel       string `json:"log_level"`
	RulesDir       string `json:"rules_dir"`
	UISocket       string `json:"ui_socket"`
	DefaultAction  string `json:"default_action"`
	DefaultTimeout int    `json:"default_timeout"`
	Interceptor    string `json:"interceptor"`
}

func Default() *Config {
	return &Config{
		LogLevel:       "info",
		RulesDir:       "/etc/libresnitch/rules",
		UISocket:       "unix:///var/run/libresnitch.sock",
		DefaultAction:  "prompt",
		DefaultTimeout: 15,
		Interceptor:    "ebpf",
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
