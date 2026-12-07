package ui

import (
	"math/rand"
	"strings"
	"testing"
	"time"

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
		set:     set,
		rnd:     rand.New(rand.NewSource(1)),
		styles:  DefaultStyles(),
		width:   100,
		height:  30,
		now:     time.Now,
	}
}

// pressLanding drives the landing screen directly, so these tests do not depend
// on screen routing.
func pressLanding(m *Model, msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.updateLanding(msg)
}

func TestMenuCursorWraps(t *testing.T) {
	m := landingModel(t)
	pressLanding(m, tea.KeyMsg{Type: tea.KeyUp})
	if m.landing.cursor != menuRows-1 {
		t.Fatalf("cursor = %d, want %d", m.landing.cursor, menuRows-1)
	}
	pressLanding(m, tea.KeyMsg{Type: tea.KeyDown})
	if m.landing.cursor != 0 {
		t.Fatalf("cursor = %d, want 0", m.landing.cursor)
	}
}

func TestMenuEnterRoutes(t *testing.T) {
	cases := []struct {
		row    int
		screen screen
		view   landingView
	}{
		{menuStart, screenPractice, viewMenu},
		{menuSettings, screenLanding, viewSettings},
		{menuProgress, screenProgress, viewMenu},
	}
	for _, c := range cases {
		m := landingModel(t)
		m.landing.cursor = c.row
		pressLanding(m, tea.KeyMsg{Type: tea.KeyEnter})
		if m.screen != c.screen || m.landing.view != c.view {
			t.Fatalf("row %d → screen %d view %d, want %d/%d", c.row, m.screen, m.landing.view, c.screen, c.view)
		}
	}
}

func TestMenuQuitRowQuits(t *testing.T) {
	m := landingModel(t)
	m.landing.cursor = menuQuit
	if _, cmd := pressLanding(m, tea.KeyMsg{Type: tea.KeyEnter}); cmd == nil {
		t.Fatal("quit row returned no command")
	}
}

func TestSettingsCyclesAndPersists(t *testing.T) {
	m := landingModel(t)
	m.set = testProfiles(t)
	m.landing.view = viewSettings
	m.landing.cursor = settingsToken
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("token mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load(m.set.Default(), m.set.Get)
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
	m.landing.cursor = settingsWeight
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.Mode != "practice" {
		t.Fatalf("mode = %q, want practice", m.data.Settings.Mode)
	}
}

func TestEscFromSettingsReturnsToMenu(t *testing.T) {
	m := landingModel(t)
	m.landing.view = viewSettings
	m.landing.cursor = settingsWeight
	pressLanding(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.landing.view != viewMenu || m.landing.cursor != 0 {
		t.Fatalf("view %d cursor %d, want menu/0", m.landing.view, m.landing.cursor)
	}
}

func TestStatusLineRowStates(t *testing.T) {
	cases := []struct{ unlocked, want string }{
		{"arstgmneio", "home row"},
		{"arstgmneioqwfpbjluy", "top row"},
		{"arstgmneioqwfpbjluyzxcdvkh", "all rows unlocked"},
	}
	for _, c := range cases {
		m := landingModel(t)
		m.data.Settings.Progress[m.data.Settings.LayoutID] = store.LayoutProgress{Unlocked: c.unlocked}
		if got := m.statusLine(); !strings.Contains(got, c.want) {
			t.Fatalf("status = %q, want containing %q", got, c.want)
		}
	}
}

func TestStatusLineRecency(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.Local)
	cases := []struct {
		sessions int
		last     time.Time
		want     string
	}{
		{0, time.Time{}, "no sessions yet"},
		{1, now.Add(-2 * time.Hour), "today"},
		{2, now.Add(-26 * time.Hour), "yesterday"},
		{3, now.Add(-72 * time.Hour), "3 days ago"},
	}
	for _, c := range cases {
		m := landingModel(t)
		m.now = func() time.Time { return now }
		m.data.History = nil
		if c.sessions > 0 {
			m.data.History = []engine.SessionStats{{StartedAt: c.last}}
		}
		if got := m.statusLine(); !strings.Contains(got, c.want) {
			t.Fatalf("status = %q, want containing %q", got, c.want)
		}
	}
}

func TestLandingLinesFitWidth(t *testing.T) {
	for _, w := range []int{40, 50, 80} {
		for _, view := range []landingView{viewMenu, viewSettings} {
			m := landingModel(t)
			m.set = testProfiles(t)
			m.width, m.height = w, 24
			m.landing.view = view
			for _, line := range strings.Split(m.viewLanding(), "\n") {
				if lipgloss.Width(line) > w {
					t.Fatalf("%d cols, view %d: line wider than %d: %q", w, view, w, line)
				}
			}
		}
	}
}

func TestLandingFitsHeightEight(t *testing.T) {
	m := landingModel(t)
	m.width, m.height = 80, 8
	out := m.viewLanding()
	for _, want := range []string{"start lesson", "settings", "progress", "quit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("height 8 lost the %q row", want)
		}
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

func TestLandingViewShowsMenu(t *testing.T) {
	m := landingModel(t)
	out := m.viewLanding()
	for _, want := range []string{"start lesson", "settings", "progress", "quit", "↑↓ move", "q quit"} {
		if !strings.Contains(out, want) {
			t.Fatalf("menu missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "wpm") {
		t.Fatalf("charts still rendered:\n%s", out)
	}
	if strings.Contains(out, "esc") {
		t.Fatalf("menu advertises esc, which does nothing on the menu:\n%s", out)
	}
}
