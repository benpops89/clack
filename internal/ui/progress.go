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
		m.screen = m.prevScreen
	}
	return m, nil
}

func (m *Model) viewProgress() string {
	if m.profile.ID == "" {
		m.profile = engine.DefaultLayout()
	}
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Key progress") + "\n\n")
	b.WriteString("key  samples  errors  wpm  conf  state\n")
	for _, c := range m.profile.AllKeys() {
		ks := m.data.Keys[string(c)]
		state := "locked"
		if m.profile.IsUnlocked(m.data.Settings.Unlocked, c) {
			state = "unlocked"
		}
		fmt.Fprintf(&b, "%s   %6d  %5d  %4.0f  %3.0f%%  %s\n",
			string(c), ks.Samples, ks.Errors, ks.Speed,
			engine.Confidence(&ks, m.data.Settings.TargetWPM)*100, state)
	}
	b.WriteString("\n" + m.styles.footer.Render("esc back · ctrl+c quit"))
	return m.styles.fillFull(b.String(), m.width, m.height)
}
