package battery

import "time"

// retryDelays are the waits before the extra scans that follow a wake-up or a
// plug/unplug: USB receivers and mice often need several seconds more than
// Windows needs to announce them.
var retryDelays = []time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}

// RetryDelay says whether another scan should follow soon after a scan that
// was triggered by a wake-up or a device change, and after how long. attempt
// is the number of extra scans already made. It asks for one while the scan
// failed, found nothing, or found a device that did not answer.
func RetryDelay(attempt int, devices []Device, err error) (time.Duration, bool) {
	if attempt < 0 || attempt >= len(retryDelays) {
		return 0, false
	}
	if err == nil && len(devices) > 0 {
		allAnswer := true
		for _, d := range devices {
			// A device that is only remembered (receiver unplugged) or
			// that did not answer still needs another look.
			if !d.Connected {
				allAnswer = false
				break
			}
		}
		if allAnswer {
			return 0, false
		}
	}
	return retryDelays[attempt], true
}
