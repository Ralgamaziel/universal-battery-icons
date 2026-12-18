package battery

import (
	"sync"
	"time"
)

// Some headsets (the Arctis 7) do not tell whether they charge. Charging is
// then deduced from the level: it climbs while the headset is plugged in.
const (
	// chargeRise is how far above its lowest recent point the level must
	// climb before charging is assumed, so that a jittery reading is not
	// taken for a charge.
	chargeRise = 2
	// chargeIdle is how long a level may stay flat before a charge that has
	// not reached 100 % is considered over (cable unplugged).
	chargeIdle = 15 * time.Minute
	// chargeGap is the silence after which what was seen is forgotten.
	chargeGap = 30 * time.Minute
)

type chargeGuess struct {
	last, low int
	seen      time.Time
	lastRise  time.Time
	charging  bool
}

var (
	guessMu sync.Mutex
	guesses = make(map[string]*chargeGuess)
)

// guessCharging records a reading of a device that does not report charging
// and says whether it looks like it is charging.
func guessCharging(id string, level int, now time.Time) bool {
	guessMu.Lock()
	defer guessMu.Unlock()

	g, ok := guesses[id]
	if !ok || now.Sub(g.seen) > chargeGap {
		g = &chargeGuess{last: level, low: level}
		guesses[id] = g
	}
	switch {
	case level < g.last:
		g.charging = false
		g.low = level
	case level > g.last:
		g.lastRise = now
		if level-g.low >= chargeRise {
			g.charging = true
		}
	}
	// A charge that reached 100 % stays until the level drops again.
	if g.charging && level < 100 && now.Sub(g.lastRise) > chargeIdle {
		g.charging, g.low = false, level
	}
	g.last, g.seen = level, now
	return g.charging
}
