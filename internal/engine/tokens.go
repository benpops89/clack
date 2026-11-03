package engine

// TokenMode controls the length and source of generated lesson tokens.
type TokenMode string

const (
	TokenBigrams TokenMode = "bigrams"
	TokenShort   TokenMode = "short"
	TokenNormal  TokenMode = "normal"
)

// WeightedToken is a candidate lesson token and its sampling weight.
type WeightedToken struct {
	Text   string
	Weight float64
}

// ValidTokenMode reports whether mode is supported.
func ValidTokenMode(mode TokenMode) bool {
	return mode == TokenBigrams || mode == TokenShort || mode == TokenNormal
}

// NextTokenMode cycles through the manual token-length modes.
func NextTokenMode(mode TokenMode) TokenMode {
	switch mode {
	case TokenBigrams:
		return TokenShort
	case TokenShort:
		return TokenNormal
	default:
		return TokenBigrams
	}
}

// PrevTokenMode cycles backwards through the manual token-length modes.
func PrevTokenMode(mode TokenMode) TokenMode {
	switch mode {
	case TokenShort:
		return TokenBigrams
	case TokenNormal:
		return TokenShort
	default:
		return TokenNormal
	}
}

func allowedLetters(unlocked []byte) [26]bool {
	var allowed [26]bool
	for _, key := range unlocked {
		if key >= 'a' && key <= 'z' {
			allowed[key-'a'] = true
		}
	}
	return allowed
}

func allowedWord(word string, allowed [26]bool) bool {
	if word == "" {
		return false
	}
	for _, runeKey := range word {
		key := byte(runeKey)
		if key < 'a' || key > 'z' || !allowed[key-'a'] {
			return false
		}
	}
	return true
}

func letterWeights(weights map[byte]float64) [26]float64 {
	result := [26]float64{}
	for i := range result {
		result[i] = 1
	}
	for key, weight := range weights {
		if key >= 'a' && key <= 'z' && weight > 0 {
			result[key-'a'] = weight
		}
	}
	return result
}

func tokenWeight(token string, weights [26]float64) float64 {
	result := 0.0
	for _, runeKey := range token {
		result += weights[byte(runeKey)-'a']
	}
	if result <= 0 {
		return 1
	}
	return result
}

func appendUnique(pool []string, seen map[string]bool, token string) []string {
	if !seen[token] {
		seen[token] = true
		pool = append(pool, token)
	}
	return pool
}

func buildBigrams(words []string, allowed [26]bool) []string {
	seen := map[string]bool{}
	var pool []string
	for _, word := range words {
		if len(word) == 2 && allowedWord(word, allowed) {
			pool = appendUnique(pool, seen, word)
		}
		for i := 0; i+1 < len(word); i++ {
			pair := word[i : i+2]
			if allowedWord(pair, allowed) {
				pool = appendUnique(pool, seen, pair)
			}
		}
	}
	return pool
}

func buildWords(words []string, allowed [26]bool, minLen, maxLen int) []string {
	seen := map[string]bool{}
	var pool []string
	for _, word := range words {
		if len(word) >= minLen && len(word) <= maxLen && allowedWord(word, allowed) {
			pool = appendUnique(pool, seen, word)
		}
	}
	return pool
}

func buildAllAllowed(words []string, allowed [26]bool) []string {
	return buildWords(words, allowed, 2, 8)
}

// BuildTokenPool creates a deduplicated, weakness-weighted token pool. Empty
// modes fall back to a broader mode so callers can always build a lesson.
func BuildTokenPool(words []string, unlocked []byte, weights map[byte]float64, mode TokenMode) []WeightedToken {
	allowed := allowedLetters(unlocked)
	var texts []string
	switch mode {
	case TokenBigrams:
		texts = buildBigrams(words, allowed)
		if len(texts) == 0 {
			texts = buildWords(words, allowed, 2, 4)
		}
		if len(texts) == 0 {
			texts = buildWords(words, allowed, 3, 8)
		}
	case TokenShort:
		texts = buildWords(words, allowed, 2, 4)
		if len(texts) == 0 {
			texts = buildWords(words, allowed, 3, 8)
		}
	case TokenNormal:
		texts = buildWords(words, allowed, 3, 8)
		if len(texts) == 0 {
			texts = buildAllAllowed(words, allowed)
		}
	default:
		texts = buildWords(words, allowed, 3, 8)
	}
	if len(texts) == 0 && len(unlocked) > 0 {
		texts = []string{string([]byte{unlocked[0], unlocked[0]})}
	}
	weightsByLetter := letterWeights(weights)
	pool := make([]WeightedToken, 0, len(texts))
	for _, text := range texts {
		pool = append(pool, WeightedToken{Text: text, Weight: tokenWeight(text, weightsByLetter)})
	}
	return pool
}
