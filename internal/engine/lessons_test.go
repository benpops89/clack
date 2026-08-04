package engine

import "testing"

func TestInitialLetters(t *testing.T) {
	if got := string(InitialLetters()); got != "eniarlt" {
		t.Fatalf("InitialLetters() = %q, want %q", got, "eniarlt")
	}
}

func TestUnlockedSetValidation(t *testing.T) {
	if got := string(UnlockedSet("")); got != "eniarlt" {
		t.Fatalf("empty stored = %q, want initial set", got)
	}
	if got := string(UnlockedSet("eniarltosu")); got != "eniarltosu" {
		t.Fatalf("valid prefix = %q, want unchanged", got)
	}
	if got := string(UnlockedSet("zqxj")); got != "eniarlt" {
		t.Fatalf("invalid stored = %q, want initial set", got)
	}
}

func TestNextLetter(t *testing.T) {
	confident := func() KeyMap {
		km := KeyMap{}
		for _, c := range "eniarlt" {
			km[string(c)] = &KeyStats{Samples: 100, Errors: 1, Speed: 40}
		}
		return km
	}
	unlocked := InitialLetters()
	next, ok := NextLetter(unlocked, confident(), 35)
	if !ok || next != 'o' {
		t.Fatalf("NextLetter = (%q, %v), want ('o', true)", next, ok)
	}
	km := confident()
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 40}
	if got, ok := NextLetter(unlocked, km, 35); ok {
		t.Fatalf("expected no unlock with a weak key, got %q", got)
	}
}

func TestComputeWeightsExercise(t *testing.T) {
	km := KeyMap{}
	km["e"] = &KeyStats{Samples: 100, Errors: 0, Speed: 40}  // strong
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20} // weak
	w := ComputeWeights(InitialLetters(), km, "exercise")
	if w['t'] <= w['e'] {
		t.Fatalf("weak key t should outweigh strong key e: t=%v e=%v", w['t'], w['e'])
	}
}

func TestComputeWeightsPractice(t *testing.T) {
	km := KeyMap{}
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20}
	w := ComputeWeights(InitialLetters(), km, "practice")
	if w['t'] != BaseFreq['t'] || w['e'] != BaseFreq['e'] {
		t.Fatalf("practice mode must not adapt: t=%v e=%v", w['t'], w['e'])
	}
}
