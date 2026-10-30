package engine

import (
	"testing"
	"time"
)

func TestRunnerAdvancesOnCorrect(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	if r.Target() != 't' {
		t.Fatalf("Target() = %q, want t", r.Target())
	}
	r.Press('t')
	if r.Target() != 'h' {
		t.Fatalf("Target() = %q, want h", r.Target())
	}
	ks := r.Stats().Get("t")
	if ks.Samples != 1 || ks.Errors != 0 {
		t.Fatalf("t stats = %+v, want 1 sample 0 errors", ks)
	}
}

func TestRunnerErrorDoesNotAdvance(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	r.Press('x')
	if r.Target() != 't' {
		t.Fatalf("Target() = %q, want t (no advance on error)", r.Target())
	}
	ks := r.Stats().Get("t")
	if ks.Samples != 0 || ks.Errors != 1 {
		t.Fatalf("t stats = %+v, want 0 samples 1 error", ks)
	}
}

func TestRunnerSpaceBetweenWords(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if r.Target() != ' ' {
		t.Fatalf("Target() = %q, want space", r.Target())
	}
	r.Press(' ')
	if r.Target() != 'n' {
		t.Fatalf("Target() = %q, want n", r.Target())
	}
}

func TestRunnerCompletesWithoutTrailingSpace(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if !r.Done() {
		t.Fatal("runner should be done after last char of last word")
	}
}

func TestRunnerResult(t *testing.T) {
	r := NewRunner([]string{"ab"}, KeyMap{})
	r.Press('a')
	r.Press('x') // error
	r.Press('b')
	if !r.Done() {
		t.Fatal("expected done")
	}
	res := r.Result()
	if res.Chars != 2 || res.Errors != 1 {
		t.Fatalf("result = %+v, want 2 chars 1 error", res)
	}
	if res.Accuracy != 2.0/3.0 {
		t.Fatalf("accuracy = %v, want %v", res.Accuracy, 2.0/3.0)
	}
}

func TestRunnerAccumulatesOntoInitialStats(t *testing.T) {
	initial := KeyMap{}
	initial.Get("t").Samples = 10
	r := NewRunner([]string{"the"}, initial)
	r.Press('t')
	if r.Stats().Get("t").Samples != 11 {
		t.Fatalf("samples = %d, want 11 (accumulated)", r.Stats().Get("t").Samples)
	}
	if initial.Get("t").Samples != 10 {
		t.Fatal("NewRunner must not mutate the caller's map")
	}
}

func TestRunnerPos(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if r.Pos() != 3 {
		t.Fatalf("Pos() = %d, want 3 (the space)", r.Pos())
	}
	r.Press(' ')
	if r.Pos() != 4 {
		t.Fatalf("Pos() = %d, want 4 (the n)", r.Pos())
	}
}

func TestRunnerTracksErrorPositions(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	r.Press('x')
	if !r.HadError(0) {
		t.Fatal("expected error recorded at position 0")
	}
	r.Press('t')
	r.Press('h')
	r.Press('e')
	if !r.HadError(0) {
		t.Fatal("error position must persist after correction")
	}
	if r.HadError(1) {
		t.Fatal("no error expected at position 1")
	}
}

func TestRunnerCapsIdleElapsed(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	base := time.Now()
	r.now = func() time.Time { return base }
	r.targetSetAt = base
	base = base.Add(30 * time.Second) // long pause before the first key
	r.Press('t')
	ks := r.Stats().Get("t")
	if ks.Elapsed > MaxKeyElapsed {
		t.Fatalf("elapsed = %v, want <= %v (idle time must be capped)", ks.Elapsed, MaxKeyElapsed)
	}
}
