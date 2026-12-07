package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// bannerGlyphs is a 5-row block font. Every glyph is exactly four columns wide
// so the rendered wordmark has uniform line width.
var bannerGlyphs = map[rune][]string{
	'c': {"████", "█   ", "█   ", "█   ", "████"},
	'l': {"█   ", "█   ", "█   ", "█   ", "████"},
	'a': {"████", "   █", "████", "█  █", "████"},
	'k': {"█  █", "█ █ ", "██  ", "█ █ ", "█  █"},
}

// banner renders the clack wordmark as five lines, each columns wide, so the
// wordmark spans the same distance as the description beneath it. Every source
// glyph is four columns wide; it is doubled to eight, and any columns left over
// widen the gaps between letters.
func banner(columns int) []string {
	const word = "clack"
	const rows = 5
	const glyphWidth = 8
	letters := len([]rune(word))
	natural := letters*glyphWidth + (letters - 1)
	gap := 1
	if columns > natural {
		gap += (columns - natural) / (letters - 1)
	}
	lines := make([]string, rows)
	for row := 0; row < rows; row++ {
		parts := make([]string, 0, letters)
		for _, r := range word {
			var b strings.Builder
			for _, cell := range bannerGlyphs[r][row] {
				b.WriteRune(cell)
				b.WriteRune(cell)
			}
			parts = append(parts, b.String())
		}
		line := strings.Join(parts, strings.Repeat(" ", gap))
		if pad := columns - lipgloss.Width(line); pad > 0 {
			line += strings.Repeat(" ", pad)
		}
		lines[row] = line
	}
	return lines
}
