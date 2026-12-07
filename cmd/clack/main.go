package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"clack/internal/layouts"
	"clack/internal/store"
	"clack/internal/ui"

	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr, startTUI); err != nil {
		fmt.Fprintln(os.Stderr, "clack:", err)
		os.Exit(1)
	}
}

// startTUI runs the given model full screen.
func startTUI(m tea.Model) error {
	p := tea.NewProgram(m, tea.WithAltScreen())
	_, err := p.Run()
	return err
}

// run parses the command line, then lists the layouts, switches the active
// layout, or starts the TUI on the persisted one.
func run(args []string, out, errOut io.Writer, start func(tea.Model) error) error {
	fs := flag.NewFlagSet("clack", flag.ContinueOnError)
	fs.SetOutput(errOut)
	layoutID := fs.String("layout", "", "switch to the layout with this id")
	list := fs.Bool("list-layouts", false, "list the available layouts and exit")
	if err := fs.Parse(args); err != nil {
		// -h/--help prints usage and reports ErrHelp; that is success.
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	set, err := layouts.All()
	if err != nil {
		return err
	}

	if *list {
		for _, p := range set.List() {
			mark := "  "
			if p.ID == set.Default().ID {
				mark = "* "
			}
			fmt.Fprintf(out, "%s%s\t%s\n", mark, p.ID, p.Name)
		}
		return nil
	}

	if *layoutID != "" {
		profile, ok := set.Get(*layoutID)
		if !ok {
			return fmt.Errorf("%q is not a known layout; available: %s", *layoutID, strings.Join(layoutIDs(set), ", "))
		}
		d, err := store.Load(set.Default(), set.Get)
		if err != nil {
			return err
		}
		store.SetLayout(d, profile.ID, profile)
		if err := store.Save(d); err != nil {
			return err
		}
	}

	return start(ui.New(set))
}

// layoutIDs returns every known layout id in sorted order.
func layoutIDs(set layouts.Set) []string {
	list := set.List()
	ids := make([]string, len(list))
	for i, p := range list {
		ids[i] = p.ID
	}
	sort.Strings(ids)
	return ids
}
