package rules

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

type Duration int

const (
	DurationOnce Duration = iota
	DurationSession
	DurationAlways
)

type Rule struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	Action    string `json:"action"`
	Duration  string `json:"duration"`
	Operator  string `json:"operator"`
	Operand   string `json:"operand"`
	Priority  int    `json:"priority"`
	ExpiresAt int64  `json:"expires_at,omitempty"`
	Shadow    bool   `json:"shadow,omitempty"`
	Trial     bool   `json:"trial,omitempty"`

	shadowHits uint64 // in-memory only, accessed atomically
}

func (r *Rule) ShadowHits() uint64 {
	return atomic.LoadUint64(&r.shadowHits)
}

type Engine struct {
	mu       sync.RWMutex
	rules    map[string]*Rule
	rulesDir string
}

func NewEngine() *Engine {
	return &Engine{
		rules: make(map[string]*Rule),
	}
}

func (e *Engine) LoadDir(dir string) error {
	e.rulesDir = dir

	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read rule %s: %w", entry.Name(), err)
		}
		var r Rule
		if err := json.Unmarshal(data, &r); err != nil {
			return fmt.Errorf("parse rule %s: %w", entry.Name(), err)
		}
		e.rules[r.ID] = &r
	}

	e.dedup()
	return nil
}

func (e *Engine) dedup() {
	type key struct{ operator, operand, action string }
	seen := make(map[key]string)
	var remove []string
	for id, r := range e.rules {
		k := key{r.Operator, r.Operand, r.Action}
		if existing, ok := seen[k]; ok {
			remove = append(remove, existing)
			seen[k] = id
		} else {
			seen[k] = id
		}
	}
	for _, id := range remove {
		delete(e.rules, id)
		if e.rulesDir != "" {
			os.Remove(filepath.Join(e.rulesDir, id+".json"))
		}
	}
}

func (e *Engine) SeedDefaults() {
	e.mu.Lock()
	defer e.mu.Unlock()

	defaults := []*Rule{
		{
			ID: "default-allow-dns", Name: "Allow DNS",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_port", Operand: "53", Priority: 100,
		},
		{
			ID: "default-allow-dot", Name: "Allow DNS-over-TLS",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_port", Operand: "853", Priority: 100,
		},
		{
			ID: "default-allow-localhost", Name: "Allow localhost",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "127.0.0.1", Priority: 100,
		},
		{
			ID: "default-allow-localhost6", Name: "Allow localhost IPv6",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "::1", Priority: 100,
		},
		{
			ID: "default-allow-mdns", Name: "Allow mDNS",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_port", Operand: "5353", Priority: 100,
		},
		{
			ID: "default-allow-ntp", Name: "Allow NTP",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_port", Operand: "123", Priority: 100,
		},
		{
			ID: "default-allow-dhcp", Name: "Allow DHCP",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_port", Operand: "67", Priority: 100,
		},
		{
			ID: "default-allow-lan-10", Name: "Allow LAN (10.0.0.0/8)",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "10.0.0.0/8", Priority: 90,
		},
		{
			ID: "default-allow-lan-172", Name: "Allow LAN (172.16.0.0/12)",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "172.16.0.0/12", Priority: 90,
		},
		{
			ID: "default-allow-lan-192", Name: "Allow LAN (192.168.0.0/16)",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "192.168.0.0/16", Priority: 90,
		},
		{
			ID: "default-allow-link-local", Name: "Allow link-local",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "dest_ip", Operand: "169.254.0.0/16", Priority: 90,
		},
		{
			ID: "default-allow-libresnitch-ui", Name: "Allow LibreSnitch UI",
			Enabled: true, Action: "allow", Duration: "always",
			Operator: "process_path", Operand: "/usr/local/bin/libresnitch-ui", Priority: 200,
		},
	}
	for _, r := range defaults {
		if _, exists := e.rules[r.ID]; !exists {
			e.rules[r.ID] = r
			e.saveRule(r)
		}
	}
}

func (e *Engine) StartCleanup() {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			e.removeExpired()
		}
	}()
}

func (e *Engine) removeExpired() {
	now := time.Now().Unix()
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, r := range e.rules {
		if r.ExpiresAt > 0 && r.ExpiresAt <= now {
			delete(e.rules, id)
			if e.rulesDir != "" {
				os.Remove(filepath.Join(e.rulesDir, id+".json"))
			}
		}
	}
}

func (e *Engine) Match(conn *core.Connection) *Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	now := time.Now().Unix()
	sorted := make([]*Rule, 0, len(e.rules))
	for _, r := range e.rules {
		if r.Enabled && (r.ExpiresAt == 0 || r.ExpiresAt > now) {
			sorted = append(sorted, r)
		}
	}
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Priority > sorted[j].Priority
	})

	for _, r := range sorted {
		if matchRule(r, conn) {
			if r.Shadow {
				atomic.AddUint64(&r.shadowHits, 1)
				continue
			}
			return r
		}
	}
	return nil
}

func matchRule(r *Rule, conn *core.Connection) bool {
	switch r.Operator {
	case "simple":
		return matchSimple(r.Operand, conn)
	case "regexp":
		return matchRegexp(r.Operand, conn)
	case "dest_port":
		return fmt.Sprintf("%d", conn.DstPort) == r.Operand
	case "dest_ip":
		if strings.Contains(r.Operand, "/") {
			_, cidr, err := net.ParseCIDR(r.Operand)
			if err == nil {
				return cidr.Contains(conn.DstIP)
			}
		}
		return conn.DstIP.String() == r.Operand
	case "dest_host":
		if strings.HasPrefix(r.Operand, "*.") {
			suffix := r.Operand[1:]
			return strings.HasSuffix(conn.DstHost, suffix) || conn.DstHost == r.Operand[2:]
		}
		return conn.DstHost == r.Operand
	case "process_path":
		if conn.Process != nil {
			return conn.Process.Path == r.Operand
		}
	case "process_name":
		if conn.Process != nil {
			return conn.Process.Comm == r.Operand
		}
	}
	return false
}

func matchSimple(operand string, conn *core.Connection) bool {
	if conn.Process != nil && conn.Process.Path == operand {
		return true
	}
	if conn.DstHost == operand {
		return true
	}
	if conn.DstIP.String() == operand {
		return true
	}
	return false
}

func matchRegexp(pattern string, conn *core.Connection) bool {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return false
	}
	if conn.Process != nil && re.MatchString(conn.Process.Path) {
		return true
	}
	if re.MatchString(conn.DstHost) {
		return true
	}
	return false
}

func (e *Engine) FindDuplicate(operator, operand, action string) *Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, r := range e.rules {
		if r.Operator == operator && r.Operand == operand && r.Action == action && r.Enabled {
			return r
		}
	}
	return nil
}

func (e *Engine) Add(r *Rule) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.rules[r.ID] = r
	return e.saveRule(r)
}

func (e *Engine) ConfirmTrial(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	r, ok := e.rules[id]
	if !ok {
		return fmt.Errorf("rule not found")
	}
	if !r.Trial {
		return fmt.Errorf("rule is not a trial")
	}
	r.Trial = false
	r.ExpiresAt = 0
	return e.saveRule(r)
}

func (e *Engine) Remove(id string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.rules, id)
	if e.rulesDir != "" {
		os.Remove(filepath.Join(e.rulesDir, id+".json"))
	}
	return nil
}

func (e *Engine) All() []*Rule {
	e.mu.RLock()
	defer e.mu.RUnlock()

	out := make([]*Rule, 0, len(e.rules))
	for _, r := range e.rules {
		out = append(out, r)
	}
	return out
}

type BulkAddResult struct {
	Added   int
	Skipped int
}

func (e *Engine) BulkAdd(rules []*Rule) BulkAddResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	var result BulkAddResult
	for _, r := range rules {
		found := false
		for _, existing := range e.rules {
			if existing.Operator == r.Operator && existing.Operand == r.Operand && existing.Action == r.Action && existing.Enabled {
				found = true
				break
			}
		}
		if found {
			result.Skipped++
			continue
		}
		e.rules[r.ID] = r
		e.saveRule(r)
		result.Added++
	}
	return result
}

func (e *Engine) saveRule(r *Rule) error {
	if e.rulesDir == "" || r.Duration == "session" {
		return nil
	}
	if err := os.MkdirAll(e.rulesDir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(e.rulesDir, r.ID+".json"), data, 0644)
}
