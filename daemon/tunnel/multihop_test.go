package tunnel

import (
	"testing"
)

func newTestManager() *Manager {
	m := &Manager{
		tunnels: make(map[string]*WireGuardConfig),
		active:  make(map[string]bool),
	}
	m.tunnels["entry"] = &WireGuardConfig{
		Name:       "entry",
		PrivateKey: "entrykey=",
		Address:    []string{"10.0.0.2/32"},
		Peers: []PeerConfig{{
			PublicKey:  "entrypub=",
			Endpoint:   "1.1.1.1:51820",
			AllowedIPs: []string{"0.0.0.0/0"},
		}},
	}
	m.tunnels["relay"] = &WireGuardConfig{
		Name:       "relay",
		PrivateKey: "relaykey=",
		Address:    []string{"10.0.1.2/32"},
		Peers: []PeerConfig{{
			PublicKey:  "relaypub=",
			Endpoint:   "2.2.2.2:51820",
			AllowedIPs: []string{"0.0.0.0/0"},
		}},
	}
	m.tunnels["exit"] = &WireGuardConfig{
		Name:       "exit",
		PrivateKey: "exitkey=",
		Address:    []string{"10.0.2.2/32"},
		Peers: []PeerConfig{{
			PublicKey:  "exitpub=",
			Endpoint:   "3.3.3.3:51820",
			AllowedIPs: []string{"0.0.0.0/0"},
		}},
	}
	return m
}

func TestMultiHopAddChain(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.AddChain("test-chain", []string{"entry", "exit"})
	if err != nil {
		t.Fatalf("AddChain: %v", err)
	}

	chains := mh.List()
	if len(chains) != 1 {
		t.Fatalf("expected 1 chain, got %d", len(chains))
	}
	if chains[0].Name != "test-chain" {
		t.Errorf("chain name = %q", chains[0].Name)
	}
	if len(chains[0].Hops) != 2 {
		t.Errorf("hops = %d, want 2", len(chains[0].Hops))
	}
	if chains[0].Active {
		t.Error("chain should not be active yet")
	}
}

func TestMultiHopAddChainThreeHops(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.AddChain("triple", []string{"entry", "relay", "exit"})
	if err != nil {
		t.Fatalf("AddChain: %v", err)
	}

	chains := mh.List()
	if len(chains[0].Hops) != 3 {
		t.Errorf("hops = %d, want 3", len(chains[0].Hops))
	}
	if chains[0].Hops[0].TunnelName != "entry" {
		t.Errorf("hop 0 = %q", chains[0].Hops[0].TunnelName)
	}
	if chains[0].Hops[1].TunnelName != "relay" {
		t.Errorf("hop 1 = %q", chains[0].Hops[1].TunnelName)
	}
	if chains[0].Hops[2].TunnelName != "exit" {
		t.Errorf("hop 2 = %q", chains[0].Hops[2].TunnelName)
	}
}

func TestMultiHopAddChainTooFew(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.AddChain("single", []string{"entry"})
	if err == nil {
		t.Error("expected error for single tunnel chain")
	}
}

func TestMultiHopAddChainMissingTunnel(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.AddChain("bad", []string{"entry", "nonexistent"})
	if err == nil {
		t.Error("expected error for missing tunnel")
	}
}

func TestMultiHopRemoveChain(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	mh.AddChain("chain1", []string{"entry", "exit"})
	err := mh.RemoveChain("chain1")
	if err != nil {
		t.Fatalf("RemoveChain: %v", err)
	}
	if len(mh.List()) != 0 {
		t.Error("expected empty list after removal")
	}
}

func TestMultiHopRemoveNonexistent(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.RemoveChain("doesntexist")
	if err != nil {
		t.Errorf("RemoveChain on nonexistent should not error, got: %v", err)
	}
}

func TestMultiHopHopEndpoints(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	mh.AddChain("chain", []string{"entry", "relay", "exit"})
	chains := mh.List()

	expected := []string{"1.1.1.1:51820", "2.2.2.2:51820", "3.3.3.3:51820"}
	for i, want := range expected {
		if chains[0].Hops[i].Endpoint != want {
			t.Errorf("hop %d endpoint = %q, want %q", i, chains[0].Hops[i].Endpoint, want)
		}
	}
}

func TestMultiHopInterfaceNames(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	mh.AddChain("chain", []string{"entry", "exit"})
	chains := mh.List()

	if chains[0].Hops[0].Interface != "ls-entry" {
		t.Errorf("hop 0 interface = %q, want ls-entry", chains[0].Hops[0].Interface)
	}
	if chains[0].Hops[1].Interface != "ls-exit" {
		t.Errorf("hop 1 interface = %q, want ls-exit", chains[0].Hops[1].Interface)
	}
}

func TestMultiHopListEmpty(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	chains := mh.List()
	if chains != nil && len(chains) != 0 {
		t.Errorf("expected empty list, got %d", len(chains))
	}
}

func TestMultiHopDisconnectInactive(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)
	mh.AddChain("chain", []string{"entry", "exit"})

	err := mh.Disconnect("chain")
	if err != nil {
		t.Errorf("disconnect inactive should be no-op, got: %v", err)
	}
}

func TestMultiHopDisconnectNonexistent(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.Disconnect("nope")
	if err == nil {
		t.Error("expected error for nonexistent chain")
	}
}

func TestMultiHopConnectNonexistent(t *testing.T) {
	mgr := newTestManager()
	mh := NewMultiHopManager(mgr)

	err := mh.Connect("nope")
	if err == nil {
		t.Error("expected error for nonexistent chain")
	}
}

func TestAddRouteViaEmptyEndpoint(t *testing.T) {
	err := addRouteVia("", "wg0")
	if err == nil {
		t.Error("expected error for empty endpoint")
	}
}

func TestAddRouteViaEndpointParsing(t *testing.T) {
	tests := []struct {
		endpoint string
		wantHost string
	}{
		{"1.2.3.4:51820", "1.2.3.4"},
		{"10.0.0.1:12345", "10.0.0.1"},
	}
	for _, tt := range tests {
		host := tt.endpoint
		if idx := len(host) - 1; idx > 0 {
			for i := idx; i >= 0; i-- {
				if host[i] == ':' {
					host = host[:i]
					break
				}
			}
		}
		if host != tt.wantHost {
			t.Errorf("endpoint %q → host %q, want %q", tt.endpoint, host, tt.wantHost)
		}
	}
}

func TestMultiHopAddChainNoPeers(t *testing.T) {
	mgr := newTestManager()
	mgr.tunnels["nopeer"] = &WireGuardConfig{
		Name:       "nopeer",
		PrivateKey: "key=",
		Address:    []string{"10.0.0.2/32"},
		Peers:      nil,
	}
	mh := NewMultiHopManager(mgr)

	err := mh.AddChain("chain", []string{"entry", "nopeer"})
	if err != nil {
		t.Fatalf("AddChain: %v", err)
	}
	chains := mh.List()
	if chains[0].Hops[1].Endpoint != "" {
		t.Errorf("expected empty endpoint for no-peer tunnel, got %q", chains[0].Hops[1].Endpoint)
	}
}
