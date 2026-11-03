package ui

import (
	"math"
	"strings"

	"clack/internal/engine"
)

// sparkBlocks are the eight vertical block glyphs used for sparklines.
var sparkBlocks = []rune("▁▂▃▄▅▆▇█")

// sparkline renders values as block glyphs, oldest to newest. When len(values)
// exceeds width only the newest values are drawn. Empty input or non-positive
// width renders nothing. Identical values render at mid height.
func sparkline(values []float64, width int) string {
	if len(values) == 0 || width <= 0 {
		return ""
	}
	if len(values) > width {
		values = values[len(values)-width:]
	}
	min, max := values[0], values[0]
	for _, v := range values {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	span := max - min
	var b strings.Builder
	for _, v := range values {
		idx := len(sparkBlocks) / 2
		if span > 0 {
			idx = int(math.Round((v - min) / span * float64(len(sparkBlocks)-1)))
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

// headline summarises session history for the landing screen.
type headline struct {
	BestWPM  float64
	AvgWPM   float64
	BestAcc  float64
	AvgAcc   float64
	Sessions int
}

// summarize computes best and average values over the stored history.
func summarize(history []engine.SessionStats) headline {
	h := headline{Sessions: len(history)}
	if len(history) == 0 {
		return h
	}
	var wpmSum, accSum float64
	for _, s := range history {
		if s.WPM > h.BestWPM {
			h.BestWPM = s.WPM
		}
		if s.Accuracy > h.BestAcc {
			h.BestAcc = s.Accuracy
		}
		wpmSum += s.WPM
		accSum += s.Accuracy
	}
	h.AvgWPM = wpmSum / float64(len(history))
	h.AvgAcc = accSum / float64(len(history))
	return h
}
