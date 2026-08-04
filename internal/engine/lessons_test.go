package engine

import "testing"

func TestComputeWeightsExercise(t *testing.T) {
	km := KeyMap{}
	km["e"] = &KeyStats{Samples: 100, Errors: 0, Speed: 40}  // strong
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20} // weak
	w := ComputeWeights(DefaultLayout().InitialKeys(), km, "exercise")
	if w['t'] <= w['e'] {
		t.Fatalf("weak key t should outweigh strong key e: t=%v e=%v", w['t'], w['e'])
	}
}

func TestComputeWeightsPractice(t *testing.T) {
	km := KeyMap{}
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20}
	w := ComputeWeights(DefaultLayout().InitialKeys(), km, "practice")
	if w['t'] != BaseFreq['t'] || w['e'] != BaseFreq['e'] {
		t.Fatalf("practice mode must not adapt: t=%v e=%v", w['t'], w['e'])
	}
}
