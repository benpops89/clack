package ui

import (
	"fmt"
	"strings"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) updatePractice(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyCtrlP:
		m.prevScreen = m.screen
		m.screen = screenProgress
		return m, nil
	case tea.KeyEsc:
		// Abandon the lesson: the runner works on a cloned KeyMap, so nothing
		// is persisted.
		m.screen = screenLanding
		return m, nil
	case tea.KeyCtrlL:
		m.data.Settings.TokenMode = engine.NextTokenMode(engine.TokenMode(m.data.Settings.TokenMode))
		_ = store.Save(m.data)
		m.startLesson()
		return m, nil
	case tea.KeyTab:
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
		m.startLesson()
		return m, nil
	case tea.KeySpace:
		m.press(' ')
		return m, nil
	case tea.KeyRunes:
		if len(msg.Runes) == 1 {
			b := msg.Runes[0]
			if (b >= 'a' && b <= 'z') || b == ' ' {
				m.press(byte(b))
			}
		}
	}
	return m, nil
}

// press feeds a keystroke to the runner and completes the lesson when done.
func (m *Model) press(b byte) {
	m.runner.Press(b)
	if m.runner.Done() {
		m.finishLesson()
	}
}

func (m *Model) viewPractice() string {
	r := m.runner.Result()
	var b strings.Builder
	b.WriteString(m.styles.header.Render(fmt.Sprintf(
		"%s · %s · %d chars · %d wpm · %.0f%% acc",
		m.data.Settings.Mode, m.data.Settings.TokenMode, m.data.Settings.LessonLen, int(r.WPM), r.Accuracy*100,
	)))
	b.WriteString("\n\n")
	b.WriteString(m.renderText())
	b.WriteString("\n" + m.styles.footer.Render("ctrl+l length · Tab weighting · ctrl+p progress · esc hub · ctrl+c quit"))
	if m.width <= 0 || m.height <= 0 {
		return b.String()
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, b.String())
}

// renderText lays out the lesson words wrapped to the terminal width and
// colors completed text, the current character, and the remaining text.
// Positions where an error was made stay red even after being corrected, and
// spaces render as dots (·) like keybr.
func (m *Model) renderText() string {
	// Constrain the lesson text to 80% of the terminal width so lines stay
	// comfortable to track on wide terminals.
	width := m.width * 4 / 5
	if width < 20 {
		width = 20
	}
	// display renders a whole token: spaces become dots.
	display := func(t string) string {
		if t == " " {
			return "·"
		}
		return t
	}
	// displayChar renders one display cell of a token: dots for spaces.
	displayChar := func(t string, i int) string {
		if t == " " {
			return "·"
		}
		return t[i : i+1]
	}
	var tokens []string
	for i, w := range m.words {
		if i > 0 {
			tokens = append(tokens, " ")
		}
		tokens = append(tokens, w)
	}
	var lines [][]string
	var line []string
	lineLen := 0
	for _, t := range tokens {
		if lineLen+len(t) > width && len(line) > 0 {
			lines = append(lines, line)
			line = nil
			lineLen = 0
		}
		line = append(line, t)
		lineLen += len(t)
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	pos := m.runner.Pos()
	idx := 0
	var out strings.Builder
	for _, toks := range lines {
		for _, t := range toks {
			// Completed region: render char by char, keeping errors red.
			if idx+len(t) <= pos {
				for i := 0; i < len(t); i++ {
					ch := displayChar(t, i)
					if m.runner.HadError(idx + i) {
						out.WriteString(m.styles.error.Render(ch))
					} else {
						out.WriteString(m.styles.done.Render(ch))
					}
				}
			} else if idx >= pos {
				out.WriteString(m.styles.rest.Render(display(t)))
			} else {
				// Partially typed token: done prefix, current char, rest.
				off := pos - idx
				for i := 0; i < off; i++ {
					ch := displayChar(t, i)
					if m.runner.HadError(idx + i) {
						out.WriteString(m.styles.error.Render(ch))
					} else {
						out.WriteString(m.styles.done.Render(ch))
					}
				}
				cur := displayChar(t, off)
				if m.runner.HadError(pos) {
					out.WriteString(m.styles.error.Render(cur))
				} else {
					out.WriteString(m.styles.current.Render(cur))
				}
				if off+1 < len(t) {
					out.WriteString(m.styles.rest.Render(display(t[off+1:])))
				}
			}
			idx += len(t)
		}
		out.WriteString("\n")
	}
	return out.String()
}
