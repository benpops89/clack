package main

import (
	"fmt"
	"os"

	"clack/internal/ui"

	"github.com/charmbracelet/bubbletea"
)

func main() {
	p := tea.NewProgram(ui.New(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "clack:", err)
		os.Exit(1)
	}
}
