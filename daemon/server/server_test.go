package server

import (
	"context"
	"net"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/procmon"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

func TestRecordAndGetConnections(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)

	for i := 0; i < 5; i++ {
		conn := &core.Connection{
			ID:       uint64(i + 1),
			Protocol: core.TCP,
			SrcIP:    net.ParseIP("192.168.1.10"),
			DstIP:    net.ParseIP("93.184.216.34"),
			DstPort:  uint16(443),
			Process:  &core.ProcessInfo{Comm: "curl", Path: "/usr/bin/curl"},
		}
		verdict := core.VerdictAllow
		if i%2 == 0 {
			verdict = core.VerdictDeny
		}
		s.RecordConnection(conn, verdict, "test-rule")
	}

	resp, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 3})
	if err != nil {
		t.Fatalf("GetConnections: %v", err)
	}
	if len(resp.Records) != 3 {
		t.Fatalf("expected 3 records, got %d", len(resp.Records))
	}
	if resp.Records[0].Connection.Id != 5 {
		t.Fatalf("expected most recent first (id=5), got id=%d", resp.Records[0].Connection.Id)
	}
}

func TestHistoryLimit(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)

	for i := 0; i < maxHistory+50; i++ {
		s.RecordConnection(&core.Connection{
			ID:    uint64(i),
			DstIP: net.ParseIP("1.2.3.4"),
		}, core.VerdictAllow, "")
	}

	s.historyMu.RLock()
	count := len(s.history)
	s.historyMu.RUnlock()

	if count != maxHistory {
		t.Fatalf("expected history capped at %d, got %d", maxHistory, count)
	}
}

func TestGetConnectionsZeroLimit(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)

	s.RecordConnection(&core.Connection{
		ID:    1,
		DstIP: net.ParseIP("1.2.3.4"),
	}, core.VerdictDeny, "")

	resp, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 0})
	if err != nil {
		t.Fatalf("GetConnections: %v", err)
	}
	if len(resp.Records) != 1 {
		t.Fatalf("expected all records (1), got %d", len(resp.Records))
	}
}

func TestGetAppCategoriesNilDB(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
	resp, err := s.GetAppCategories(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("GetAppCategories with nil DB: %v", err)
	}
	if len(resp.Apps) != 0 {
		t.Errorf("expected empty list, got %d apps", len(resp.Apps))
	}
}

func TestGetAppCategoriesWithDB(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
	cdb := procmon.NewCategoryDB()
	cdb.SetTestApps([]*procmon.AppInfo{
		{Name: "Firefox", Exec: "/usr/bin/firefox", Icon: "firefox", Category: "Browser", Categories: []string{"Network", "WebBrowser"}},
		{Name: "Code", Exec: "/usr/bin/code", Icon: "code", Category: "Development", Categories: []string{"Development", "IDE"}},
	})
	s.SetCategoryDB(cdb)

	resp, err := s.GetAppCategories(context.Background(), &pb.Empty{})
	if err != nil {
		t.Fatalf("GetAppCategories: %v", err)
	}
	if resp.Total != 2 {
		t.Errorf("total = %d, want 2", resp.Total)
	}
	if len(resp.Apps) != 2 {
		t.Fatalf("apps len = %d, want 2", len(resp.Apps))
	}

	found := false
	for _, a := range resp.Apps {
		if a.Name == "Firefox" && a.Category == "Browser" && a.ExecPath == "/usr/bin/firefox" {
			found = true
		}
	}
	if !found {
		t.Error("Firefox not found in response")
	}
}

func TestGetAppCategoryLookup(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
	cdb := procmon.NewCategoryDB()
	cdb.SetTestApps([]*procmon.AppInfo{
		{Name: "Firefox", Exec: "/usr/bin/firefox", Category: "Browser"},
	})
	s.SetCategoryDB(cdb)

	resp, err := s.GetAppCategory(context.Background(), &pb.AppCategoryRequest{ExecPath: "/usr/bin/firefox"})
	if err != nil {
		t.Fatalf("GetAppCategory: %v", err)
	}
	if resp.Name != "Firefox" {
		t.Errorf("name = %q, want Firefox", resp.Name)
	}
	if resp.Category != "Browser" {
		t.Errorf("category = %q, want Browser", resp.Category)
	}
}

func TestGetAppCategoryUnknown(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
	cdb := procmon.NewCategoryDB()
	s.SetCategoryDB(cdb)

	resp, err := s.GetAppCategory(context.Background(), &pb.AppCategoryRequest{ExecPath: "/usr/bin/unknown"})
	if err != nil {
		t.Fatalf("GetAppCategory: %v", err)
	}
	if resp.Category != "Other" {
		t.Errorf("category = %q, want Other for unknown app", resp.Category)
	}
}

func TestConnectionIncludesCategory(t *testing.T) {
	s := New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
	cdb := procmon.NewCategoryDB()
	cdb.SetTestApps([]*procmon.AppInfo{
		{Name: "Firefox", Exec: "/usr/bin/firefox", Icon: "firefox", Category: "Browser"},
	})
	s.SetCategoryDB(cdb)

	conn := &core.Connection{
		ID:       1,
		Protocol: core.TCP,
		SrcIP:    net.ParseIP("192.168.1.10"),
		DstIP:    net.ParseIP("93.184.216.34"),
		DstPort:  443,
		Process:  &core.ProcessInfo{Comm: "firefox", Path: "/usr/bin/firefox"},
	}
	s.RecordConnection(conn, core.VerdictAllow, "test-rule")

	resp, err := s.GetConnections(context.Background(), &pb.GetConnectionsRequest{Limit: 10})
	if err != nil {
		t.Fatalf("GetConnections: %v", err)
	}
	if len(resp.Records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(resp.Records))
	}
	proc := resp.Records[0].Connection.Process
	if proc == nil {
		t.Fatal("process is nil")
	}
	if proc.Category != "Browser" {
		t.Errorf("category = %q, want Browser", proc.Category)
	}
	if proc.AppName != "Firefox" {
		t.Errorf("app_name = %q, want Firefox", proc.AppName)
	}
	if proc.AppIcon != "firefox" {
		t.Errorf("app_icon = %q, want firefox", proc.AppIcon)
	}
}
