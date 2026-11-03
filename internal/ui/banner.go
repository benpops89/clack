package ui

import "strings"

// bannerGlyphs is a 5-row block font. Every glyph is exactly four columns wide
// so the rendered wordmark has uniform line width.
var bannerGlyphs = map[rune][]string{
	'c': {"████", "█   ", "█   ", "█   ", "████"},
	'l': {"█   ", "█   ", "█   ", "█   ", "████"},
	'a': {"████", "   █", "████", "█  █", "████"},
	'k': {"█  █", "█ █ ", "██  ", "█ █ ", "█  █"},
}

// banner renders the clack wordmark as five equal-width lines.
func banner() []string {
	const word = "clack"
	const rows = 5
	lines := make([]string, rows)
	for row := 0; row < rows; row++ {
		parts := make([]string, 0, len(word))
		for _, r := range word {
			parts = append(parts, bannerGlyphs[r][row])
		}
		lines[row] = strings.Join(parts, " ")
	}
	return lines
}
