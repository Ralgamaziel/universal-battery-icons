// Package history remembers how fast each device's battery goes down while
// it is in use, to estimate how many hours of use are left.
package history

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"universal-battery-icons/internal/config"
)

const (
	keep        = 14 * 24 * time.Hour // a device not seen for this long is forgotten
	minActive   = 2 * time.Hour       // at least this much use...
	minDrop     = 2                   // ...and this many points lost before estimating
	maxEstimate = 60 * 24 * time.Hour
	// maxGap is the longest time between two readings that still counts as
	// use. Past it, the device was off or asleep, or the PC was.
	maxGap = 3 * config.PollInterval
	// maxGapDrop is the most points a gap can cost and still be counted: the
	// step that was about to happen. A bigger drop is use that was not seen.
	maxGapDrop = 2
	// rechargeJump is how much the level must rise to count as a charge we
	// did not see (receiver unplugged, app closed).
	rechargeJump = 3
)

// series is what was observed since the device was last charged.
type series struct {
	Start  time.Time     `json:"start,omitempty"` // first reading of this discharge
	From   int           `json:"from,omitempty"`  // level at that reading
	Level  int           `json:"level"`           // last reading
	Seen   time.Time     `json:"seen"`            // when it was taken
	Active time.Duration `json:"active"`          // time the device answered
	Drop   int           `json:"drop"`            // points lost over that time
}

// Store keeps one series per device ID. It is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	path string
	data map[string]series
	// curves holds the recent points of each device, see curve.go.
	curves map[string][]Sample
	// cycles holds the finished discharges of each device, see cycles.go.
	cycles map[string][]Cycle
}

// Open loads the history file (a missing or broken file gives an empty store).
func Open(path string) *Store {
	s := &Store{path: path, data: make(map[string]series)}
	s.loadCurves()
	s.loadCycles()
	if raw, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(raw, &s.data); err != nil || s.data == nil {
			log.Printf("History file is invalid or from an older version, starting over: %v", err)
			s.data = make(map[string]series)
		}
	}
	return s
}

// Record adds a fresh reading. A charge ends the current discharge period.
func (s *Store) Record(id string, level int, charging bool, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addSampleLocked(id, level, charging, now)

	cur, known := s.data[id]
	switch {
	case charging:
		if known {
			s.archiveLocked(id, cur, now)
		}
		delete(s.data, id)
	case !known || level >= cur.Level+rechargeJump:
		if known {
			s.archiveLocked(id, cur, now)
		}
		s.data[id] = series{Start: now, From: level, Level: level, Seen: now}
	default:
		gap := now.Sub(cur.Seen)
		drop := cur.Level - level
		if gap >= 0 && gap <= maxGap {
			cur.Active += gap
			cur.Drop += drop
		} else if drop <= maxGapDrop {
			cur.Drop += drop
		}
		cur.Level, cur.Seen = level, now
		s.data[id] = cur
	}

	for key, other := range s.data {
		if now.Sub(other.Seen) > keep {
			s.archiveLocked(key, other, now)
			delete(s.data, key)
		}
	}
	if known || !charging {
		s.saveLocked()
	}
}

// Estimate returns the hours of use left at the average discharge rate since
// the last charge, pooled with the latest finished discharges (see Cycles).
// ok is false while there is not enough data.
func (s *Store) Estimate(id string, level int) (left time.Duration, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, known := s.data[id]
	if !known {
		return 0, false
	}
	// The finished discharges give an estimate right after a charge, and
	// steady it later.
	active, drop := s.pooledLocked(id, cur)
	if active < minActive || drop < minDrop {
		return 0, false
	}
	perPoint := active / time.Duration(drop)
	return min(perPoint*time.Duration(level), maxEstimate), true
}

func (s *Store) saveLocked() { s.writeFile(s.path, s.data) }

// writeFile saves value as JSON, replacing the file in one step.
func (s *Store) writeFile(path string, value any) {
	if path == "" {
		return
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		log.Printf("Could not save history: %v", err)
		return
	}
	os.Rename(tmp, path)
}
