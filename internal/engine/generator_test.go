package engine

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestGeneratorUsesOnlyUnlockedTokens(t *testing.T) {
	words := []string{"the", "hen", "ten", "net", "tea", "eat", "ant", "tan"}
	g := NewGenerator(words, []byte("ent"), nil, TokenNormal, rand.New(rand.NewSource(1)))
	for i := 0; i < 500; i++ {
		word := g.Word()
		for _, c := range word {
			if c != 'e' && c != 'n' && c != 't' {
				t.Fatalf("generated %q contains locked key %q", word, c)
			}
		}
	}
}

func TestGeneratorWeakLetterWeighting(t *testing.T) {
	words := []string{"zoo", "zip", "zap", "cat", "dog"}
	g := NewGenerator(words, []byte("zocdipatg"), map[byte]float64{'z': 100}, TokenNormal, rand.New(rand.NewSource(42)))
	zWords, otherWords := 0, 0
	for i := 0; i < 2000; i++ {
		if strings.ContainsRune(g.Word(), 'z') {
			zWords++
		} else {
			otherWords++
		}
	}
	if zWords <= otherWords {
		t.Fatalf("z words did not dominate: z=%d other=%d", zWords, otherWords)
	}
}

func TestGeneratorSeedIsDeterministic(t *testing.T) {
	words := []string{"ten", "net", "ant", "tan"}
	g1 := NewGenerator(words, []byte("ent"), nil, TokenBigrams, rand.New(rand.NewSource(7)))
	g2 := NewGenerator(words, []byte("ent"), nil, TokenBigrams, rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(g1.Lesson(50), g2.Lesson(50)) {
		t.Fatal("same seed must produce same lesson")
	}
}

func TestGeneratorModesRespectLength(t *testing.T) {
	words := []string{"an", "rain", "stone", "treat"}
	for _, tc := range []struct {
		mode TokenMode
		min  int
		max  int
	}{
		{TokenBigrams, 2, 2},
		{TokenShort, 2, 4},
		{TokenNormal, 3, 8},
	} {
		g := NewGenerator(words, []byte("anristoe"), nil, tc.mode, rand.New(rand.NewSource(2)))
		for i := 0; i < 20; i++ {
			word := g.Word()
			if len(word) < tc.min || len(word) > tc.max {
				t.Fatalf("%s generated %q outside %d-%d", tc.mode, word, tc.min, tc.max)
			}
		}
	}
}

func TestLessonReachesTarget(t *testing.T) {
	words := []string{"ten", "net", "ant", "tan"}
	g := NewGenerator(words, []byte("ent"), nil, TokenShort, rand.New(rand.NewSource(3)))
	lesson := g.Lesson(30)
	total := 0
	for i, word := range lesson {
		total += len(word)
		if i < len(lesson)-1 {
			total++ // separator
		}
	}
	if total < 30 {
		t.Fatalf("lesson has %d chars, want >= 30", total)
	}
}
