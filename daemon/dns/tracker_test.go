package dns

import "testing"

func TestTrackAndResolve(t *testing.T) {
	tr := NewTracker()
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
	if got := tr.Resolve("1.2.3.4"); got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}

func TestOverwrite(t *testing.T) {
	tr := NewTracker()
	tr.Track("old.com", []string{"1.2.3.4"}, 60)
	tr.Track("new.com", []string{"1.2.3.4"}, 60)

	if got := tr.Resolve("1.2.3.4"); got != "new.com" {
		t.Fatalf("expected new.com, got %q", got)
	}
}
