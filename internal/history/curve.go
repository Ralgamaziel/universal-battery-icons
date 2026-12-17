package history

import (
	"encoding/json"
	"log"
	"os"
	"slices"
	"strings"
	"time"
)

const (
	// CurveSpan is how far back the level curve goes.
	CurveSpan = 3 * 24 * time.Hour
	// sampleEvery is the longest a steady level goes without a new point.
	sampleEvery = 10 * time.Minute
	// CurveGap is the silence after which two points are not joined: the
	// device was off or asleep, or the PC was.
	CurveGap = 25 * time.Minute
)

// Sample is one point of a device's level curve.
type Sample struct {
	T        int64 `json:"t"` // Unix seconds
	Level    int   `json:"l"`
	Charging bool  `json:"c,omitempty"`
}

// Curve returns a device's points over the last CurveSpan, oldest first.
func (s *Store) Curve(id string) []Sample {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.curves[id])
}

func curvePath(path string) string {
	if path == "" {
		return ""
	}
	return strings.TrimSuffix(path, ".json") + "-curve.json"
}

func (s *Store) loadCurves() {
	s.curves = make(map[string][]Sample)
	raw, err := os.ReadFile(curvePath(s.path))
	if err != nil {
		return
	}
	if err := json.Unmarshal(raw, &s.curves); err != nil || s.curves == nil {
		log.Printf("Curve file is invalid, starting over: %v", err)
		s.curves = make(map[string][]Sample)
	}
}

// addSampleLocked stores a reading if it adds something to the curve.
func (s *Store) addSampleLocked(id string, level int, charging bool, now time.Time) {
	points := s.curves[id]
	if n := len(points); n > 0 {
		last := points[n-1]
		age := now.Unix() - last.T
		if last.Level == level && last.Charging == charging && age >= 0 && age < int64(sampleEvery/time.Second) {
			return
		}
	}
	s.curves[id] = append(points, Sample{T: now.Unix(), Level: level, Charging: charging})

	oldest := now.Add(-CurveSpan).Unix()
	for key, list := range s.curves {
		// Also drops points from the future, left by a clock change.
		list = slices.DeleteFunc(list, func(p Sample) bool { return p.T < oldest || p.T > now.Unix() })
		if len(list) == 0 {
			delete(s.curves, key)
		} else {
			s.curves[key] = list
		}
	}
	s.writeFile(curvePath(s.path), s.curves)
}
