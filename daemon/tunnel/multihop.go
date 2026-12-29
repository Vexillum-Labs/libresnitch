package tunnel

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"
)

type Hop struct {
	TunnelName string
	Interface  string
	Endpoint   string
}

type MultiHopChain struct {
	Name string
	Hops []Hop
}

type MultiHopManager struct {
	mu      sync.Mutex
	chains  map[string]*MultiHopChain
	active  map[string]bool
	tunnMgr *Manager
}

func NewMultiHopManager(tunnMgr *Manager) *MultiHopManager {
	return &MultiHopManager{
		chains:  make(map[string]*MultiHopChain),
		active:  make(map[string]bool),
		tunnMgr: tunnMgr,
	}
}

func (m *MultiHopManager) AddChain(name string, tunnelNames []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(tunnelNames) < 2 {
		return fmt.Errorf("multi-hop chain requires at least 2 tunnels")
	}

	hops := make([]Hop, len(tunnelNames))
	for i, tn := range tunnelNames {
		cfg, ok := m.tunnMgr.GetConfig(tn)
		if !ok {
			return fmt.Errorf("tunnel %q not found", tn)
		}
		endpoint := ""
		if len(cfg.Peers) > 0 {
			endpoint = cfg.Peers[0].Endpoint
		}
		hops[i] = Hop{
			TunnelName: tn,
			Interface:  m.tunnMgr.IfName(tn),
			Endpoint:   endpoint,
		}
	}

	m.chains[name] = &MultiHopChain{Name: name, Hops: hops}
	return nil
}

func (m *MultiHopManager) RemoveChain(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.active[name] {
		return fmt.Errorf("chain %q is active, disconnect first", name)
	}
	delete(m.chains, name)
	return nil
}

func (m *MultiHopManager) Connect(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	chain, ok := m.chains[name]
	if !ok {
		return fmt.Errorf("chain %q not found", name)
	}
	if m.active[name] {
		return fmt.Errorf("chain %q already active", name)
	}

	for i, hop := range chain.Hops {
		if err := m.tunnMgr.Up(hop.TunnelName); err != nil {
			m.rollback(chain.Hops[:i])
			return fmt.Errorf("failed to bring up hop %d (%s): %w", i+1, hop.TunnelName, err)
		}

		if i > 0 {
			prevIface := chain.Hops[i-1].Interface
			if err := addRouteVia(hop.Endpoint, prevIface); err != nil {
				m.rollback(chain.Hops[:i+1])
				return fmt.Errorf("failed to route hop %d through hop %d: %w", i+1, i, err)
			}
		}
	}

	m.active[name] = true
	return nil
}

func (m *MultiHopManager) Disconnect(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	chain, ok := m.chains[name]
	if !ok {
		return fmt.Errorf("chain %q not found", name)
	}
	if !m.active[name] {
		return nil
	}

	for i := len(chain.Hops) - 1; i > 0; i-- {
		prevIface := chain.Hops[i-1].Interface
		removeRouteVia(chain.Hops[i].Endpoint, prevIface)
	}

	for i := len(chain.Hops) - 1; i >= 0; i-- {
		m.tunnMgr.Down(chain.Hops[i].TunnelName)
	}

	delete(m.active, name)
	return nil
}

func (m *MultiHopManager) List() []MultiHopChainState {
	m.mu.Lock()
	defer m.mu.Unlock()

	var result []MultiHopChainState
	for name, chain := range m.chains {
		state := MultiHopChainState{
			Name:   name,
			Active: m.active[name],
		}
		for _, h := range chain.Hops {
			state.Hops = append(state.Hops, HopState{
				TunnelName: h.TunnelName,
				Interface:  h.Interface,
				Endpoint:   h.Endpoint,
			})
		}
		result = append(result, state)
	}
	return result
}

type MultiHopChainState struct {
	Name   string
	Active bool
	Hops   []HopState
}

type HopState struct {
	TunnelName string
	Interface  string
	Endpoint   string
}

func (m *MultiHopManager) rollback(hops []Hop) {
	for i := len(hops) - 1; i >= 0; i-- {
		m.tunnMgr.Down(hops[i].TunnelName)
	}
}

func addRouteVia(endpoint, iface string) error {
	host := endpoint
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	if host == "" {
		return fmt.Errorf("empty endpoint host")
	}
	out, err := exec.Command("ip", "route", "add", host, "dev", iface).CombinedOutput()
	if err != nil {
		return fmt.Errorf("ip route add %s dev %s: %s: %w", host, iface, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func removeRouteVia(endpoint, iface string) {
	host := endpoint
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	if host != "" {
		exec.Command("ip", "route", "del", host, "dev", iface).Run()
	}
}
