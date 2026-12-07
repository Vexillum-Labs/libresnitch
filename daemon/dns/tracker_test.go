package dns

import (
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
