package dns

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"text/template"
)

type DNSCryptServer struct {
	Name      string `json:"name"`
	Stamp     string `json:"stamp"`
	IsDefault bool   `json:"is_default"`
}

type DNSCryptConfig struct {
	ListenAddr string
	Servers    []DNSCryptServer
	LogFile    string
}

type DNSCryptManager struct {
	mu         sync.Mutex
	configDir  string
	listenAddr string
	servers    []DNSCryptServer
	cmd        *exec.Cmd
	running    bool
}

func NewDNSCryptManager(configDir string) *DNSCryptManager {
	return &DNSCryptManager{
		configDir:  configDir,
		listenAddr: "127.0.0.53:5354",
	}
}

func (m *DNSCryptManager) SetListenAddr(addr string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.listenAddr = addr
}

func (m *DNSCryptManager) AddServer(name, stamp string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if name == "" || stamp == "" {
		return fmt.Errorf("name and stamp are required")
	}

	if !strings.HasPrefix(stamp, "sdns://") {
		return fmt.Errorf("invalid DNSCrypt stamp: must start with sdns://")
	}

	for _, s := range m.servers {
		if s.Name == name {
			return fmt.Errorf("server %q already exists", name)
		}
	}

	m.servers = append(m.servers, DNSCryptServer{
		Name:      name,
		Stamp:     stamp,
		IsDefault: len(m.servers) == 0,
	})
	return nil
}

func (m *DNSCryptManager) RemoveServer(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	idx := -1
	for i, s := range m.servers {
		if s.Name == name {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf("server %q not found", name)
	}

	wasDefault := m.servers[idx].IsDefault
	m.servers = append(m.servers[:idx], m.servers[idx+1:]...)
	if wasDefault && len(m.servers) > 0 {
		m.servers[0].IsDefault = true
	}
	return nil
}

func (m *DNSCryptManager) ListServers() []DNSCryptServer {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]DNSCryptServer, len(m.servers))
	copy(out, m.servers)
	return out
}

func (m *DNSCryptManager) SetDefault(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	found := false
	for i := range m.servers {
		if m.servers[i].Name == name {
			m.servers[i].IsDefault = true
			found = true
		} else {
			m.servers[i].IsDefault = false
		}
	}
	if !found {
		return fmt.Errorf("server %q not found", name)
	}
	return nil
}

func (m *DNSCryptManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return fmt.Errorf("dnscrypt-proxy already running")
	}

	binPath, err := exec.LookPath("dnscrypt-proxy")
	if err != nil {
		return fmt.Errorf("dnscrypt-proxy not found in PATH: install it with your package manager")
	}

	confPath := filepath.Join(m.configDir, "dnscrypt-proxy.toml")
	if err := m.writeConfig(confPath); err != nil {
		return fmt.Errorf("write config: %w", err)
	}

	m.cmd = exec.Command(binPath, "-config", confPath)
	m.cmd.Stdout = nil
	m.cmd.Stderr = nil
	if err := m.cmd.Start(); err != nil {
		return fmt.Errorf("start dnscrypt-proxy: %w", err)
	}

	m.running = true
	go func() {
		m.cmd.Wait()
		m.mu.Lock()
		m.running = false
		m.mu.Unlock()
	}()

	return nil
}

func (m *DNSCryptManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running || m.cmd == nil || m.cmd.Process == nil {
		m.running = false
		return nil
	}

	if err := m.cmd.Process.Signal(os.Interrupt); err != nil {
		m.cmd.Process.Kill()
	}
	m.running = false
	return nil
}

func (m *DNSCryptManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

func (m *DNSCryptManager) ListenAddr() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.listenAddr
}

var configTmpl = template.Must(template.New("dnscrypt").Parse(`
listen_addresses = ['{{.ListenAddr}}']
max_clients = 250
ipv4_servers = true
ipv6_servers = false
dnscrypt_servers = true
doh_servers = true
require_dnssec = false
require_nolog = true
require_nofilter = true
force_tcp = false
timeout = 5000
keepalive = 30
log_level = 2
{{- if .LogFile}}
log_file = '{{.LogFile}}'
{{- end}}
use_syslog = false
cache = true
cache_size = 4096
cache_min_ttl = 2400
cache_max_ttl = 86400
cache_neg_min_ttl = 60
cache_neg_max_ttl = 600

[static]
{{- range .Servers}}
  [static.'{{.Name}}']
  stamp = '{{.Stamp}}'
{{- end}}
`))

func (m *DNSCryptManager) writeConfig(path string) error {
	dir := filepath.Dir(path)
	os.MkdirAll(dir, 0755)

	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var servers []DNSCryptServer
	for _, s := range m.servers {
		if s.IsDefault {
			servers = append([]DNSCryptServer{s}, servers...)
		} else {
			servers = append(servers, s)
		}
	}
	if len(servers) == 0 {
		return fmt.Errorf("no servers configured")
	}

	return configTmpl.Execute(f, DNSCryptConfig{
		ListenAddr: m.listenAddr,
		Servers:    servers,
		LogFile:    filepath.Join(dir, "dnscrypt-proxy.log"),
	})
}
