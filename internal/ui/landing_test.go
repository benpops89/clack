package ui

import (
	"math/rand"
	"strings"
	"testing"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func landingModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	return &Model{
		data:    d,
		profile: set.Default(),
		rnd:     rand.New(rand.NewSource(1)),
		styles:  DefaultStyles(),
		width:   100,
		height:  30,
	}
}

// pressLanding drives the landing screen directly, so these tests do not depend
// on screen routing.
func pressLanding(m *Model, msg tea.KeyMsg) {
	m.updateLanding(msg)
}

func TestLandingCursorWraps(t *testing.T) {
	m := landingModel(t)
	pressLanding(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.landing.cursor != landingRows-1 {
		t.Fatalf("cursor = %d, want %d after wrap up", m.landing.cursor, landingRows-1)
	}
	pressLanding(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.landing.cursor != 0 {
		t.Fatalf("cursor = %d, want 0 after wrap down", m.landing.cursor)
	}
}

func TestLandingCyclesTokenModeAndPersists(t *testing.T) {
	m := landingModel(t)
	set := testProfiles(t)
	m.landing.cursor = landingToken
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("token mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("persisted mode = %q, want short", loaded.Settings.TokenMode)
	}
	pressLanding(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.data.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("token mode = %q, want bigrams after left", m.data.Settings.TokenMode)
	}
}

func TestLandingCyclesWeighting(t *testing.T) {
	m := landingModel(t)
	m.landing.cursor = landingWeight
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.Mode != "practice" {
		t.Fatalf("mode = %q, want practice", m.data.Settings.Mode)
	}
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.Mode != "exercise" {
		t.Fatalf("mode = %q, want exercise", m.data.Settings.Mode)
	}
}

func TestLandingEnterStartsLesson(t *testing.T) {
	m := landingModel(t)
	pressLanding(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenPractice {
		t.Fatalf("screen = %d, want practice", m.screen)
	}
	if m.runner == nil {
		t.Fatal("expected a lesson runner")
	}
}

func TestLandingViewShowsBlocks(t *testing.T) {
	m := landingModel(t)
	m.data.History = []engine.SessionStats{
		{WPM: 20, Accuracy: 0.9},
		{WPM: 25, Accuracy: 0.92},
		{WPM: 30, Accuracy: 0.95},
	}
	v := m.viewLanding()
	for _, want := range []string{"token length", "weighting", "start lesson", "wpm", "acc", "gate", "focus"} {
		if !strings.Contains(v, want) {
			t.Fatalf("landing view missing %q", want)
		}
	}
	if !strings.Contains(v, "best") || !strings.Contains(v, "avg") {
		t.Fatal("landing view missing best/avg summary")
	}
}

func TestLandingViewWithoutHistory(t *testing.T) {
	m := landingModel(t)
	if !strings.Contains(m.viewLanding(), "not enough sessions yet") {
		t.Fatal("expected placeholder with no history")
	}
}

func TestLandingHidesBannerWhenSmall(t *testing.T) {
	m := landingModel(t)
	m.width, m.height = 50, 15
	v := m.viewLanding()
	if strings.Contains(v, "████") {
		t.Fatal("banner should be hidden on small terminals")
	}
	if !strings.Contains(v, "start lesson") {
		t.Fatal("menu must always render")
	}
}

func TestPadBlockEqualisesWidths(t *testing.T) {
	got := padBlock("ab\nlonger line\nc")
	lines := strings.Split(got, "\n")
	want := lipgloss.Width(lines[0])
	if want != lipgloss.Width("longer line") {
		t.Fatalf("padded width = %d, want the widest line", want)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != want {
			t.Fatalf("line %d width %d, want %d", i, got, want)
		}
	}
}
