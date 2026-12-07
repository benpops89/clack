package ui

import (
	"fmt"
	"strings"
	"time"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// landingView is the sub-view shown inside the landing screen.
type landingView int

const (
	viewMenu landingView = iota
	viewSettings
	viewLayouts
)

// Menu rows.
const (
	menuStart = iota
	menuLayout
	menuSettings
	menuProgress
	menuQuit
	menuRows
)

// Settings rows.
const (
	settingsToken = iota
	settingsWeight
	settingsRows
)

// landingState holds UI-local state for the landing screen. Lesson values live
// in store.Settings, not here.
type landingState struct {
	view   landingView
	cursor int
}

// updateLanding handles keys on the landing screen. Landing-wide keys run
// first, then the current sub-view handles the rest.
func (m *Model) updateLanding(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyCtrlP:
		m.prevScreen = screenLanding
		m.screen = screenProgress
		return m, nil
	case tea.KeyRunes:
		if len(msg.Runes) > 0 && msg.Runes[0] == 'q' {
			return m, tea.Quit
		}
		return m, nil
	}
	switch m.landing.view {
	case viewSettings:
		return m.updateSettings(msg)
	case viewLayouts:
		return m.updateLayouts(msg)
	default:
		return m.updateMenu(msg)
	}
}

// updateMenu handles keys on the main menu.
func (m *Model) updateMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyUp:
		m.landing.cursor = (m.landing.cursor + menuRows - 1) % menuRows
	case tea.KeyDown:
		m.landing.cursor = (m.landing.cursor + 1) % menuRows
	case tea.KeyEnter:
		switch m.landing.cursor {
		case menuStart:
			m.startLesson()
		case menuLayout:
			m.landing.view = viewLayouts
			m.landing.cursor = m.activeLayoutIndex()
		case menuSettings:
			m.landing.view = viewSettings
			m.landing.cursor = 0
		case menuProgress:
			m.prevScreen = screenLanding
			m.screen = screenProgress
		case menuQuit:
			return m, tea.Quit
		}
	}
	return m, nil
}

// updateSettings handles keys on the settings sub-view.
func (m *Model) updateSettings(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyUp:
		m.landing.cursor = (m.landing.cursor + settingsRows - 1) % settingsRows
	case tea.KeyDown:
		m.landing.cursor = (m.landing.cursor + 1) % settingsRows
	case tea.KeyLeft:
		m.cycleSetting(false)
	case tea.KeyRight:
		m.cycleSetting(true)
	case tea.KeyEsc, tea.KeyEnter:
		m.landing.view = viewMenu
		m.landing.cursor = 0
	}
	return m, nil
}

// cycleSetting changes the selected setting's value and persists it.
func (m *Model) cycleSetting(forward bool) {
	switch m.landing.cursor {
	case settingsToken:
		mode := engine.TokenMode(m.data.Settings.TokenMode)
		if forward {
			m.data.Settings.TokenMode = engine.NextTokenMode(mode)
		} else {
			m.data.Settings.TokenMode = engine.PrevTokenMode(mode)
		}
	case settingsWeight:
		// There are only two weighting modes, so either direction toggles.
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
	default:
		return
	}
	_ = store.Save(m.data)
}

// viewLanding renders the hub screen, hiding blocks that do not fit.
func (m *Model) viewLanding() string {
	var content string
	switch m.landing.view {
	case viewSettings:
		content = m.viewSettings()
	case viewLayouts:
		content = m.viewLayouts()
	default:
		content = m.viewMenu()
	}
	content = padBlock(content)
	if m.width <= 0 || m.height <= 0 {
		return content
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// blurb is the one-line description under the wordmark. The banner is rendered
// to its width so the two edges line up.
const blurb = "a terminal trainer for learning a keyboard layout"

// viewMenu renders the main menu: banner, blurb, rows, status line, and hints.
func (m *Model) viewMenu() string {
	var blocks []string
	if m.width >= 60 && m.height >= 20 {
		var bannerText strings.Builder
		for _, line := range banner(lipgloss.Width(blurb)) {
			bannerText.WriteString(m.styles.title.Render(fitWidth(line, m.width)) + "\n")
		}
		blocks = append(blocks, strings.TrimRight(bannerText.String(), "\n"))
	}
	if m.width >= 50 {
		blocks = append(blocks, fitWidth(blurb, m.width))
	}
	blocks = append(blocks, m.menuRows())
	if m.width >= 50 && m.height >= 12 {
		blocks = append(blocks, m.styles.footer.Render(fitWidth(m.statusLine(), m.width)))
	}
	blocks = append(blocks, m.styles.footer.Render(fitWidth("↑↓ move · enter select · q quit", m.width)))
	return strings.Join(blocks, "\n\n")
}

// menuRows renders the five menu rows with the cursor marker.
func (m *Model) menuRows() string {
	rows := []struct {
		label string
		value string
	}{
		{"start lesson", ""},
		{"layout", m.data.Settings.LayoutID},
		{"settings", ""},
		{"progress", ""},
		{"quit", ""},
	}
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		marker := "  "
		if i == m.landing.cursor {
			marker = "› "
		}
		line := marker + row.label
		if row.value != "" {
			line = fmt.Sprintf("%s%-14s %s", marker, row.label, row.value)
		}
		line = fitWidth(line, m.width)
		if i == m.landing.cursor {
			line = m.styles.current.Render(line)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// viewSettings renders the settings sub-view: token length and weighting.
func (m *Model) viewSettings() string {
	var b strings.Builder
	b.WriteString(m.styles.title.Render(fitWidth("settings", m.width)))
	b.WriteString("\n\n")
	rows := []struct {
		label string
		value string
	}{
		{"token length", string(m.data.Settings.TokenMode)},
		{"weighting", m.data.Settings.Mode},
	}
	for i, row := range rows {
		marker := "  "
		if i == m.landing.cursor {
			marker = "› "
		}
		line := fitWidth(fmt.Sprintf("%s%-14s %s", marker, row.label, row.value), m.width)
		if i == m.landing.cursor {
			line = m.styles.current.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n" + m.styles.footer.Render(fitWidth("←→ change · esc back", m.width)))
	return b.String()
}

// updateLayouts handles keys on the layout picker.
func (m *Model) updateLayouts(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	list := m.set.List()
	switch msg.Type {
	case tea.KeyUp:
		m.landing.cursor = (m.landing.cursor + len(list) - 1) % len(list)
	case tea.KeyDown:
		m.landing.cursor = (m.landing.cursor + 1) % len(list)
	case tea.KeyEnter:
		if m.landing.cursor >= 0 && m.landing.cursor < len(list) {
			m.selectLayout(list[m.landing.cursor])
		}
	case tea.KeyEsc:
		m.landing.view = viewMenu
		m.landing.cursor = 0
	}
	return m, nil
}

// activeLayoutIndex returns the picker row of the active board, so the picker
// opens on the board that is in use rather than on the first row.
func (m *Model) activeLayoutIndex() int {
	for i, p := range m.set.List() {
		if p.ID == m.data.Settings.LayoutID {
			return i
		}
	}
	return 0
}

// viewLayouts renders the board picker: one row per shipped layout with the
// active board marked, followed by that board's own unlock progress.
func (m *Model) viewLayouts() string {
	var b strings.Builder
	b.WriteString(m.styles.title.Render(fitWidth("layout", m.width)))
	b.WriteString("\n\n")
	profiles := m.set.List()
	for i, p := range profiles {
		marker := "  "
		if i == m.landing.cursor {
			marker = "› "
		}
		active := "  "
		if p.ID == m.data.Settings.LayoutID {
			active = "* "
		}
		progress := "not started"
		if entry, ok := m.data.Settings.Progress[p.ID]; ok {
			rows := p.RowsUnlocked(p.UnlockedKeys(entry.Unlocked))
			progress = fmt.Sprintf("%d of %d rows", rows, len(p.UnlockGroups))
		}
		line := fmt.Sprintf("%s%s%-18s %-20s %s", marker, active, p.ID, p.Name, progress)
		line = fitWidth(line, m.width)
		if i == m.landing.cursor {
			line = m.styles.current.Render(line)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n" + m.styles.footer.Render(fitWidth("enter select · esc back", m.width)))
	return b.String()
}

// selectLayout activates a board: it persists the switch, re-resolves the
// active profile, and returns to the menu. Selecting the already-active board
// is a no-op.
func (m *Model) selectLayout(p engine.LayoutProfile) {
	m.landing.view = viewMenu
	m.landing.cursor = 0
	if p.ID == m.data.Settings.LayoutID {
		return
	}
	store.SetLayout(m.data, p.ID, p)
	_ = store.Save(m.data)
	m.profile = p
}

// statusLine combines the active layout, row state, and recency into one
// muted line.
func (m *Model) statusLine() string {
	return fmt.Sprintf("%s · %s · %s", m.data.Settings.LayoutID, m.rowState(), m.recency())
}

// rowState names how much of the board has been unlocked.
func (m *Model) rowState() string {
	rows := m.profile.RowsUnlocked(m.unlockedKeys())
	if rows >= len(m.profile.UnlockGroups) {
		return "all rows unlocked"
	}
	switch rows {
	case 1:
		return "home row"
	case 2:
		return "top row"
	}
	return fmt.Sprintf("%d of %d rows", rows, len(m.profile.UnlockGroups))
}

// recency describes when the newest session happened, in calendar days.
func (m *Model) recency() string {
	now := time.Now()
	if m.now != nil {
		now = m.now()
	}
	if len(m.data.History) == 0 {
		return "no sessions yet"
	}
	last := m.data.History[len(m.data.History)-1].StartedAt
	// Build each day's midnight in UTC from its local calendar date, so a DST
	// transition can never turn "yesterday" into 23 hours and hence "today".
	// The subtraction is then always a whole number of days.
	nowDay := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	lastDay := time.Date(last.Year(), last.Month(), last.Day(), 0, 0, 0, 0, time.UTC)
	days := int(nowDay.Sub(lastDay) / (24 * time.Hour))
	if days < 0 {
		days = 0
	}
	switch days {
	case 0:
		return "today"
	case 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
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

// fitWidth truncates a plain line so its rendered width never exceeds w,
// appending an ellipsis when it cuts. Callers must truncate before styling,
// since truncating styled output would cut escape sequences.
func fitWidth(s string, w int) string {
	if w <= 0 || lipgloss.Width(s) <= w {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		if lipgloss.Width(b.String()+string(r)) > w-1 {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimRight(b.String(), " ") + "…"
}
