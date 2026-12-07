package ebpf

import (
	"testing"

	"github.com/Vexillum-Labs/libresnitch/internal/logger"
)

func TestLookupByConn(t *testing.T) {
	tr := NewTracker(logger.New("error"))

	tr.mu.Lock()
	key := connKey{SrcIP: 0x0100007F, SrcPort: 12345, DstIP: 0x0200007F, DstPort: 443}
	tr.connCache[key] = 42
	tr.mu.Unlock()

	pid, ok := tr.LookupByConn(0x0100007F, 0x0200007F, 12345, 443)
	if !ok {
		t.Fatal("expected lookup to succeed")
	}
	if pid != 42 {
		t.Fatalf("expected PID 42, got %d", pid)
	}

	_, ok = tr.LookupByConn(0x0100007F, 0x0200007F, 12345, 80)
	if ok {
		t.Fatal("expected lookup to fail for different port")
	}
}

func TestLookupPID(t *testing.T) {
	tr := NewTracker(logger.New("error"))

	tr.mu.Lock()
	tr.pidCache[999] = 100
	tr.mu.Unlock()

	pid, ok := tr.LookupPID(999)
	if !ok || pid != 100 {
		t.Fatalf("expected PID 100, got %d (ok=%v)", pid, ok)
	}

	_, ok = tr.LookupPID(888)
	if ok {
		t.Fatal("expected miss for unknown cookie")
	}
}
