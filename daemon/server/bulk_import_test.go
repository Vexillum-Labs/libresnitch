package server

import (
	"context"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
	"github.com/Vexillum-Labs/libresnitch/daemon/rules"
	"github.com/Vexillum-Labs/libresnitch/daemon/statistics"
	pb "github.com/Vexillum-Labs/libresnitch/proto"
)

func newBulkTestServer() *Server {
	return New(rules.NewEngine(), statistics.New(), dns.NewTracker(), nil, "test", core.VerdictDeny)
}

func TestBulkAddRulesOperands(t *testing.T) {
	s := newBulkTestServer()
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Action:   "deny",
		Operator: "dest_host",
		Operands: []string{"ads.example.com", "tracker.example.com", "spam.example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Ok {
		t.Fatalf("expected ok, got: %s", resp.Message)
	}
	if resp.Added != 3 {
		t.Fatalf("expected 3 added, got %d", resp.Added)
	}
	if resp.Skipped != 0 {
		t.Fatalf("expected 0 skipped, got %d", resp.Skipped)
	}
}

func TestBulkAddRulesDefaults(t *testing.T) {
	s := newBulkTestServer()
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Operands: []string{"example.com"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Ok || resp.Added != 1 {
		t.Fatalf("expected 1 added with defaults, got added=%d ok=%v", resp.Added, resp.Ok)
	}
}

func TestBulkAddRulesEmpty(t *testing.T) {
	s := newBulkTestServer()
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Ok {
		t.Fatal("expected not ok for empty import")
	}
}

func TestBulkAddRulesSkipsCommentsAndBlanks(t *testing.T) {
	s := newBulkTestServer()
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Operands: []string{"good.com", "# comment", "!exception", "", "  ", "also-good.com"},
		Action:   "deny",
		Operator: "dest_host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Added != 2 {
		t.Fatalf("expected 2 added (skipping comments/blanks), got %d", resp.Added)
	}
}

func TestBulkAddRulesDuplicates(t *testing.T) {
	s := newBulkTestServer()
	s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Operands: []string{"dupe.com"},
		Action:   "deny",
		Operator: "dest_host",
	})
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		Operands: []string{"dupe.com", "new.com"},
		Action:   "deny",
		Operator: "dest_host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Added != 1 {
		t.Fatalf("expected 1 added, got %d", resp.Added)
	}
	if resp.Skipped != 1 {
		t.Fatalf("expected 1 skipped, got %d", resp.Skipped)
	}
}

func TestBulkAddRulesRawTextPlain(t *testing.T) {
	s := newBulkTestServer()
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		RawText:  "ad1.com\nad2.com\n# comment\nad3.com",
		Action:   "deny",
		Operator: "dest_host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Added != 3 {
		t.Fatalf("expected 3 added from plain text, got %d", resp.Added)
	}
}

func TestBulkAddRulesRawTextHostsFormat(t *testing.T) {
	s := newBulkTestServer()
	hosts := "# Ad servers\n0.0.0.0 ads.example.com\n127.0.0.1 tracker.example.com\n# comment\n0.0.0.0 spam.example.com\n"
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		RawText:  hosts,
		Format:   "hosts",
		Action:   "deny",
		Operator: "dest_host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Added != 3 {
		t.Fatalf("expected 3 added from hosts format, got %d", resp.Added)
	}
}

func TestBulkAddRulesRawTextCSVFormat(t *testing.T) {
	s := newBulkTestServer()
	csv := "domain,category\nads.example.com,ads\ntracker.example.com,tracking\n"
	resp, err := s.BulkAddRules(context.Background(), &pb.BulkAddRulesRequest{
		RawText:  csv,
		Format:   "csv",
		Action:   "deny",
		Operator: "dest_host",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Added != 3 {
		t.Fatalf("expected 3 added from csv format (header + 2 data rows), got %d", resp.Added)
	}
}

func TestParseBulkTextPlain(t *testing.T) {
	text := "a.com\nb.com\n# skip\n! skip\n\nc.com"
	got := parseBulkText(text, "")
	if len(got) != 3 {
		t.Fatalf("expected 3 entries, got %d: %v", len(got), got)
	}
}

func TestParseBulkTextHosts(t *testing.T) {
	text := "0.0.0.0 ads.example.com\n127.0.0.1 tracker.example.com\n192.168.1.1 not-a-block\n"
	got := parseBulkText(text, "hosts")
	if len(got) != 2 {
		t.Fatalf("expected 2 host entries (0.0.0.0 and 127.0.0.1 only), got %d: %v", len(got), got)
	}
	if got[0] != "ads.example.com" {
		t.Fatalf("expected ads.example.com, got %s", got[0])
	}
}

func TestParseBulkTextCSV(t *testing.T) {
	text := "domain,category\na.com,ads\nb.com,tracking"
	got := parseBulkText(text, "csv")
	if len(got) != 3 {
		t.Fatalf("expected 3 csv entries (header counts as entry), got %d: %v", len(got), got)
	}
	if got[0] != "domain" {
		t.Fatalf("expected first csv field 'domain', got %s", got[0])
	}
	if got[1] != "a.com" {
		t.Fatalf("expected 'a.com', got %s", got[1])
	}
}

func TestParseBulkTextEmpty(t *testing.T) {
	got := parseBulkText("", "")
	if len(got) != 0 {
		t.Fatalf("expected 0 entries from empty text, got %d", len(got))
	}
}

func TestParseBulkTextAllComments(t *testing.T) {
	got := parseBulkText("# comment 1\n# comment 2\n! exception", "")
	if len(got) != 0 {
		t.Fatalf("expected 0 entries from all-comments text, got %d", len(got))
	}
}
