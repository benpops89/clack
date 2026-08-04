package ui

import "github.com/charmbracelet/lipgloss"

// Styles centralizes all lipgloss styling.
type Styles struct {
	header  lipgloss.Style
	done    lipgloss.Style
	current lipgloss.Style
	error   lipgloss.Style
	rest    lipgloss.Style
	footer  lipgloss.Style
	title   lipgloss.Style
}

// DefaultStyles returns the standard palette.
func DefaultStyles() Styles {
	return Styles{
		header:  lipgloss.NewStyle().Foreground(lipgloss.Color("250")),
		done:    lipgloss.NewStyle().Foreground(lipgloss.Color("15")),
		current: lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("45")),
		error:   lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("196")),
		rest:    lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
		footer:  lipgloss.NewStyle().Foreground(lipgloss.Color("245")),
		title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45")),
	}
}
