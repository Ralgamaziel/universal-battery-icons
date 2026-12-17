package widget

import (
	"time"

	"universal-battery-icons/internal/history"
)

// minCurve is the history needed before a curve is worth showing.
const minCurve = time.Hour

type curvePoint struct{ x, y int32 }

// curveLine is a stretch of the curve drawn in one color.
type curveLine struct {
	charging bool
	points   []curvePoint
}

func hasCurve(samples []history.Sample, now time.Time) bool {
	return len(samples) > 1 && samples[0].T <= now.Add(-minCurve).Unix()
}

// curveLines places the samples in a width x height box whose right edge is
// now and left edge history.CurveSpan earlier. The line breaks where nothing
// was read for a while, and where charging starts or stops.
func curveLines(samples []history.Sample, now time.Time, width, height int32) []curveLine {
	var lines []curveLine
	from := now.Add(-history.CurveSpan).Unix()
	var previous history.Sample
	started := false
	for _, s := range samples {
		if s.T < from || s.T > now.Unix() {
			continue
		}
		p := curvePoint{
			x: int32((s.T - from) * int64(width-1) / int64(history.CurveSpan/time.Second)),
			y: (height - 1) - int32(s.Level)*(height-1)/100,
		}
		switch joined := started && s.T-previous.T <= int64(history.CurveGap/time.Second); {
		case !joined:
			lines = append(lines, curveLine{charging: s.Charging, points: []curvePoint{p}})
		case s.Charging != previous.Charging:
			// Start from the last point so the curve stays continuous.
			last := lines[len(lines)-1].points
			lines = append(lines, curveLine{charging: s.Charging, points: []curvePoint{last[len(last)-1], p}})
		default:
			lines[len(lines)-1].points = append(lines[len(lines)-1].points, p)
		}
		previous, started = s, true
	}
	return lines
}
