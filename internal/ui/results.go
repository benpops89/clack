package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbletea"
)

func (m *Model) updateResults(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEnter:
		m.startLesson()
	case tea.KeyCtrlP:
		m.prevScreen = m.screen
		m.screen = screenProgress
	case tea.KeyEsc:
		m.screen = screenPractice
	}
	return m, nil
}

func (m *Model) viewResults() string {
	r := m.result
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Lesson complete") + "\n\n")
	fmt.Fprintf(&b, "WPM:      %.0f\n", r.WPM)
	fmt.Fprintf(&b, "Accuracy: %.1f%%\n", r.Accuracy*100)
	fmt.Fprintf(&b, "Errors:   %d\n", r.Errors)
	b.WriteString("\nWorst keys:\n")
	for _, k := range m.worstKeys(3) {
		ks := m.data.Keys[k]
		fmt.Fprintf(&b, "  %s: %.0f%% errors\n", k, float64(ks.Errors)/float64(ks.Samples)*100)
	}
	if m.unlocked != 0 {
		b.WriteString("\n" + m.styles.title.Render("Unlocked: "+string(m.unlocked)) + "\n")
	}
	b.WriteString("\n" + m.styles.footer.Render("enter next lesson · ctrl+p progress · ctrl+c quit"))
	return m.styles.fillFull(b.String(), m.width, m.height)
}

// worstKeys returns the up-to-n keys with the highest error rate.
func (m *Model) worstKeys(n int) []string {
	type scored struct {
		key  string
		rate float64
	}
	var all []scored
	for k, ks := range m.data.Keys {
		if ks.Samples == 0 {
			continue
		}
		all = append(all, scored{k, float64(ks.Errors) / float64(ks.Samples)})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].rate > all[j].rate })
	out := make([]string, 0, n)
	for i := 0; i < n && i < len(all); i++ {
		out = append(out, all[i].key)
	}
	return out
}
