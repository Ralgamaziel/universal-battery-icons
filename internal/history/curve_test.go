package history

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCurve(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	s := Open(path)
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

	s.Record("m", 80, false, start)
	s.Record("m", 80, false, start.Add(time.Minute))   // nothing new
	s.Record("m", 79, false, start.Add(2*time.Minute)) // level changed
	s.Record("m", 79, true, start.Add(3*time.Minute))  // plugged in
	s.Record("m", 79, true, start.Add(14*time.Minute)) // steady for a while
	if got := len(s.Curve("m")); got != 4 {
		t.Fatalf("got %d points, want 4", got)
	}

	// Saved, and old points are dropped.
	s = Open(path)
	if got := len(s.Curve("m")); got != 4 {
		t.Fatalf("got %d points after reopening, want 4", got)
	}
	s.Record("m", 90, false, start.Add(CurveSpan+time.Hour))
	if got := s.Curve("m"); len(got) != 1 || got[0].Level != 90 {
		t.Fatalf("old points kept: %v", got)
	}
}
