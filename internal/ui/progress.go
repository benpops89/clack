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
	b.WriteString(m.gateSummary() + "\n\n")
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
	return b.String()
}

// gateSummary explains why the next row has or has not unlocked yet.
func (m *Model) gateSummary() string {
	unlocked := m.profile.UnlockedKeys(m.data.Settings.Unlocked)
	gate := m.profile.EvaluateGate(unlocked, m.keyMap(), m.data.Settings.TargetWPM, m.data.Settings.LessonsSinceUnlock)
	if gate.Group == "" {
		return m.styles.footer.Render("gate: all rows unlocked")
	}
	remaining := gate.Backstop - gate.LessonsSince
	if remaining < 0 {
		remaining = 0
	}
	status := fmt.Sprintf("gate: %s needs %d/%d confident \u00b7 %d/%d now \u00b7 backstop in %d lessons",
		gate.Group, gate.Required, gate.GroupSize, gate.Confident, gate.GroupSize, remaining)
	return m.styles.footer.Render(status)
}
