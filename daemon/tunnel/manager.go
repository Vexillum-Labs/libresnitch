package tunnel

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

type TunnelState struct {
	Name      string `json:"name"`
	Active    bool   `json:"active"`
	Endpoint  string `json:"endpoint"`
	Address   string `json:"address"`
	PublicKey string `json:"public_key"`
}

type Manager struct {
	mu        sync.RWMutex
	tunnels   map[string]*WireGuardConfig
	active    map[string]bool
	configDir string
	log       *logger.Logger
}

func NewManager(configDir string, log *logger.Logger) (*Manager, error) {
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return nil, fmt.Errorf("create tunnel config dir: %w", err)
	}
	m := &Manager{
		tunnels:   make(map[string]*WireGuardConfig),
		active:    make(map[string]bool),
		configDir: configDir,
		log:       log,
	}
	m.loadConfigs()
	return m, nil
}

func (m *Manager) loadConfigs() {
	entries, err := os.ReadDir(m.configDir)
	if err != nil {
		m.log.Warn("failed to read tunnel config dir: %v", err)
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".conf") {
			continue
		}
		path := filepath.Join(m.configDir, e.Name())
		cfg, err := ParseConfigFile(path)
		if err != nil {
			m.log.Warn("skip invalid tunnel config %s: %v", e.Name(), err)
			continue
		}
		m.tunnels[cfg.Name] = cfg
		m.log.Info("loaded tunnel config: %s", cfg.Name)
	}
}

func (m *Manager) ImportConfig(cfg *WireGuardConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cfg.Name == "" {
		return fmt.Errorf("tunnel name is required")
	}

	path := filepath.Join(m.configDir, cfg.Name+".conf")
	if err := writeConfigFile(path, cfg); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	m.tunnels[cfg.Name] = cfg
	m.log.Info("imported tunnel: %s", cfg.Name)
	return nil
}

func (m *Manager) RemoveTunnel(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.active[name] {
		if err := m.bringDown(name); err != nil {
			return fmt.Errorf("stop tunnel before remove: %w", err)
		}
	}

	path := filepath.Join(m.configDir, name+".conf")
	os.Remove(path)
	delete(m.tunnels, name)
	delete(m.active, name)
	m.log.Info("removed tunnel: %s", name)
	return nil
}

func (m *Manager) Up(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, ok := m.tunnels[name]
	if !ok {
		return fmt.Errorf("tunnel %q not found", name)
	}
	if m.active[name] {
		return fmt.Errorf("tunnel %q already active", name)
	}

	ifName := m.IfName(name)

	if err := run("ip", "link", "add", ifName, "type", "wireguard"); err != nil {
		return fmt.Errorf("create interface: %w", err)
	}

	confPath := filepath.Join(m.configDir, name+".conf")
	if err := run("wg", "setconf", ifName, confPath); err != nil {
		run("ip", "link", "del", ifName)
		return fmt.Errorf("setconf: %w", err)
	}

	for _, addr := range cfg.Address {
		if err := run("ip", "address", "add", addr, "dev", ifName); err != nil {
			m.log.Warn("add address %s: %v", addr, err)
		}
	}

	if cfg.MTU > 0 {
		run("ip", "link", "set", ifName, "mtu", fmt.Sprintf("%d", cfg.MTU))
	}

	if err := run("ip", "link", "set", ifName, "up"); err != nil {
		run("ip", "link", "del", ifName)
		return fmt.Errorf("bring up: %w", err)
	}

	for _, peer := range cfg.Peers {
		for _, allowed := range peer.AllowedIPs {
			if allowed == "0.0.0.0/0" || allowed == "::/0" {
				continue
			}
			run("ip", "route", "add", allowed, "dev", ifName)
		}
	}

	m.active[name] = true
	m.log.Info("tunnel %s is up on %s", name, ifName)
	return nil
}

func (m *Manager) Down(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.bringDown(name)
}

func (m *Manager) bringDown(name string) error {
	ifName := m.IfName(name)
	if err := run("ip", "link", "del", ifName); err != nil {
		return fmt.Errorf("delete interface %s: %w", ifName, err)
	}
	m.active[name] = false
	m.log.Info("tunnel %s is down", name)
	return nil
}

func (m *Manager) List() []TunnelState {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var out []TunnelState
	for name, cfg := range m.tunnels {
		ts := TunnelState{
			Name:    name,
			Active:  m.active[name],
			Address: strings.Join(cfg.Address, ", "),
		}
		if len(cfg.Peers) > 0 {
			ts.Endpoint = cfg.Peers[0].Endpoint
			ts.PublicKey = cfg.Peers[0].PublicKey
		}
		out = append(out, ts)
	}
	return out
}

func (m *Manager) GetConfig(name string) (*WireGuardConfig, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	cfg, ok := m.tunnels[name]
	return cfg, ok
}

func (m *Manager) IsActive(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.active[name]
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name := range m.active {
		if m.active[name] {
			m.bringDown(name)
		}
	}
}

func (m *Manager) IfName(tunnelName string) string {
	name := "ls-" + tunnelName
	if len(name) > 15 {
		name = name[:15]
	}
	return name
}

func run(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s (%w)", name, strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

func writeConfigFile(path string, cfg *WireGuardConfig) error {
	var b strings.Builder
	b.WriteString("[Interface]\n")
	b.WriteString(fmt.Sprintf("PrivateKey = %s\n", cfg.PrivateKey))
	if len(cfg.Address) > 0 {
		b.WriteString(fmt.Sprintf("Address = %s\n", strings.Join(cfg.Address, ", ")))
	}
	if len(cfg.DNS) > 0 {
		b.WriteString(fmt.Sprintf("DNS = %s\n", strings.Join(cfg.DNS, ", ")))
	}
	if cfg.MTU > 0 {
		b.WriteString(fmt.Sprintf("MTU = %d\n", cfg.MTU))
	}

	for _, p := range cfg.Peers {
		b.WriteString("\n[Peer]\n")
		b.WriteString(fmt.Sprintf("PublicKey = %s\n", p.PublicKey))
		if p.PresharedKey != "" {
			b.WriteString(fmt.Sprintf("PresharedKey = %s\n", p.PresharedKey))
		}
		if p.Endpoint != "" {
			b.WriteString(fmt.Sprintf("Endpoint = %s\n", p.Endpoint))
		}
		if len(p.AllowedIPs) > 0 {
			b.WriteString(fmt.Sprintf("AllowedIPs = %s\n", strings.Join(p.AllowedIPs, ", ")))
		}
		if p.PersistentKeepalive > 0 {
			b.WriteString(fmt.Sprintf("PersistentKeepalive = %d\n", p.PersistentKeepalive))
		}
	}

	return os.WriteFile(path, []byte(b.String()), 0600)
}
