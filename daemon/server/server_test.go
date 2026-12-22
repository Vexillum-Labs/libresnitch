package server

import (
	"context"
	"net"
	"testing"

	"github.com/Vexillum-Labs/libresnitch/daemon/core"
	"github.com/Vexillum-Labs/libresnitch/daemon/dns"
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
