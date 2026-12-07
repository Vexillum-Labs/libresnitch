package dns

import (
	"fmt"
	"testing"
	"time"
)

func TestTrackAndResolve(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()
	tr.Track("example.com", []string{"93.184.216.34", "93.184.216.35"}, 300)

	if got := tr.Resolve("93.184.216.34"); got != "example.com" {
		t.Fatalf("expected example.com, got %q", got)
	}
	if got := tr.Resolve("93.184.216.35"); got != "example.com" {
		t.Fatalf("expected example.com, got %q", got)
	}
}

func TestResolveUnknown(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()
	if got := tr.Resolve("1.2.3.4"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestOverwrite(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()
	tr.Track("old.com", []string{"1.2.3.4"}, 60)
	tr.Track("new.com", []string{"1.2.3.4"}, 60)

	if got := tr.Resolve("1.2.3.4"); got != "new.com" {
		t.Fatalf("expected new.com, got %q", got)
	}
}

func TestExpiry(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()

	tr.mu.Lock()
	tr.domains["10.0.0.1"] = &Record{
		Domain:    "expired.com",
		IPs:       []string{"10.0.0.1"},
		ExpiresAt: time.Now().Add(-1 * time.Second),
	}
	tr.mu.Unlock()

	if got := tr.Resolve("10.0.0.1"); got != "" {
		t.Fatalf("expected empty for expired entry, got %q", got)
	}

	tr.evictExpired()
	if tr.Len() != 0 {
		t.Fatalf("expected 0 entries after eviction, got %d", tr.Len())
	}
}

func TestMinTTL(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()

	tr.Track("short.com", []string{"10.0.0.2"}, 1)

	if got := tr.Resolve("10.0.0.2"); got != "short.com" {
		t.Fatalf("expected short.com (minTTL should keep it alive), got %q", got)
	}
}

func TestExpiryLifecycle(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()

	tr.Track("live.example.com", []string{"10.1.1.1", "10.1.1.2"}, 300)
	tr.Track("shortlived.example.com", []string{"10.2.2.1"}, 120)

	if tr.Len() != 3 {
		t.Fatalf("expected 3 entries, got %d", tr.Len())
	}

	if got := tr.Resolve("10.1.1.1"); got != "live.example.com" {
		t.Fatalf("expected live.example.com, got %q", got)
	}
	if got := tr.Resolve("10.2.2.1"); got != "shortlived.example.com" {
		t.Fatalf("expected shortlived.example.com, got %q", got)
	}

	// Manually expire one entry
	tr.mu.Lock()
	if rec, ok := tr.domains["10.2.2.1"]; ok {
		rec.ExpiresAt = time.Now().Add(-1 * time.Second)
	}
	tr.mu.Unlock()

	// Resolve should return empty for expired
	if got := tr.Resolve("10.2.2.1"); got != "" {
		t.Fatalf("expected empty for expired entry, got %q", got)
	}

	// But live entry should still work
	if got := tr.Resolve("10.1.1.1"); got != "live.example.com" {
		t.Fatalf("expected live.example.com after partial expiry, got %q", got)
	}

	// Eviction should remove only expired
	tr.evictExpired()
	if tr.Len() != 2 {
		t.Fatalf("expected 2 entries after eviction, got %d", tr.Len())
	}

	// Expire everything
	tr.mu.Lock()
	for _, rec := range tr.domains {
		rec.ExpiresAt = time.Now().Add(-1 * time.Second)
	}
	tr.mu.Unlock()

	tr.evictExpired()
	if tr.Len() != 0 {
		t.Fatalf("expected 0 entries after full eviction, got %d", tr.Len())
	}
}

func TestConcurrentAccess(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()

	done := make(chan struct{})
	go func() {
		for i := 0; i < 1000; i++ {
			tr.Track("concurrent.com", []string{fmt.Sprintf("10.0.%d.%d", i/256, i%256)}, 300)
		}
		close(done)
	}()

	for i := 0; i < 1000; i++ {
		tr.Resolve(fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}
	<-done

	tr.evictExpired()
}

func TestMultipleIPsSameRecord(t *testing.T) {
	tr := NewTracker()
	defer tr.Stop()

	tr.Track("cdn.example.com", []string{"10.3.1.1", "10.3.1.2", "10.3.1.3", "10.3.1.4"}, 60)

	for _, ip := range []string{"10.3.1.1", "10.3.1.2", "10.3.1.3", "10.3.1.4"} {
		if got := tr.Resolve(ip); got != "cdn.example.com" {
			t.Fatalf("expected cdn.example.com for %s, got %q", ip, got)
		}
	}

	if tr.Len() != 4 {
		t.Fatalf("expected 4 entries (one per IP), got %d", tr.Len())
	}
}
