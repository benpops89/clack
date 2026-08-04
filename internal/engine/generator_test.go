package engine

import (
	"bytes"
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestGeneratorWordsOnlyUnlocked(t *testing.T) {
	words := []string{"the", "hen", "ten", "net", "tea", "eat", "ant", "tan"}
	g := NewGenerator(words, []byte("ent"), nil, rand.New(rand.NewSource(1)))
	for i := 0; i < 500; i++ {
		w := g.Word()
		if w == "" {
			t.Fatal("unexpected empty word")
		}
		for _, c := range w {
			if !bytes.ContainsRune([]byte("ent"), c) {
				t.Fatalf("word %q contains %q outside unlocked set", w, c)
			}
		}
	}
}

func TestGeneratorWeightsPreferWeakLetters(t *testing.T) {
	words := []string{"zoo", "zip", "zap", "cat", "dog"}
	unlocked := []byte("zocdipatg")
	g := NewGenerator(words, unlocked, map[byte]float64{'z': 100}, rand.New(rand.NewSource(42)))
	zWords, others := 0, 0
	for i := 0; i < 2000; i++ {
		if strings.ContainsRune(g.Word(), 'z') {
			zWords++
		} else {
			others++
		}
	}
	if zWords <= others {
		t.Fatalf("expected z-words to dominate: z=%d other=%d", zWords, others)
	}
}

func TestGeneratorDeterministicWithSeed(t *testing.T) {
	words := []string{"ten", "net", "ant", "tan", "the"}
	g1 := NewGenerator(words, []byte("ent"), nil, rand.New(rand.NewSource(7)))
	g2 := NewGenerator(words, []byte("ent"), nil, rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(g1.Lesson(50), g2.Lesson(50)) {
		t.Fatal("same seed must produce identical lessons")
	}
}

func TestLessonReachesTarget(t *testing.T) {
	words := []string{"ten", "net", "ant", "tan"}
	g := NewGenerator(words, []byte("ent"), nil, rand.New(rand.NewSource(3)))
	lesson := g.Lesson(30)
	total := 0
	for i, w := range lesson {
		total += len(w)
		if i < len(lesson)-1 {
			total++ // space
		}
	}
	if total < 30 {
		t.Fatalf("lesson has %d chars, want >= 30", total)
	}
	if total > 45 {
		t.Fatalf("lesson overshot target: %d chars", total)
	}
}
