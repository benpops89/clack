package ui

import (
	"testing"
	"unicode/utf8"

	"clack/internal/engine"
)

func TestSparklineEmpty(t *testing.T) {
	if got := sparkline(nil, 20); got != "" {
		t.Fatalf("empty input = %q, want empty", got)
	}
	if got := sparkline([]float64{1, 2}, 0); got != "" {
		t.Fatalf("zero width = %q, want empty", got)
	}
}

func TestSparklineRuneCountMatchesValues(t *testing.T) {
	got := sparkline([]float64{10, 20, 30, 40}, 20)
	if n := utf8.RuneCountInString(got); n != 4 {
		t.Fatalf("rendered %d runes (%q), want 4", n, got)
	}
}

func TestSparklineScalesToRange(t *testing.T) {
	got := []rune(sparkline([]float64{0, 100}, 20))
	blocks := []rune("▁▂▃▄▅▆▇█")
	if got[0] != blocks[0] {
		t.Fatalf("min value rendered %q, want %q", got[0], blocks[0])
	}
	if got[1] != blocks[len(blocks)-1] {
		t.Fatalf("max value rendered %q, want %q", got[1], blocks[len(blocks)-1])
	}
}

func TestSparklineIdenticalValuesDoNotPanic(t *testing.T) {
	got := sparkline([]float64{40, 40, 40}, 20)
	if n := utf8.RuneCountInString(got); n != 3 {
		t.Fatalf("rendered %d runes (%q), want 3", n, got)
	}
}

func TestSparklineKeepsNewestValues(t *testing.T) {
	got := sparkline([]float64{1, 2, 3, 100}, 2)
	if n := utf8.RuneCountInString(got); n != 2 {
		t.Fatalf("rendered %d runes (%q), want 2", n, got)
	}
	blocks := []rune("▁▂▃▄▅▆▇█")
	if []rune(got)[1] != blocks[len(blocks)-1] {
		t.Fatalf("newest value should be the maximum glyph, got %q", got)
	}
}

func TestSummarize(t *testing.T) {
	h := summarize([]engine.SessionStats{
		{WPM: 30, Accuracy: 0.9},
		{WPM: 50, Accuracy: 1.0},
		{WPM: 40, Accuracy: 0.95},
	})
	if h.Sessions != 3 {
		t.Fatalf("sessions = %d, want 3", h.Sessions)
	}
	if h.BestWPM != 50 {
		t.Fatalf("best wpm = %v, want 50", h.BestWPM)
	}
	if h.AvgWPM != 40 {
		t.Fatalf("avg wpm = %v, want 40", h.AvgWPM)
	}
	if h.BestAcc != 1.0 {
		t.Fatalf("best acc = %v, want 1.0", h.BestAcc)
	}
	if h.AvgAcc < 0.94 || h.AvgAcc > 0.96 {
		t.Fatalf("avg acc = %v, want ~0.95", h.AvgAcc)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	h := summarize(nil)
	if h.Sessions != 0 || h.BestWPM != 0 || h.AvgWPM != 0 {
		t.Fatalf("empty summary = %+v, want zeroes", h)
	}
}
