package ui

import "github.com/charmbracelet/lipgloss"

// backgroundColor fills the area behind rendered text so it stays readable on
// terminals with transparent backgrounds.
const backgroundColor = "236"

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

// DefaultStyles returns the standard palette. Every style carries the solid
// background color so nested styled segments keep it after inner resets.
func DefaultStyles() Styles {
	bg := lipgloss.Color(backgroundColor)
	return Styles{
		header:  lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Background(bg),
		done:    lipgloss.NewStyle().Foreground(lipgloss.Color("15")).Background(bg),
		current: lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("45")).Background(bg),
		error:   lipgloss.NewStyle().Bold(true).Underline(true).Foreground(lipgloss.Color("196")).Background(bg),
		rest:    lipgloss.NewStyle().Foreground(lipgloss.Color("250")).Background(bg),
		footer:  lipgloss.NewStyle().Foreground(lipgloss.Color("245")).Background(bg),
		title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45")).Background(bg),
	}
}

// fillFull wraps content so the entire terminal grid, including padding, has a
// solid background. Width pads each line, Height pads below the content.
func (s Styles) fillFull(content string, width, height int) string {
	style := lipgloss.NewStyle().Background(lipgloss.Color(backgroundColor))
	if width > 0 {
		style = style.Width(width)
	}
	if height > 0 {
		style = style.Height(height)
	}
	return style.Render(content)
}
