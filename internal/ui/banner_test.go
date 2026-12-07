package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestBannerShape(t *testing.T) {
	lines := banner(lipgloss.Width(blurb))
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

func TestBannerSpansDescriptionWidth(t *testing.T) {
	want := lipgloss.Width(blurb)
	for i, line := range banner(want) {
		if got := lipgloss.Width(line); got != want {
			t.Fatalf("line %d width %d, want %d (the description's width)", i, got, want)
		}
	}
	if !strings.Contains(strings.Join(banner(want), "\n"), "████") {
		t.Fatal("banner lost its block glyphs")
	}
}

func TestBannerDoublesGlyphWidth(t *testing.T) {
	lines := banner(lipgloss.Width(blurb))
	// The source 'l' glyph is "█   ", so a doubled row must start with "██".
	if !strings.HasPrefix(lines[0], "██") {
		t.Fatalf("first row = %q, want a doubled stem", lines[0])
	}
}
