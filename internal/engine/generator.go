package engine

import "math/rand"

// Generator samples real words whose letters are all in the unlocked set,
// weighted so words containing weak letters are chosen more often.
type Generator struct {
	words   []string
	weights []float64 // parallel to words: selection weight
	total   float64
	rnd     *rand.Rand
}

// NewGenerator builds a generator over words restricted to unlocked letters.
// A nil weights map defaults every letter to weight 1.0. A word's weight is
// the sum of its letters' weights, so weak keys attract practice. If no input
// word fits the unlocked set, the full input list is used as a fallback so
// lessons can never be empty.
func NewGenerator(words []string, unlocked []byte, weights map[byte]float64, rnd *rand.Rand) *Generator {
	letterWeight := [26]float64{}
	for i := range letterWeight {
		letterWeight[i] = 1.0
	}
	for b, w := range weights {
		if b >= 'a' && b <= 'z' {
			letterWeight[b-'a'] = w
		}
	}
	var allowed [26]bool
	for _, b := range unlocked {
		if b >= 'a' && b <= 'z' {
			allowed[b-'a'] = true
		}
	}
	g := &Generator{rnd: rnd}
	for _, w := range words {
		ok := len(w) > 0
		sum := 0.0
		for i := 0; i < len(w) && ok; i++ {
			if w[i] < 'a' || w[i] > 'z' || !allowed[w[i]-'a'] {
				ok = false
				break
			}
			sum += letterWeight[w[i]-'a']
		}
		if !ok {
			continue
		}
		g.words = append(g.words, w)
		g.weights = append(g.weights, sum)
		g.total += sum
	}
	if len(g.words) == 0 {
		g.words = words
		g.weights = make([]float64, len(words))
		for i := range words {
			g.weights[i] = 1.0
		}
		g.total = float64(len(words))
	}
	return g
}

// Word samples one word.
func (g *Generator) Word() string {
	if len(g.words) == 0 {
		return ""
	}
	r := g.rnd.Float64() * g.total
	for i, w := range g.words {
		r -= g.weights[i]
		if r <= 0 {
			return w
		}
	}
	return g.words[len(g.words)-1]
}

// Lesson generates words until the joined text (spaces count toward the
// target) reaches targetChars. No trailing space after the final word.
func (g *Generator) Lesson(targetChars int) []string {
	var words []string
	chars := 0
	spaces := 0
	for chars+spaces < targetChars {
		w := g.Word()
		if w == "" {
			return words
		}
		words = append(words, w)
		chars += len(w)
		spaces = len(words) - 1
	}
	return words
}
