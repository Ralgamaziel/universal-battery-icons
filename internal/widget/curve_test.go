package widget

import (
	"testing"
	"time"

	"universal-battery-icons/internal/history"
)

func TestCurveLines(t *testing.T) {
	now := time.Date(2026, 1, 4, 12, 0, 0, 0, time.UTC)
	at := func(ago time.Duration, level int, charging bool) history.Sample {
		return history.Sample{T: now.Add(-ago).Unix(), Level: level, Charging: charging}
	}
	samples := []history.Sample{
		at(history.CurveSpan, 100, false),
		at(history.CurveSpan-10*time.Minute, 99, false),
		at(20*time.Minute, 40, false), // after a long silence
		at(10*time.Minute, 40, true),
		at(0, 0, true),
	}
	lines := curveLines(samples, now, 241, 31)
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3: %+v", len(lines), lines)
	}
	if lines[0].points[0] != (curvePoint{0, 0}) {
		t.Fatalf("oldest full point at %+v", lines[0].points[0])
	}
	if !lines[2].charging || len(lines[2].points) != 3 || lines[2].points[2] != (curvePoint{240, 30}) {
		t.Fatalf("charging line: %+v", lines[2])
	}
	if hasCurve(samples[3:], now) || !hasCurve(samples, now) {
		t.Fatal("hasCurve")
	}
}
