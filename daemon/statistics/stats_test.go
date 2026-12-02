package statistics

import "testing"

func TestStats(t *testing.T) {
	s := New()

	s.RecordAllowed()
	s.RecordAllowed()
	s.RecordDenied()

	if s.Total() != 3 {
		t.Fatalf("expected 3, got %d", s.Total())
	}
	if s.Allowed() != 2 {
		t.Fatalf("expected 2 allowed, got %d", s.Allowed())
	}
	if s.Denied() != 1 {
		t.Fatalf("expected 1 denied, got %d", s.Denied())
	}
}
