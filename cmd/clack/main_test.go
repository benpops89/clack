package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clack/internal/layouts"
	"clack/internal/store"

	tea "github.com/charmbracelet/bubbletea"
)

func TestListLayouts(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	started := false
	err := run([]string{"--list-layouts"}, &out, &errOut, func(tea.Model) error { started = true; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started {
		t.Fatal("started the UI for --list-layouts")
	}
	for _, id := range []string{"colemak-dhm-corne", "qwerty-standard", "colemak-standard", "dvorak-standard"} {
		if !strings.Contains(out.String(), id) {
			t.Fatalf("output missing %s:\n%s", id, out.String())
		}
	}
	if !strings.Contains(out.String(), "* colemak-dhm-corne") {
		t.Fatalf("default not marked:\n%s", out.String())
	}
}

func TestLayoutFlagSwitchesAndPersists(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	var started tea.Model
	err := run([]string{"--layout", "dvorak-standard"}, &out, &errOut, func(m tea.Model) error { started = m; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started == nil {
		t.Fatal("did not start the UI")
	}
	set, err := layouts.All()
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings.LayoutID != "dvorak-standard" {
		t.Fatalf("layout = %q, want dvorak-standard", d.Settings.LayoutID)
	}
	if got := d.LayoutProgress().Unlocked; got != "aoeuidhtns" {
		t.Fatalf("unlocked = %q, want aoeuidhtns", got)
	}
}

func TestUnknownLayoutFlagFails(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	started := false
	err := run([]string{"--layout", "nope"}, &out, &errOut, func(tea.Model) error { started = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want an error naming nope", err)
	}
	if started {
		t.Fatal("started the UI after a failed layout switch")
	}
}

func TestHelpExitsZero(t *testing.T) {
	var out, errOut bytes.Buffer
	started := false
	err := run([]string{"--help"}, &out, &errOut, func(tea.Model) error { started = true; return nil })
	if err != nil {
		t.Fatalf("--help returned err = %v, want nil", err)
	}
	if started {
		t.Fatal("--help started the UI")
	}
	if !strings.Contains(errOut.String(), "Usage") {
		t.Fatalf("--help printed no usage:\n%s", errOut.String())
	}
}

func TestNoArgsStartsUI(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	started := 0
	err := run(nil, io.Discard, io.Discard, func(tea.Model) error { started++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("started %d times, want 1", started)
	}
}

func TestListLayoutsWithoutDataDir(t *testing.T) { // Review Focus 5
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("CLACK_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	if err := run([]string{"--list-layouts"}, &out, &errOut, func(tea.Model) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("listing created the data dir")
	}
}

func TestLayoutFlagCreatesDataDir(t *testing.T) { // Review Focus 5
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("CLACK_DATA_DIR", dir)
	if err := run([]string{"--layout", "qwerty-standard"}, io.Discard, io.Discard, func(tea.Model) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "stats.json")); err != nil {
		t.Fatalf("expected stats.json: %v", err)
	}
}
