package engine

import (
	"testing"
	"time"
)

func TestComputeWPM(t *testing.T) {
	if got := ComputeWPM(50, time.Minute); got != 10 {
		t.Fatalf("ComputeWPM(50, 1m) = %v, want 10", got)
	}
	if got := ComputeWPM(100, 0); got != 0 {
		t.Fatalf("ComputeWPM with zero duration = %v, want 0", got)
	}
}

func TestComputeAccuracy(t *testing.T) {
	if got := ComputeAccuracy(90, 100); got != 0.9 {
		t.Fatalf("ComputeAccuracy(90,100) = %v, want 0.9", got)
	}
	if got := ComputeAccuracy(0, 0); got != 1 {
		t.Fatalf("ComputeAccuracy(0,0) = %v, want 1", got)
	}
}

func TestConfidence(t *testing.T) {
	weak := &KeyStats{Samples: 10, Errors: 0, Speed: 40, Elapsed: time.Minute}
	if got := Confidence(weak, 35); got >= 0.5 {
		t.Fatalf("under-sampled key confidence = %v, want < 0.5", got)
	}
	strong := &KeyStats{Samples: 100, Errors: 0, Speed: 40, Elapsed: time.Minute}
	if got := Confidence(strong, 35); got != 1 {
		t.Fatalf("strong key confidence = %v, want 1", got)
	}
	if got := Confidence(nil, 35); got != 0 {
		t.Fatalf("nil stats confidence = %v, want 0", got)
	}
}

func TestIsConfident(t *testing.T) {
	good := &KeyStats{Samples: 100, Errors: 1, Speed: 40}
	if !IsConfident(good, 35) {
		t.Fatal("expected confident")
	}
	slow := &KeyStats{Samples: 100, Errors: 1, Speed: 20}
	if IsConfident(slow, 35) {
		t.Fatal("expected not confident (slow)")
	}
	sloppy := &KeyStats{Samples: 100, Errors: 10, Speed: 40}
	if IsConfident(sloppy, 35) {
		t.Fatal("expected not confident (sloppy)")
	}
	few := &KeyStats{Samples: 10, Errors: 0, Speed: 40}
	if IsConfident(few, 35) {
		t.Fatal("expected not confident (few samples)")
	}
	if IsConfident(nil, 35) {
		t.Fatal("nil stats must not be confident")
	}
}

func TestKeyMapGetAndClone(t *testing.T) {
	km := KeyMap{}
	ks := km.Get("e")
	ks.Samples = 5
	if km.Get("e").Samples != 5 {
		t.Fatal("Get must return the same entry")
	}
	c := CloneKeys(km)
	c.Get("e").Samples = 9
	if km.Get("e").Samples != 5 {
		t.Fatal("Clone must not alias the original")
	}
}

func TestWeakestKey(t *testing.T) {
	km := KeyMap{}
	km["a"] = &KeyStats{Key: "a", Samples: 100, Errors: 0, Speed: 40}
	km["r"] = &KeyStats{Key: "r", Samples: 100, Errors: 20, Speed: 20}
	km["s"] = &KeyStats{Key: "s", Samples: 100, Errors: 0, Speed: 38}
	key, ok := WeakestKey([]byte("ars"), km, 35)
	if !ok || key != 'r' {
		t.Fatalf("WeakestKey = %q, ok=%v, want 'r'", key, ok)
	}
	if _, ok := WeakestKey(nil, km, 35); ok {
		t.Fatal("empty unlocked set must report no weakest key")
	}
}
