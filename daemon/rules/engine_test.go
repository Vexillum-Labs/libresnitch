package rules

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
)

func TestMatchProcessPath(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-1",
		Name:     "allow firefox",
		Enabled:  true,
		Action:   "allow",
		Operator: "process_path",
		Operand:  "/usr/lib/firefox/firefox",
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		SrcIP:    net.ParseIP("192.168.1.10"),
		DstIP:    net.ParseIP("93.184.216.34"),
		DstPort:  443,
		Process: &core.ProcessInfo{
			Path: "/usr/lib/firefox/firefox",
			Comm: "firefox",
		},
	}

	r := e.Match(conn)
	if r == nil {
		t.Fatal("expected rule match")
	}
	if r.Action != "allow" {
		t.Fatalf("expected allow, got %s", r.Action)
	}
}

func TestMatchNoRule(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-1",
		Name:     "allow firefox",
		Enabled:  true,
		Action:   "allow",
		Operator: "process_path",
		Operand:  "/usr/lib/firefox/firefox",
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		SrcIP:    net.ParseIP("192.168.1.10"),
		DstIP:    net.ParseIP("93.184.216.34"),
		DstPort:  443,
		Process: &core.ProcessInfo{
			Path: "/usr/bin/curl",
			Comm: "curl",
		},
	}

	r := e.Match(conn)
	if r != nil {
		t.Fatal("expected no match")
	}
}

func TestMatchDisabledRule(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-1",
		Name:     "deny all",
		Enabled:  false,
		Action:   "deny",
		Operator: "simple",
		Operand:  "/usr/bin/curl",
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		DstIP:    net.ParseIP("1.2.3.4"),
		Process:  &core.ProcessInfo{Path: "/usr/bin/curl"},
	}

	if e.Match(conn) != nil {
		t.Fatal("disabled rule should not match")
	}
}

func TestMatchDestPort(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-port",
		Name:     "deny port 22",
		Enabled:  true,
		Action:   "deny",
		Operator: "dest_port",
		Operand:  "22",
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		DstIP:    net.ParseIP("10.0.0.1"),
		DstPort:  22,
	}

	r := e.Match(conn)
	if r == nil {
		t.Fatal("expected match on port 22")
	}
	if r.Action != "deny" {
		t.Fatalf("expected deny, got %s", r.Action)
	}
}

func TestMatchDestHost(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-host",
		Name:     "allow github",
		Enabled:  true,
		Action:   "allow",
		Operator: "dest_host",
		Operand:  "github.com",
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		DstIP:    net.ParseIP("140.82.121.3"),
		DstHost:  "github.com",
		DstPort:  443,
	}

	r := e.Match(conn)
	if r == nil {
		t.Fatal("expected match on github.com")
	}
}

func TestMatchRegexp(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "test-regex",
		Name:     "allow google",
		Enabled:  true,
		Action:   "allow",
		Operator: "regexp",
		Operand:  `.*\.google\.com$`,
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		DstIP:    net.ParseIP("142.250.80.46"),
		DstHost:  "www.google.com",
		DstPort:  443,
	}

	r := e.Match(conn)
	if r == nil {
		t.Fatal("expected regexp match")
	}
}

func TestLoadDir(t *testing.T) {
	dir := t.TempDir()
	rule := `{"id":"r1","name":"test","enabled":true,"action":"allow","operator":"simple","operand":"test"}`
	os.WriteFile(filepath.Join(dir, "r1.json"), []byte(rule), 0644)

	e := NewEngine()
	if err := e.LoadDir(dir); err != nil {
		t.Fatalf("load dir: %v", err)
	}

	all := e.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(all))
	}
	if all[0].ID != "r1" {
		t.Fatalf("expected r1, got %s", all[0].ID)
	}
}

func TestPersistAndRemove(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine()
	e.rulesDir = dir

	e.Add(&Rule{
		ID:       "persist-1",
		Name:     "persisted",
		Enabled:  true,
		Action:   "deny",
		Duration: "always",
		Operator: "simple",
		Operand:  "test",
	})

	if _, err := os.Stat(filepath.Join(dir, "persist-1.json")); err != nil {
		t.Fatalf("rule file not created: %v", err)
	}

	e.Remove("persist-1")

	if _, err := os.Stat(filepath.Join(dir, "persist-1.json")); !os.IsNotExist(err) {
		t.Fatal("rule file not removed")
	}
}

func TestPriorityOrder(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{
		ID:       "low",
		Name:     "deny all curl",
		Enabled:  true,
		Action:   "deny",
		Operator: "process_path",
		Operand:  "/usr/bin/curl",
		Priority: 0,
	})
	e.Add(&Rule{
		ID:       "high",
		Name:     "allow curl to github",
		Enabled:  true,
		Action:   "allow",
		Operator: "dest_host",
		Operand:  "github.com",
		Priority: 10,
	})

	conn := &core.Connection{
		Protocol: core.TCP,
		DstIP:    net.ParseIP("140.82.121.3"),
		DstHost:  "github.com",
		DstPort:  443,
		Process:  &core.ProcessInfo{Path: "/usr/bin/curl", Comm: "curl"},
	}

	r := e.Match(conn)
	if r == nil {
		t.Fatal("expected rule match")
	}
	if r.ID != "high" {
		t.Fatalf("expected high-priority rule (allow), got %s (%s)", r.ID, r.Action)
	}
}

func TestBulkAdd(t *testing.T) {
	e := NewEngine()
	rules := []*Rule{
		{ID: "b1", Name: "deny a.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "a.com"},
		{ID: "b2", Name: "deny b.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "b.com"},
		{ID: "b3", Name: "deny c.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "c.com"},
	}

	result := e.BulkAdd(rules)
	if result.Added != 3 {
		t.Fatalf("expected 3 added, got %d", result.Added)
	}
	if result.Skipped != 0 {
		t.Fatalf("expected 0 skipped, got %d", result.Skipped)
	}
	if len(e.All()) != 3 {
		t.Fatalf("expected 3 rules total, got %d", len(e.All()))
	}
}

func TestBulkAddSkipsDuplicates(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{ID: "existing", Name: "deny a.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "a.com"})

	rules := []*Rule{
		{ID: "b1", Name: "deny a.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "a.com"},
		{ID: "b2", Name: "deny b.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "b.com"},
	}

	result := e.BulkAdd(rules)
	if result.Added != 1 {
		t.Fatalf("expected 1 added, got %d", result.Added)
	}
	if result.Skipped != 1 {
		t.Fatalf("expected 1 skipped, got %d", result.Skipped)
	}
}

func TestBulkAddDifferentActionNotDuplicate(t *testing.T) {
	e := NewEngine()
	e.Add(&Rule{ID: "existing", Name: "deny a.com", Enabled: true, Action: "deny", Operator: "dest_host", Operand: "a.com"})

	rules := []*Rule{
		{ID: "b1", Name: "allow a.com", Enabled: true, Action: "allow", Operator: "dest_host", Operand: "a.com"},
	}

	result := e.BulkAdd(rules)
	if result.Added != 1 {
		t.Fatalf("expected 1 added (different action), got %d", result.Added)
	}
}

func TestBulkAddEmpty(t *testing.T) {
	e := NewEngine()
	result := e.BulkAdd(nil)
	if result.Added != 0 || result.Skipped != 0 {
		t.Fatalf("expected 0/0, got %d/%d", result.Added, result.Skipped)
	}
}

func TestSessionRuleNotPersisted(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine()
	e.rulesDir = dir

	e.Add(&Rule{
		ID:       "session-1",
		Name:     "session only",
		Enabled:  true,
		Action:   "allow",
		Duration: "session",
		Operator: "simple",
		Operand:  "test",
	})

	if _, err := os.Stat(filepath.Join(dir, "session-1.json")); !os.IsNotExist(err) {
		t.Fatal("session rule should not be persisted to disk")
	}

	if e.Match(&core.Connection{
		DstIP:   net.ParseIP("1.1.1.1"),
		Process: &core.ProcessInfo{Path: "test"},
	}) == nil {
		t.Fatal("session rule should still match in memory")
	}
}
