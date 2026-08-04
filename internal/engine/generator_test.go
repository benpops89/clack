package engine

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"
)

func TestGeneratorWordsUseOnlyUnlocked(t *testing.T) {
	m := Train([]string{"the", "hen", "ten", "net", "tea", "eat"})
	g := NewGenerator(m, []byte("ent"), nil, rand.New(rand.NewSource(1)))
	for i := 0; i < 1000; i++ {
		w := g.Word(2, 7)
		if len(w) < 2 || len(w) > 7 {
			t.Fatalf("word %q length %d outside [2,7]", w, len(w))
		}
		for _, c := range w {
			if !bytes.ContainsRune([]byte("ent"), c) {
				t.Fatalf("word %q contains %q outside unlocked set", w, c)
			}
		}
	}
}

func TestGeneratorWeightsShiftLetters(t *testing.T) {
	m := Train([]string{"zoo", "zip", "zap", "cat", "dog", "run"})
	unlocked := []byte("zcdropiangt")
	base := map[byte]float64{}
	for _, c := range unlocked {
		base[c] = 1
	}
	weak := map[byte]float64{'z': 100}
	counts := func(weights map[byte]float64) map[byte]int {
		g := NewGenerator(m, unlocked, weights, rand.New(rand.NewSource(42)))
		cnt := map[byte]int{}
		for i := 0; i < 5000; i++ {
			for _, c := range g.Word(2, 7) {
				cnt[byte(c)]++
			}
		}
		return cnt
	}
	plain := counts(base)
	boosted := counts(weak)
	if boosted['z'] <= plain['z'] {
		t.Fatalf("expected z to appear more when boosted: plain=%d boosted=%d", plain['z'], boosted['z'])
	}
}

func TestGeneratorDeterministicWithSeed(t *testing.T) {
	m := Train([]string{"the", "hen", "ten"})
	g1 := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(7)))
	g2 := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(g1.Lesson(100), g2.Lesson(100)) {
		t.Fatal("same seed must produce identical lessons")
	}
}

func TestLessonReachesTarget(t *testing.T) {
	m := Train([]string{"the", "hen", "ten", "net"})
	g := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(3)))
	words := g.Lesson(30)
	total := 0
	for i, w := range words {
		total += len(w)
		if i < len(words)-1 {
			total++ // space
		}
	}
	if total < 30 {
		t.Fatalf("lesson has %d chars, want >= 30", total)
	}
	if total > 60 {
		t.Fatalf("lesson overshot target: %d chars", total)
	}
}
