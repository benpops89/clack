package engine

// BaseFreq holds approximate English letter frequencies in percent.
var BaseFreq = map[byte]float64{
	'e': 12.7, 't': 9.1, 'a': 8.2, 'o': 7.5, 'i': 7.0, 'n': 6.7, 's': 6.3,
	'h': 6.1, 'r': 6.0, 'd': 4.3, 'l': 4.0, 'c': 2.8, 'u': 2.8, 'm': 2.4,
	'w': 2.4, 'f': 2.2, 'g': 2.0, 'y': 2.0, 'p': 1.9, 'b': 1.5, 'v': 1.0,
	'k': 0.8, 'j': 0.15, 'x': 0.15, 'q': 0.10, 'z': 0.07,
}

// ComputeWeights returns per-letter weights for lesson generation. In exercise
// mode, weak keys get a boost proportional to their lack of confidence, and the
// weakest key gets an extra current-key boost. Any other mode returns base
// frequencies unchanged.
func ComputeWeights(unlocked []byte, stats KeyMap, mode string) map[byte]float64 {
	weights := make(map[byte]float64, len(unlocked))
	var weakest byte
	weakestConf := 2.0
	for _, b := range unlocked {
		w := BaseFreq[b]
		if mode == "exercise" {
			conf := Confidence(stats[string(b)], TargetWPM)
			w *= 1 + (1-conf)*3
			if conf < weakestConf {
				weakestConf = conf
				weakest = b
			}
		}
		weights[b] = w
	}
	if mode == "exercise" && weakestConf < 1 {
		weights[weakest] *= 2
	}
	return weights
}
