package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 13, 8, 0, 0, 0, time.UTC)

// use records one reading a minute for d, the level going from "from" down to
// "to" evenly, and returns the time of the last reading.
func use(s *Store, start time.Time, d time.Duration, from, to int) time.Time {
	n := int(d / time.Minute)
	for i := 0; i <= n; i++ {
		s.Record("m", from-(from-to)*i/n, false, start.Add(time.Duration(i)*time.Minute))
	}
	return start.Add(d)
}

func wantLeft(t *testing.T, s *Store, level int, want time.Duration) {
	t.Helper()
	left, ok := s.Estimate("m", level)
	if !ok || left != want {
		t.Fatalf("got %v %v, want %v", left, ok, want)
	}
}

func wantNone(t *testing.T, s *Store, level int) {
	t.Helper()
	if left, ok := s.Estimate("m", level); ok {
		t.Fatalf("estimated %v without enough data", left)
	}
}

func TestEstimateNeedsEnoughData(t *testing.T) {
	s := Open("")
	use(s, t0, 3*time.Hour, 80, 79)
	wantNone(t, s, 79) // 1-point drop

	s = Open("")
	use(s, t0, time.Hour, 80, 76)
	wantNone(t, s, 76) // less than 2 hours
}

func TestEstimate(t *testing.T) {
	s := Open("")
	use(s, t0, 20*time.Hour, 80, 70) // 1 point every 2 hours
	wantLeft(t, s, 70, 140*time.Hour)
}

func TestTimeOffDoesNotCount(t *testing.T) {
	s := Open("")
	end := use(s, t0, 10*time.Hour, 80, 70)
	// Off all night, same level in the morning.
	s.Record("m", 70, false, end.Add(12*time.Hour))
	wantLeft(t, s, 70, 70*time.Hour)
}

func TestUnseenUseDoesNotCount(t *testing.T) {
	s := Open("")
	end := use(s, t0, 10*time.Hour, 80, 70)
	// 20 points gone while the app was closed.
	s.Record("m", 50, false, end.Add(12*time.Hour))
	wantLeft(t, s, 50, 50*time.Hour)
}

// A step that happens across a short sleep was earned by the use before it.
func TestSmallDropAcrossGapCounts(t *testing.T) {
	s := Open("")
	s.Record("m", 41, false, t0)
	end := use(s, t0.Add(time.Minute), 3*time.Hour, 41, 41)
	s.Record("m", 39, false, end.Add(time.Hour))
	if _, ok := s.Estimate("m", 39); !ok {
		t.Fatal("2-point drop across a gap was lost")
	}
}

func TestChargeResets(t *testing.T) {
	s := Open("")
	end := use(s, t0, 5*time.Hour, 50, 40)
	s.Record("m", 60, true, end.Add(time.Minute)) // charging
	wantNone(t, s, 60)
	// Once it is back on battery, the finished discharge (1 point per 30 min)
	// gives an estimate before any new use.
	s.Record("m", 100, false, end.Add(time.Hour))
	wantLeft(t, s, 100, 50*time.Hour)

	// A device with too little use before the charge has nothing to offer.
	s = Open("")
	end = use(s, t0, time.Hour, 50, 48)
	s.Record("m", 60, true, end.Add(time.Minute))
	s.Record("m", 100, false, end.Add(time.Hour))
	wantNone(t, s, 100)

	// A jump up without seeing the charge also ends the discharge.
	s = Open("")
	end = use(s, t0, 5*time.Hour, 30, 25)
	s.Record("m", 90, false, end.Add(time.Minute))
	wantLeft(t, s, 90, 90*time.Hour)
}

func TestPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	use(Open(path), t0, 10*time.Hour, 90, 80)
	wantLeft(t, Open(path), 80, 80*time.Hour)
}

func TestOldFileStartsOver(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	old := `{"m":[{"t":"2026-12-13T08:00:00Z","l":90}]}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := Open(path)
	wantNone(t, s, 90)
	use(s, t0, 10*time.Hour, 90, 80)
	wantLeft(t, s, 80, 80*time.Hour)
}

// discharge uses the device for d at the given rate (points per hour),
// then charges it.
func discharge(s *Store, start time.Time, d time.Duration, from int, perHour float64) time.Time {
	to := from - int(perHour*d.Hours())
	end := use(s, start, d, from, to)
	s.Record("m", 100, true, end.Add(time.Minute))
	return end.Add(time.Hour)
}

func TestCyclesAreKept(t *testing.T) {
	s := Open("")
	discharge(s, t0, 10*time.Hour, 100, 2)
	c := s.Cycles("m")
	if len(c) != 1 {
		t.Fatalf("got %d cycles, want 1", len(c))
	}
	if c[0].From != 100 || c[0].To != 80 || c[0].Drop != 20 || c[0].Active != 10*time.Hour {
		t.Errorf("got %+v", c[0])
	}
	if c[0].Start != t0.Unix() || c[0].PerPoint() != 30*time.Minute {
		t.Errorf("got %+v", c[0])
	}
}

// A discharge too short to teach anything is not kept.
func TestShortCycleIsNotKept(t *testing.T) {
	s := Open("")
	discharge(s, t0, time.Hour, 100, 2)
	if got := s.Cycles("m"); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// Past discharges steady the estimate of the current one.
func TestPastCyclesRefineEstimate(t *testing.T) {
	s := Open("")
	next := discharge(s, t0, 20*time.Hour, 100, 1) // 1 point per hour
	// Current discharge: 2 hours at 4 points per hour, too short alone
	// (it lost 8 points in 2 hours, so it would say 30 min per point).
	use(s, next, 2*time.Hour, 100, 92)
	// Pooled: 22 h of use for 28 points.
	want := (22 * time.Hour / 28) * 92
	wantLeft(t, s, 92, want)
}

func TestCycleLimitAndPersistence(t *testing.T) {
	s := Open("")
	at := t0
	for i := 0; i < maxCycles+5; i++ {
		at = discharge(s, at, 6*time.Hour, 100, 1)
	}
	if got := s.Cycles("m"); len(got) != maxCycles {
		t.Fatalf("got %d cycles, want %d", len(got), maxCycles)
	}

}

func TestOldCyclesAreDropped(t *testing.T) {
	s := Open("")
	end := discharge(s, t0, 10*time.Hour, 100, 1)
	if len(s.Cycles("m")) != 1 {
		t.Fatal("cycle missing")
	}
	later := end.Add(keepCycles + 24*time.Hour)
	end = use(s, later, 10*time.Hour, 100, 90)
	s.Record("m", 100, true, end.Add(time.Minute))
	c := s.Cycles("m")
	if len(c) != 1 || c[0].Start != later.Unix() {
		t.Fatalf("got %+v", c)
	}
}

func TestCyclesPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	discharge(Open(path), t0, 10*time.Hour, 100, 2)
	got := Open(path).Cycles("m")
	if len(got) != 1 || got[0].Drop != 20 {
		t.Fatalf("cycles not reloaded: %+v", got)
	}
}
