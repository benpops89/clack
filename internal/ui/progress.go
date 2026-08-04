package ui

import (
	"fmt"
	"strings"

	"clack/internal/engine"

	"github.com/charmbracelet/bubbletea"
)

func (m *Model) updateProgress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc, tea.KeyCtrlP:
		m.screen = screenPractice
	}
	return m, nil
}

func (m *Model) viewProgress() string {
	unlocked := engine.UnlockedSet(m.data.Settings.Unlocked)
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Key progress") + "\n\n")
	b.WriteString("key  samples  errors  wpm  conf  state\n")
	for _, c := range engine.LetterFreq {
		ks := m.data.Keys[string(c)]
		state := "locked"
		for _, u := range unlocked {
			if u == c {
				state = "unlocked"
			}
		}
		fmt.Fprintf(&b, "%s   %6d  %5d  %4.0f  %3.0f%%  %s\n",
			string(c), ks.Samples, ks.Errors, ks.Speed,
			engine.Confidence(&ks, m.data.Settings.TargetWPM)*100, state)
	}
	b.WriteString("\n" + m.styles.footer.Render("esc back · ctrl+c quit"))
	return b.String()
}
