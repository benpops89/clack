package engine

import "testing"

func TestTrainStartProb(t *testing.T) {
	m := Train([]string{"the", "the", "hen"})
	got := m.StartProb('t')
	if got <= 0 || got >= 1 {
		t.Fatalf("StartProb('t') = %v, want in (0,1)", got)
	}
	total := 0.0
	for i := 0; i < 26; i++ {
		total += m.StartProb(byte('a' + i))
	}
	if total < 0.99 || total > 1.01 {
		t.Fatalf("start probabilities sum to %v, want ~1", total)
	}
}

func TestTrainNextProb(t *testing.T) {
	m := Train([]string{"the", "the", "the"})
	if m.NextProb('t', 'h') <= 0 {
		t.Fatal("NextProb(t,h) should be > 0")
	}
	if m.NextProb('t', 'z') <= 0 {
		t.Fatal("smoothing failed: NextProb(t,z) should be > 0")
	}
	if m.NextProb('t', 'h') <= m.NextProb('t', 'z') {
		t.Fatalf("expected th > tz, got th=%v tz=%v", m.NextProb('t', 'h'), m.NextProb('t', 'z'))
	}
}

func TestTrainIgnoresNonLetters(t *testing.T) {
	m := Train([]string{"the", "t-he!"})
	if m.NextProb('t', 'h') <= 0 {
		t.Fatal("expected th > 0")
	}
	if m.StartProb('t') <= 0 {
		t.Fatal("expected t start probability > 0")
	}
}
