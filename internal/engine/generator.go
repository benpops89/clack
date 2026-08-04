package engine

import "math/rand"

// Generator samples word-shaped strings over an unlocked letter set, with
// per-letter weights that bias which letters appear.
type Generator struct {
	model    *Model
	unlocked [26]bool
	weights  [26]float64
	rnd      *rand.Rand
}

// NewGenerator builds a generator for the given unlocked letters and weights.
// A nil weights map defaults every letter to weight 1.0.
func NewGenerator(m *Model, unlocked []byte, weights map[byte]float64, rnd *rand.Rand) *Generator {
	g := &Generator{model: m, rnd: rnd}
	for _, b := range unlocked {
		if b >= 'a' && b <= 'z' {
			g.unlocked[b-'a'] = true
		}
	}
	for i := 0; i < 26; i++ {
		g.weights[i] = 1.0
	}
	for b, w := range weights {
		if b >= 'a' && b <= 'z' {
			g.weights[b-'a'] = w
		}
	}
	return g
}

// pick draws a letter from probs, weighted by letter weights and restricted to
// the unlocked set. Returns ok=false only if no unlocked letter has weight.
func (g *Generator) pick(probs [26]float64) (byte, bool) {
	var total float64
	var weighted [26]float64
	for i := 0; i < 26; i++ {
		if g.unlocked[i] {
			weighted[i] = probs[i] * g.weights[i]
			total += weighted[i]
		}
	}
	if total <= 0 {
		return 0, false
	}
	r := g.rnd.Float64() * total
	for i := 0; i < 26; i++ {
		r -= weighted[i]
		if r <= 0 {
			return byte('a' + i), true
		}
	}
	return 'z', true
}

// Word samples one word with length in [minLen, maxLen].
func (g *Generator) Word(minLen, maxLen int) string {
	if maxLen < minLen {
		maxLen = minLen
	}
	n := minLen + g.rnd.Intn(maxLen-minLen+1)
	out := make([]byte, 0, n)
	for len(out) < n {
		first, ok := g.pick(g.model.starts)
		if !ok {
			return ""
		}
		out = append(out, first)
		for len(out) < n {
			next, ok := g.pick(g.model.next[first-'a'])
			if !ok {
				break
			}
			out = append(out, next)
			first = next
		}
	}
	return string(out)
}

// Lesson generates words until the joined text (spaces count toward the
// target) reaches targetChars. No trailing space after the final word.
func (g *Generator) Lesson(targetChars int) []string {
	var words []string
	chars := 0
	spaces := 0
	for chars+spaces < targetChars {
		w := g.Word(2, 7)
		words = append(words, w)
		chars += len(w)
		spaces = len(words) - 1
	}
	return words
}
