package engine

import "time"

// Tunable thresholds and defaults.
const (
	MinSamples       = 50
	MaxErrorRate     = 0.04
	TargetWPM        = 35.0
	DefaultLessonLen = 200

	// Loose floor: a key is at least functional (not broken) at these levels.
	LooseMinWPM       = 20.0
	LooseMaxErrorRate = 0.10

	// BackstopLessons unlocks the next group after this many lessons, provided
	// the newest group meets the loose floor, so progression never stalls.
	BackstopLessons = 10
)

// MaxKeyElapsed caps how much time a single keystroke can add to a key's
// elapsed time, so pauses and idle time do not poison per-key speed.
const MaxKeyElapsed = 5 * time.Second

// KeyStats tracks per-key typing performance across all sessions.
type KeyStats struct {
	Key     string
	Samples int // successful presses with this key as target
	Errors  int // wrong presses made while this key was the target
	Elapsed time.Duration
	Speed   float64
}

// KeyMap maps a key string ("a"-"z", " ") to its stats.
type KeyMap map[string]*KeyStats

// Get returns the stats for key, creating the entry if missing.
func (km KeyMap) Get(key string) *KeyStats {
	if km[key] == nil {
		km[key] = &KeyStats{Key: key}
	}
	return km[key]
}

// CloneKeys deep-copies a KeyMap.
func CloneKeys(km KeyMap) KeyMap {
	out := make(KeyMap, len(km))
	for k, v := range km {
		c := *v
		out[k] = &c
	}
	return out
}

// ComputeWPM returns gross WPM: 5 characters count as one word.
func ComputeWPM(correct int, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(correct) / 5.0 / d.Minutes()
}

// ComputeAccuracy returns the fraction of correct presses.
func ComputeAccuracy(correct, total int) float64 {
	if total == 0 {
		return 1
	}
	return float64(correct) / float64(total)
}

// Confidence scores a key 0..1. Under-sampled keys score low; otherwise it
// blends speed (relative to target) and accuracy. Nil stats score 0.
func Confidence(ks *KeyStats, targetWPM float64) float64 {
	if ks == nil {
		return 0
	}
	if ks.Samples < MinSamples {
		return float64(ks.Samples) / float64(MinSamples) * 0.5
	}
	speedRatio := ks.Speed / targetWPM
	if speedRatio > 1 {
		speedRatio = 1
	}
	acc := 1 - float64(ks.Errors)/float64(ks.Samples)
	return 0.5*speedRatio + 0.5*acc
}

// IsConfident reports whether a key meets the unlock bar: enough samples, low
// error rate, and speed at or above the target.
func IsConfident(ks *KeyStats, targetWPM float64) bool {
	if ks == nil {
		return false
	}
	return ks.Samples >= MinSamples &&
		float64(ks.Errors)/float64(ks.Samples) <= MaxErrorRate &&
		ks.Speed >= targetWPM
}

// MeetsLooseFloor reports whether a key is functional: enough samples, no
// catastrophic error rate, and a minimum speed. Used by the unlock backstop so
// a genuinely broken key still holds progression while a merely slow one does
// not.
func MeetsLooseFloor(ks *KeyStats) bool {
	if ks == nil {
		return false
	}
	return ks.Samples >= MinSamples &&
		float64(ks.Errors)/float64(ks.Samples) <= LooseMaxErrorRate &&
		ks.Speed >= LooseMinWPM
}

// WeakestKey returns the unlocked key with the lowest confidence, which is the
// key the exercise weighting already boosts most.
func WeakestKey(unlocked []byte, stats KeyMap, targetWPM float64) (byte, bool) {
	var weakest byte
	lowest := 0.0
	found := false
	for _, key := range unlocked {
		conf := Confidence(stats[string(key)], targetWPM)
		if !found || conf < lowest {
			lowest = conf
			weakest = key
			found = true
		}
	}
	return weakest, found
}
