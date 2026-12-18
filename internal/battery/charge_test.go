package battery

import (
	"testing"
	"time"
)

func TestGuessCharging(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	step := func(id string, level int, after time.Duration) bool {
		now = now.Add(after)
		return guessCharging(id, level, now)
	}
	const min = time.Minute

	// On battery, with a reading that wobbles by one point.
	for i, level := range []int{50, 49, 50, 49, 49} {
		if step("a", level, min) {
			t.Fatalf("reading %d: charging guessed on battery", i)
		}
	}
	// Plugged in: the level climbs.
	if step("a", 50, 3*min) {
		t.Fatal("one rise is not enough")
	}
	if !step("a", 51, 3*min) {
		t.Fatal("two points up should be a charge")
	}
	for _, level := range []int{52, 53} {
		if !step("a", level, 3*min) {
			t.Fatal("charge lost while climbing")
		}
	}
	// Flat for a long time before the top: unplugged.
	step("a", 53, 10*min)
	if step("a", 53, 10*min) {
		t.Fatal("still charging after the level stayed flat")
	}
	// Unplugged and used: no charge.
	if step("a", 52, min) {
		t.Fatal("charging while the level drops")
	}

	// A charge that reaches 100 % holds until the level drops.
	step("b", 98, 0)
	step("b", 99, 3*min)
	step("b", 100, 3*min)
	if !step("b", 100, 20*min) {
		t.Fatal("full charge forgotten")
	}
	if step("b", 99, min) {
		t.Fatal("still charging after the level dropped")
	}

	// Seen again after a long absence: start over.
	step("c", 40, 0)
	step("c", 43, 3*min)
	if step("c", 45, time.Hour) {
		t.Fatal("old readings were kept after a long gap")
	}
}
