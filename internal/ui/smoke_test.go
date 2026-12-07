package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
)

func TestBootRendersLanding(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	tm := teatest.NewTestModel(t, New(testProfiles(t)), teatest.WithInitialTermSize(120, 30))
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("token length")) && bytes.Contains(b, []byte("start lesson"))
	}, teatest.WithDuration(3*time.Second))
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
}
