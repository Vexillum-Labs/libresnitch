package db

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func setupTestDB(t testing.TB) (*DB, func()) {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	d, err := Open(dbPath, 256)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	return d, func() { d.Close() }
}

func makeTestRow(i int) *ConnectionRow {
	return &ConnectionRow{
		Protocol:    "TCP",
		SrcIP:       "192.168.1.10",
		SrcPort:     uint16(40000 + i%20000),
		DstIP:       fmt.Sprintf("93.184.%d.%d", (i/256)%256, i%256),
		DstPort:     443,
		DstHost:     fmt.Sprintf("host-%d.example.com", i%100),
		ProcessName: fmt.Sprintf("process-%d", i%10),
		ProcessPath: fmt.Sprintf("/usr/bin/process-%d", i%10),
		ProcessPID:  int32(1000 + i%500),
		Cmdline:     fmt.Sprintf("process-%d --flag", i%10),
		Verdict:     "allow",
		RuleName:    "test-rule",
		TimestampMS: time.Now().UnixMilli() - int64(i*1000),
	}
}

func BenchmarkInsertConnection(b *testing.B) {
	d, cleanup := setupTestDB(b)
	defer cleanup()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := d.InsertConnection(makeTestRow(i)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryConnections100(b *testing.B) {
	d, cleanup := setupTestDB(b)
	defer cleanup()
	for i := 0; i < 10000; i++ {
		d.InsertConnection(makeTestRow(i))
	}
	f := &ConnectionFilter{Limit: 100}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := d.QueryConnections(f)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryConnections50000(b *testing.B) {
	d, cleanup := setupTestDB(b)
	defer cleanup()
	for i := 0; i < 50000; i++ {
		d.InsertConnection(makeTestRow(i))
	}
	f := &ConnectionFilter{Limit: 50000}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := d.QueryConnections(f)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkQueryWithSearch(b *testing.B) {
	d, cleanup := setupTestDB(b)
	defer cleanup()
	for i := 0; i < 10000; i++ {
		d.InsertConnection(makeTestRow(i))
	}
	f := &ConnectionFilter{Limit: 100, Search: "process-5"}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := d.QueryConnections(f)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestInsertAndQuery(t *testing.T) {
	d, cleanup := setupTestDB(t)
	defer cleanup()

	for i := 0; i < 100; i++ {
		row := makeTestRow(i)
		if i%3 == 0 {
			row.Verdict = "deny"
		}
		if err := d.InsertConnection(row); err != nil {
			t.Fatalf("insert %d: %v", i, err)
		}
	}

	// Query all
	rows, total, err := d.QueryConnections(&ConnectionFilter{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 100 {
		t.Fatalf("expected 100 rows, got %d", len(rows))
	}
	if total != 100 {
		t.Fatalf("expected total 100, got %d", total)
	}

	// Query with limit
	rows, _, err = d.QueryConnections(&ConnectionFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 10 {
		t.Fatalf("expected 10, got %d", len(rows))
	}

	// Most recent first
	if rows[0].TimestampMS < rows[9].TimestampMS {
		t.Fatal("expected most recent first")
	}

	// Filter by verdict
	rows, _, err = d.QueryConnections(&ConnectionFilter{Limit: 1000, Verdict: "deny"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Verdict != "deny" {
			t.Fatalf("expected deny, got %s", r.Verdict)
		}
	}

	// Filter by process
	rows, _, err = d.QueryConnections(&ConnectionFilter{Limit: 1000, Process: "process-5"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ProcessName != "process-5" {
			t.Fatalf("expected process-5, got %s", r.ProcessName)
		}
	}

	// Search
	rows, _, err = d.QueryConnections(&ConnectionFilter{Limit: 1000, Search: "host-50"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("expected some results for search 'host-50'")
	}
}

func TestDBSizeEnforcement(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "test.db")
	d, err := Open(dbPath, 1) // 1MB limit
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()

	// Insert enough to trigger pruning
	for i := 0; i < 5000; i++ {
		d.InsertConnection(makeTestRow(i))
	}

	fi, err := os.Stat(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	sizeMB := float64(fi.Size()) / (1024 * 1024)
	t.Logf("DB size after 5000 inserts with 1MB limit: %.2f MB", sizeMB)
}

func TestDNSInsertAndQuery(t *testing.T) {
	d, cleanup := setupTestDB(t)
	defer cleanup()

	for i := 0; i < 50; i++ {
		d.InsertDNS(&DNSRow{
			Domain:      fmt.Sprintf("domain-%d.example.com", i%10),
			IPs:         fmt.Sprintf("1.2.3.%d", i%256),
			QueryType:   "A",
			Process:     fmt.Sprintf("process-%d", i%5),
			ProcessPath: fmt.Sprintf("/usr/bin/process-%d", i%5),
			TTL:         300,
			TimestampMS: time.Now().UnixMilli() - int64(i*1000),
		})
	}

	rows, total, err := d.QueryDNS(&DNSFilter{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 50 {
		t.Fatalf("expected 50 DNS rows, got %d", len(rows))
	}
	if total < 50 {
		t.Fatalf("expected total >= 50, got %d", total)
	}

	// Search by domain
	rows, _, err = d.QueryDNS(&DNSFilter{Limit: 100, Domain: "domain-5.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Domain != "domain-5.example.com" {
			t.Fatalf("expected domain-5, got %s", r.Domain)
		}
	}
}

func TestPaginationConsistency(t *testing.T) {
	d, cleanup := setupTestDB(t)
	defer cleanup()

	for i := 0; i < 50; i++ {
		d.InsertConnection(makeTestRow(i))
	}

	// Get all as reference
	allRows, _, _ := d.QueryConnections(&ConnectionFilter{Limit: 1000})

	// Get in pages of 10
	var paged []ConnectionRow
	for page := 0; page < 5; page++ {
		rows, _, err := d.QueryConnections(&ConnectionFilter{Limit: 10, Offset: page * 10})
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 10 {
			t.Fatalf("page %d: expected 10, got %d", page, len(rows))
		}
		paged = append(paged, rows...)
	}

	if len(paged) != len(allRows) {
		t.Fatalf("paged (%d) != all (%d)", len(paged), len(allRows))
	}

	for i := range paged {
		if paged[i].ID != allRows[i].ID {
			t.Fatalf("row %d: paged ID %d != all ID %d", i, paged[i].ID, allRows[i].ID)
		}
	}
}
