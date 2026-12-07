package main

import (
	"fmt"
	"os"

	"clack/internal/layouts"
	"clack/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	set, err := layouts.All()
	if err != nil {
		fmt.Fprintln(os.Stderr, "clack:", err)
		os.Exit(1)
	}
	p := tea.NewProgram(ui.New(set), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "clack:", err)
		os.Exit(1)
	}
}
