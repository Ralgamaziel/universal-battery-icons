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
	// maxCycles is how many finished discharge cycles are kept per device.
	maxCycles = 30
	// useCycles is how many of the latest ones refine the estimate.
	useCycles = 5
	// keepCycles is how long a finished cycle is kept.
	keepCycles = 365 * 24 * time.Hour
)

// Cycle is one finished discharge: from the last charge (or the first
// reading) until the next charge.
type Cycle struct {
	Start  int64         `json:"start"`  // Unix seconds, first reading
	End    int64         `json:"end"`    // Unix seconds, last reading
	From   int           `json:"from"`   // level at the start
	To     int           `json:"to"`     // level at the end
	Active time.Duration `json:"active"` // time the device answered
	Drop   int           `json:"drop"`   // points lost over that time
}

// PerPoint is the average time of use per percent lost in this cycle.
func (c Cycle) PerPoint() time.Duration {
	if c.Drop <= 0 {
		return 0
	}
	return c.Active / time.Duration(c.Drop)
}

// Cycles returns the finished discharge cycles of a device, oldest first.
// They are kept in a file next to the history, for a year.
func (s *Store) Cycles(id string) []Cycle {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.cycles[id])
}

func cyclesPath(path string) string {
	if path == "" {
		return ""
	}
	return strings.TrimSuffix(path, ".json") + "-cycles.json"
}

func (s *Store) loadCycles() {
	s.cycles = make(map[string][]Cycle)
	raw, err := os.ReadFile(cyclesPath(s.path))
	if err != nil {
		return
	}
	if err := json.Unmarshal(raw, &s.cycles); err != nil || s.cycles == nil {
		log.Printf("Cycle file is invalid, starting over: %v", err)
		s.cycles = make(map[string][]Cycle)
	}
}

// archiveLocked files a discharge that is over, if it taught something.
func (s *Store) archiveLocked(id string, cur series, now time.Time) {
	if cur.Active < minActive || cur.Drop < minDrop {
		return
	}
	start := cur.Start
	if start.IsZero() { // file from before cycles were kept
		start = cur.Seen.Add(-cur.Active)
	}
	list := append(s.cycles[id], Cycle{
		Start:  start.Unix(),
		End:    cur.Seen.Unix(),
		From:   cur.From,
		To:     cur.Level,
		Active: cur.Active,
		Drop:   cur.Drop,
	})
	oldest := now.Add(-keepCycles).Unix()
	list = slices.DeleteFunc(list, func(c Cycle) bool { return c.End < oldest })
	if len(list) > maxCycles {
		list = list[len(list)-maxCycles:]
	}
	s.cycles[id] = list
	s.writeFile(cyclesPath(s.path), s.cycles)
}

// pooledLocked adds the latest finished cycles to the current discharge.
func (s *Store) pooledLocked(id string, cur series) (active time.Duration, drop int) {
	active, drop = cur.Active, cur.Drop
	list := s.cycles[id]
	if len(list) > useCycles {
		list = list[len(list)-useCycles:]
	}
	for _, c := range list {
		active += c.Active
		drop += c.Drop
	}
	return active, drop
}
