package tunnel

import (
	"fmt"
	"os/exec"
	"strings"
	"sync"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

const (
	splitMark     = 0x4C53 // "LS" in hex
	splitTable    = 400
	splitPriority = 100
)

type SplitRoute struct {
	ProcessPath string `json:"process_path"`
	TunnelName  string `json:"tunnel_name"`
}

type SplitTunneling struct {
	mu     sync.RWMutex
	routes map[string]string // process path -> tunnel name
	active bool
	log    *logger.Logger
	mgr    *Manager
}

func NewSplitTunneling(mgr *Manager, log *logger.Logger) *SplitTunneling {
	return &SplitTunneling{
		routes: make(map[string]string),
		log:    log,
		mgr:    mgr,
	}
}

func (s *SplitTunneling) AddRoute(processPath, tunnelName string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.mgr.IsActive(tunnelName) {
		return fmt.Errorf("tunnel %q is not active", tunnelName)
	}

	s.routes[processPath] = tunnelName

	if s.active {
		return s.applyRoute(processPath)
	}
	return nil
}

func (s *SplitTunneling) RemoveRoute(processPath string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.routes, processPath)

	if s.active {
		return s.removeProcessMark(processPath)
	}
	return nil
}

func (s *SplitTunneling) Enable() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.active {
		return nil
	}

	if err := s.setupPolicyRouting(); err != nil {
		return fmt.Errorf("setup policy routing: %w", err)
	}

	for proc := range s.routes {
		if err := s.applyRoute(proc); err != nil {
			s.log.Warn("failed to apply route for %s: %v", proc, err)
		}
	}

	s.active = true
	s.log.Info("split tunneling enabled with %d routes", len(s.routes))
	return nil
}

func (s *SplitTunneling) Disable() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.active {
		return nil
	}

	s.cleanupPolicyRouting()
	s.active = false
	s.log.Info("split tunneling disabled")
	return nil
}

func (s *SplitTunneling) ListRoutes() []SplitRoute {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var out []SplitRoute
	for proc, tun := range s.routes {
		out = append(out, SplitRoute{ProcessPath: proc, TunnelName: tun})
	}
	return out
}

func (s *SplitTunneling) IsEnabled() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.active
}

func (s *SplitTunneling) setupPolicyRouting() error {
	markHex := fmt.Sprintf("0x%x", splitMark)

	if err := runSilent("ip", "rule", "add", "fwmark", markHex, "table", fmt.Sprintf("%d", splitTable), "priority", fmt.Sprintf("%d", splitPriority)); err != nil {
		return fmt.Errorf("add ip rule: %w", err)
	}

	return nil
}

func (s *SplitTunneling) cleanupPolicyRouting() {
	markHex := fmt.Sprintf("0x%x", splitMark)

	for proc := range s.routes {
		s.removeProcessMark(proc)
	}

	runSilent("ip", "rule", "del", "fwmark", markHex, "table", fmt.Sprintf("%d", splitTable))
	runSilent("ip", "route", "flush", "table", fmt.Sprintf("%d", splitTable))
}

func (s *SplitTunneling) applyRoute(processPath string) error {
	tunnelName, ok := s.routes[processPath]
	if !ok {
		return nil
	}

	ifName := s.mgr.IfName(tunnelName)
	tableStr := fmt.Sprintf("%d", splitTable)
	markStr := fmt.Sprintf("0x%x", splitMark)

	runSilent("ip", "route", "replace", "default", "dev", ifName, "table", tableStr)

	uid, err := getUIDForProcess(processPath)
	if err != nil {
		s.log.Warn("could not resolve UID for %s, using cgroup mark: %v", processPath, err)
		return runSilent("iptables", "-t", "mangle", "-A", "OUTPUT",
			"-m", "owner", "--cmd-owner", processPath,
			"-j", "MARK", "--set-mark", markStr)
	}

	return runSilent("iptables", "-t", "mangle", "-A", "OUTPUT",
		"-m", "owner", "--uid-owner", uid,
		"-j", "MARK", "--set-mark", markStr)
}

func (s *SplitTunneling) removeProcessMark(processPath string) error {
	markStr := fmt.Sprintf("0x%x", splitMark)

	uid, err := getUIDForProcess(processPath)
	if err != nil {
		return runSilent("iptables", "-t", "mangle", "-D", "OUTPUT",
			"-m", "owner", "--cmd-owner", processPath,
			"-j", "MARK", "--set-mark", markStr)
	}

	return runSilent("iptables", "-t", "mangle", "-D", "OUTPUT",
		"-m", "owner", "--uid-owner", uid,
		"-j", "MARK", "--set-mark", markStr)
}

func getUIDForProcess(processPath string) (string, error) {
	out, err := exec.Command("stat", "-c", "%u", processPath).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func runSilent(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %s (%w)", name, strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}
