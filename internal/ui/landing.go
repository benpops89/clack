package ui

import (
	"fmt"
	"strings"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Landing menu rows.
const (
	landingToken = iota
	landingWeight
	landingStart
	landingRows
)

// landingState holds UI-local state for the landing screen. Lesson values live
// in store.Settings, not here.
type landingState struct {
	cursor int
}

// sparklineWidth is how many recent sessions the charts plot.
const sparklineWidth = 20

// updateLanding handles keys on the landing screen.
func (m *Model) updateLanding(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyCtrlP:
		m.prevScreen = screenLanding
		m.screen = screenProgress
	case tea.KeyUp:
		m.landing.cursor = (m.landing.cursor + landingRows - 1) % landingRows
	case tea.KeyDown:
		m.landing.cursor = (m.landing.cursor + 1) % landingRows
	case tea.KeyLeft:
		m.cycleLandingValue(false)
	case tea.KeyRight:
		m.cycleLandingValue(true)
	case tea.KeyEnter:
		m.startLesson()
	}
	return m, nil
}

// cycleLandingValue changes the selected row's value and persists it.
func (m *Model) cycleLandingValue(forward bool) {
	switch m.landing.cursor {
	case landingToken:
		mode := engine.TokenMode(m.data.Settings.TokenMode)
		if forward {
			m.data.Settings.TokenMode = engine.NextTokenMode(mode)
		} else {
			m.data.Settings.TokenMode = engine.PrevTokenMode(mode)
		}
	case landingWeight:
		// There are only two weighting modes, so either direction toggles.
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
	case landingStart:
		return
	}
	_ = store.Save(m.data)
}

// viewLanding renders the hub screen, hiding blocks that do not fit.
func (m *Model) viewLanding() string {
	if m.profile.ID == "" {
		m.profile = engine.DefaultLayout()
	}
	var blocks []string
	if m.width >= 60 && m.height >= 20 {
		var bannerText strings.Builder
		for _, line := range banner() {
			bannerText.WriteString(m.styles.title.Render(line) + "\n")
		}
		blocks = append(blocks, strings.TrimRight(bannerText.String(), "\n"))
	}
	blocks = append(blocks, m.statsBlock())
	if m.height >= 12 {
		blocks = append(blocks, m.learningBlock())
	}
	blocks = append(blocks, m.menuBlock())
	content := padBlock(strings.Join(blocks, "\n\n"))
	if m.width <= 0 || m.height <= 0 {
		return content
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// padBlock pads every line to the width of the widest line, so lipgloss.Place
// centres the block as a unit instead of centring each line separately.
func padBlock(content string) string {
	lines := strings.Split(content, "\n")
	width := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > width {
			width = w
		}
	}
	for i, line := range lines {
		if pad := width - lipgloss.Width(line); pad > 0 {
			lines[i] = line + strings.Repeat(" ", pad)
		}
	}
	return strings.Join(lines, "\n")
}

// statsBlock renders the WPM and accuracy sparklines plus headline numbers.
func (m *Model) statsBlock() string {
	history := m.data.History
	if len(history) < 2 {
		return m.styles.footer.Render("not enough sessions yet")
	}
	recent := history
	if len(recent) > sparklineWidth {
		recent = recent[len(recent)-sparklineWidth:]
	}
	wpm := make([]float64, len(recent))
	acc := make([]float64, len(recent))
	for i, s := range recent {
		wpm[i] = s.WPM
		acc[i] = s.Accuracy * 100
	}
	h := summarize(history)
	wpmLine := fmt.Sprintf("wpm  %s   best %.0f · avg %.0f",
		m.styles.title.Render(sparkline(wpm, sparklineWidth)), h.BestWPM, h.AvgWPM)
	accLine := fmt.Sprintf("acc  %s   best %.0f%% · avg %.0f%% · %d sessions",
		m.styles.done.Render(sparkline(acc, sparklineWidth)), h.BestAcc*100, h.AvgAcc*100, h.Sessions)
	return wpmLine + "\n" + accLine
}

// learningBlock shows rows unlocked, the gate line, and the focus key.
func (m *Model) learningBlock() string {
	unlocked := m.profile.UnlockedKeys(m.data.Settings.Unlocked)
	rows := m.profile.RowsUnlocked(unlocked)
	gate := m.profile.EvaluateGate(unlocked, m.keyMap(), m.data.Settings.TargetWPM, m.data.Settings.LessonsSinceUnlock)
	var gateLine string
	if gate.Group == "" {
		gateLine = "all rows unlocked"
	} else {
		remaining := gate.Backstop - gate.LessonsSince
		if remaining < 0 {
			remaining = 0
		}
		gateLine = fmt.Sprintf("gate: %s %d/%d confident · backstop in %d",
			gate.Group, gate.Confident, gate.GroupSize, remaining)
	}
	stateLine := fmt.Sprintf("rows %d/%d · %s", rows, len(m.profile.UnlockGroups), gateLine)
	focusLine := ""
	if key, ok := engine.WeakestKey(unlocked, m.keyMap(), m.data.Settings.TargetWPM); ok {
		focusLine = fmt.Sprintf("\nfocus: %s", string(key))
	}
	return m.styles.footer.Render(stateLine + focusLine)
}

// menuBlock renders the lesson setup menu with the cursor marker.
func (m *Model) menuBlock() string {
	rows := []struct {
		label string
		value string
	}{
		{"token length", string(m.data.Settings.TokenMode)},
		{"weighting", m.data.Settings.Mode},
		{"start lesson", ""},
	}
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		marker := "  "
		text := fmt.Sprintf("%-14s", row.label)
		if row.value != "" {
			text = fmt.Sprintf("%-14s %s", row.label, row.value)
		}
		if i == m.landing.cursor {
			marker = "› "
			text = m.styles.current.Render(text)
		}
		lines = append(lines, marker+text)
	}
	return strings.Join(lines, "\n")
}
