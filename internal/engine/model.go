// Package engine implements the adaptive typing-trainer core. It must never
// import UI or persistence packages.
package engine

// Model is a character bigram model of word-shaped text, trained from a word
// list. All probabilities use Laplace smoothing so every pair is non-zero.
type Model struct {
	starts [26]float64     // probability a word starts with each letter
	next   [26][26]float64 // probability letter j follows letter i
}

// Train builds a Model from words. Non a-z characters are ignored.
func Train(words []string) *Model {
	var startCounts [26]int
	var pairCounts [26][26]int
	totalWords := 0
	for _, w := range words {
		if w == "" {
			continue
		}
		if w[0] >= 'a' && w[0] <= 'z' {
			startCounts[w[0]-'a']++
			totalWords++
		}
		for i := 0; i+1 < len(w); i++ {
			if w[i] >= 'a' && w[i] <= 'z' && w[i+1] >= 'a' && w[i+1] <= 'z' {
				pairCounts[w[i]-'a'][w[i+1]-'a']++
			}
		}
	}
	m := &Model{}
	for i := 0; i < 26; i++ {
		m.starts[i] = float64(startCounts[i]+1) / float64(totalWords+26)
		rowTotal := 0
		for j := 0; j < 26; j++ {
			rowTotal += pairCounts[i][j]
		}
		for j := 0; j < 26; j++ {
			m.next[i][j] = float64(pairCounts[i][j]+1) / float64(rowTotal+26)
		}
	}
	return m
}

// StartProb returns the probability that a word starts with b.
func (m *Model) StartProb(b byte) float64 { return m.starts[b-'a'] }

// NextProb returns the probability that next follows prev inside a word.
func (m *Model) NextProb(prev, next byte) float64 { return m.next[prev-'a'][next-'a'] }
