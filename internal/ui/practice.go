package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) updatePractice(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyCtrlP:
		m.screen = screenProgress
		return m, nil
	case tea.KeyTab:
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
		m.startLesson()
		return m, nil
	case tea.KeyRunes:
		if len(msg.Runes) == 1 {
			b := msg.Runes[0]
			if (b >= 'a' && b <= 'z') || b == ' ' {
				target := m.runner.Target()
				m.runner.Press(byte(b))
				m.lastErr = target != 0 && byte(b) != target
				if m.runner.Done() {
					m.finishLesson()
				}
			}
		}
	}
	return m, nil
}

func (m *Model) viewPractice() string {
	r := m.runner.Result()
	var b strings.Builder
	b.WriteString(m.styles.header.Render(fmt.Sprintf(
		"%s · target %d · %d wpm · %.0f%% acc",
		m.data.Settings.Mode, m.data.Settings.LessonLen, int(r.WPM), r.Accuracy*100,
	)))
	b.WriteString("\n\n")
	b.WriteString(m.renderText())
	b.WriteString("\n\n" + m.styles.footer.Render("Tab mode · ctrl+p progress · ctrl+c quit"))
	return lipgloss.NewStyle().Width(m.width).Padding(0, 1).Render(b.String())
}

// renderText lays out the lesson words wrapped to the terminal width and
// colors completed text, the current character (red when lastErr), and the
// remaining text.
func (m *Model) renderText() string {
	width := m.width - 4
	if width < 20 {
		width = 20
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
	current := m.styles.current
	if m.lastErr {
		current = m.styles.error
	}
	idx := 0
	var out strings.Builder
	for _, toks := range lines {
		for _, t := range toks {
			switch {
			case idx+len(t) <= pos:
				out.WriteString(m.styles.done.Render(t))
			case idx >= pos:
				out.WriteString(m.styles.rest.Render(t))
			default:
				off := pos - idx
				if off > 0 {
					out.WriteString(m.styles.done.Render(t[:off]))
				}
				out.WriteString(current.Render(t[off : off+1]))
				if off+1 < len(t) {
					out.WriteString(m.styles.rest.Render(t[off+1:]))
				}
			}
			idx += len(t)
		}
		out.WriteString("\n")
	}
	return out.String()
}
