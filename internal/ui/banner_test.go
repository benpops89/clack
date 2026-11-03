package ui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestBannerShape(t *testing.T) {
	lines := banner()
	if len(lines) != 5 {
		t.Fatalf("banner has %d lines, want 5", len(lines))
	}
	width := lipgloss.Width(lines[0])
	if width == 0 {
		t.Fatal("banner first line is empty")
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Fatalf("line %d width %d, want %d", i, got, width)
		}
	}
}
