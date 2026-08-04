package engine

import "math/rand"

// Generator samples weighted tokens from a mode-specific pool.
type Generator struct {
	tokens  []string
	weights []float64
	total   float64
	rnd     *rand.Rand
}

// NewGenerator builds a generator over words restricted to unlocked letters
// and selected according to mode.
func NewGenerator(words []string, unlocked []byte, weights map[byte]float64, mode TokenMode, rnd *rand.Rand) *Generator {
	pool := BuildTokenPool(words, unlocked, weights, mode)
	g := &Generator{rnd: rnd}
	for _, token := range pool {
		g.tokens = append(g.tokens, token.Text)
		g.weights = append(g.weights, token.Weight)
		g.total += token.Weight
	}
	return g
}

// Word samples one token from the weighted pool.
func (g *Generator) Word() string {
	if len(g.tokens) == 0 || g.total <= 0 {
		return ""
	}
	r := g.rnd.Float64() * g.total
	for i, token := range g.tokens {
		r -= g.weights[i]
		if r <= 0 {
			return token
		}
	}
	return g.tokens[len(g.tokens)-1]
}

// Lesson generates tokens until the joined text reaches targetChars. Spaces
// separate tokens but no trailing separator is included after the final token.
func (g *Generator) Lesson(targetChars int) []string {
	var tokens []string
	chars := 0
	separators := 0
	for chars+separators < targetChars {
		token := g.Word()
		if token == "" {
			return tokens
		}
		tokens = append(tokens, token)
		chars += len(token)
		separators = len(tokens) - 1
	}
	return tokens
}
