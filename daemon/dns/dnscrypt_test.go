package dns

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDNSCryptManagerAddServer(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())

	err := m.AddServer("cloudflare", "sdns://AgcAAAAAAAAABzEuMC4wLjEAEmRucy5jbG91ZGZsYXJlLmNvbQovZG5zLXF1ZXJ5")
	if err != nil {
		t.Fatalf("AddServer: %v", err)
	}

	servers := m.ListServers()
	if len(servers) != 1 {
		t.Fatalf("expected 1 server, got %d", len(servers))
	}
	if servers[0].Name != "cloudflare" {
		t.Errorf("name = %q", servers[0].Name)
	}
	if !servers[0].IsDefault {
		t.Error("first server should be default")
	}
}

func TestDNSCryptManagerAddServerInvalidStamp(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())

	err := m.AddServer("bad", "not-a-stamp")
	if err == nil {
		t.Error("expected error for invalid stamp")
	}
}

func TestDNSCryptManagerAddServerEmptyFields(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())

	if err := m.AddServer("", "sdns://test"); err == nil {
		t.Error("expected error for empty name")
	}
	if err := m.AddServer("name", ""); err == nil {
		t.Error("expected error for empty stamp")
	}
}

func TestDNSCryptManagerAddServerDuplicate(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("cf", "sdns://test1")

	err := m.AddServer("cf", "sdns://test2")
	if err == nil {
		t.Error("expected error for duplicate name")
	}
}

func TestDNSCryptManagerRemoveServer(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("cf", "sdns://test1")
	m.AddServer("google", "sdns://test2")

	err := m.RemoveServer("cf")
	if err != nil {
		t.Fatalf("RemoveServer: %v", err)
	}

	servers := m.ListServers()
	if len(servers) != 1 {
		t.Fatalf("expected 1, got %d", len(servers))
	}
	if servers[0].Name != "google" {
		t.Errorf("remaining server = %q", servers[0].Name)
	}
}

func TestDNSCryptManagerRemoveDefaultPromotes(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("first", "sdns://test1")
	m.AddServer("second", "sdns://test2")

	m.RemoveServer("first")

	servers := m.ListServers()
	if len(servers) != 1 {
		t.Fatalf("expected 1 server")
	}
	if !servers[0].IsDefault {
		t.Error("remaining server should become default")
	}
}

func TestDNSCryptManagerRemoveNonexistent(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	err := m.RemoveServer("nope")
	if err == nil {
		t.Error("expected error for nonexistent server")
	}
}

func TestDNSCryptManagerSetDefault(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("cf", "sdns://test1")
	m.AddServer("google", "sdns://test2")

	err := m.SetDefault("google")
	if err != nil {
		t.Fatalf("SetDefault: %v", err)
	}

	servers := m.ListServers()
	for _, s := range servers {
		if s.Name == "google" && !s.IsDefault {
			t.Error("google should be default")
		}
		if s.Name == "cf" && s.IsDefault {
			t.Error("cf should not be default")
		}
	}
}

func TestDNSCryptManagerSetDefaultNonexistent(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	err := m.SetDefault("nope")
	if err == nil {
		t.Error("expected error for nonexistent server")
	}
}

func TestDNSCryptManagerListenAddr(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	if m.ListenAddr() != "127.0.0.53:5354" {
		t.Errorf("default listen addr = %q", m.ListenAddr())
	}

	m.SetListenAddr("127.0.0.1:5300")
	if m.ListenAddr() != "127.0.0.1:5300" {
		t.Errorf("after set, listen addr = %q", m.ListenAddr())
	}
}

func TestDNSCryptManagerIsRunning(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	if m.IsRunning() {
		t.Error("should not be running initially")
	}
}

func TestDNSCryptManagerStopWhenNotRunning(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	err := m.Stop()
	if err != nil {
		t.Errorf("stop when not running should not error: %v", err)
	}
}

func TestDNSCryptManagerStartAlreadyRunning(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.running = true
	err := m.Start()
	if err == nil {
		t.Error("expected error when already running")
	}
	m.running = false
}

func TestDNSCryptManagerStartNoServers(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	err := m.Start()
	if err == nil {
		t.Error("expected error with no servers configured")
	}
}

func TestDNSCryptManagerWriteConfig(t *testing.T) {
	dir := t.TempDir()
	m := NewDNSCryptManager(dir)
	m.AddServer("cloudflare", "sdns://AgcAAAAAAAAABzEuMC4wLjE")
	m.AddServer("google", "sdns://AgUAAAAAAAAACDguOC44Ljg")

	confPath := filepath.Join(dir, "dnscrypt-proxy.toml")
	err := m.writeConfig(confPath)
	if err != nil {
		t.Fatalf("writeConfig: %v", err)
	}

	data, err := os.ReadFile(confPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "127.0.0.53:5354") {
		t.Error("config should contain listen address")
	}
	if !strings.Contains(content, "cloudflare") {
		t.Error("config should contain cloudflare server")
	}
	if !strings.Contains(content, "google") {
		t.Error("config should contain google server")
	}
	if !strings.Contains(content, "sdns://AgcAAAAAAAAABzEuMC4wLjE") {
		t.Error("config should contain cloudflare stamp")
	}
	if !strings.Contains(content, "cache = true") {
		t.Error("config should enable cache")
	}
	if !strings.Contains(content, "dnscrypt_servers = true") {
		t.Error("config should enable dnscrypt servers")
	}
}

func TestDNSCryptManagerWriteConfigNoServers(t *testing.T) {
	dir := t.TempDir()
	m := NewDNSCryptManager(dir)

	err := m.writeConfig(filepath.Join(dir, "test.toml"))
	if err == nil {
		t.Error("expected error with no servers")
	}
}

func TestDNSCryptManagerWriteConfigDefaultFirst(t *testing.T) {
	dir := t.TempDir()
	m := NewDNSCryptManager(dir)
	m.AddServer("alpha", "sdns://alpha")
	m.AddServer("beta", "sdns://beta")
	m.SetDefault("beta")

	confPath := filepath.Join(dir, "test.toml")
	m.writeConfig(confPath)

	data, _ := os.ReadFile(confPath)
	content := string(data)

	betaIdx := strings.Index(content, "beta")
	alphaIdx := strings.Index(content, "alpha")
	if betaIdx > alphaIdx {
		t.Error("default server (beta) should appear before non-default (alpha)")
	}
}

func TestDNSCryptManagerConcurrentAccess(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("cf", "sdns://test")

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = m.ListServers()
			_ = m.IsRunning()
			_ = m.ListenAddr()
		}()
	}
	wg.Wait()
}

func TestDNSCryptManagerListServersCopy(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	m.AddServer("cf", "sdns://test")

	servers := m.ListServers()
	servers[0].Name = "modified"

	original := m.ListServers()
	if original[0].Name != "cf" {
		t.Error("ListServers should return a copy")
	}
}

func TestDNSCryptManagerMultipleServers(t *testing.T) {
	m := NewDNSCryptManager(t.TempDir())
	names := []string{"cf", "google", "quad9", "adguard"}
	for i, name := range names {
		err := m.AddServer(name, "sdns://stamp"+name)
		if err != nil {
			t.Fatalf("AddServer %s: %v", name, err)
		}
		servers := m.ListServers()
		if len(servers) != i+1 {
			t.Errorf("after adding %s: len = %d, want %d", name, len(servers), i+1)
		}
	}

	servers := m.ListServers()
	defaultCount := 0
	for _, s := range servers {
		if s.IsDefault {
			defaultCount++
		}
	}
	if defaultCount != 1 {
		t.Errorf("expected exactly 1 default, got %d", defaultCount)
	}
	if !servers[0].IsDefault {
		t.Error("first added server should be default")
	}
}
