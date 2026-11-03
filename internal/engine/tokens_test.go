package engine

import "testing"

func tokenTexts(pool []WeightedToken) []string {
	texts := make([]string, 0, len(pool))
	for _, token := range pool {
		texts = append(texts, token.Text)
	}
	return texts
}

func containsToken(tokens []string, wanted string) bool {
	for _, token := range tokens {
		if token == wanted {
			return true
		}
	}
	return false
}

func TestTokenModeCycle(t *testing.T) {
	if NextTokenMode(TokenBigrams) != TokenShort ||
		NextTokenMode(TokenShort) != TokenNormal ||
		NextTokenMode(TokenNormal) != TokenBigrams {
		t.Fatal("unexpected token mode cycle")
	}
	if ValidTokenMode("bad") {
		t.Fatal("invalid mode accepted")
	}
}

func TestBigramPoolUsesWordsAndCorpusPairs(t *testing.T) {
	words := []string{"an", "rain", "stone"}
	pool := BuildTokenPool(words, []byte("anristoe"), nil, TokenBigrams)
	texts := tokenTexts(pool)
	if !containsToken(texts, "an") {
		t.Fatal("expected actual two-letter word an")
	}
	if !containsToken(texts, "ra") || !containsToken(texts, "st") {
		t.Fatalf("expected corpus pairs in %v", texts)
	}
	for _, token := range texts {
		if len(token) != 2 {
			t.Fatalf("token %q is not a bigram", token)
		}
	}
}

func TestTokenPoolsRespectLengthsAndUnlockedKeys(t *testing.T) {
	words := []string{"an", "rain", "stone", "treat", "zoo"}
	for _, tc := range []struct {
		mode TokenMode
		min  int
		max  int
	}{
		{TokenShort, 2, 4},
		{TokenNormal, 3, 8},
	} {
		for _, token := range BuildTokenPool(words, []byte("anristoe"), nil, tc.mode) {
			if len(token.Text) < tc.min || len(token.Text) > tc.max {
				t.Fatalf("%s token %q outside %d-%d", tc.mode, token.Text, tc.min, tc.max)
			}
			for _, c := range token.Text {
				if c == 'z' {
					t.Fatalf("locked key z appeared in %q", token.Text)
				}
			}
		}
	}
}

func TestTokenPoolFallbackIsNonEmpty(t *testing.T) {
	pool := BuildTokenPool([]string{"zoo"}, []byte("an"), nil, TokenNormal)
	if len(pool) == 0 {
		t.Fatal("expected fallback token pool")
	}
}

func TestPrevTokenMode(t *testing.T) {
	if PrevTokenMode(TokenBigrams) != TokenNormal ||
		PrevTokenMode(TokenShort) != TokenBigrams ||
		PrevTokenMode(TokenNormal) != TokenShort {
		t.Fatal("unexpected reverse token mode cycle")
	}
}

func TestPrevTokenModeInvertsNext(t *testing.T) {
	for _, mode := range []TokenMode{TokenBigrams, TokenShort, TokenNormal} {
		if got := PrevTokenMode(NextTokenMode(mode)); got != mode {
			t.Fatalf("Prev(Next(%s)) = %s, want %s", mode, got, mode)
		}
	}
}
