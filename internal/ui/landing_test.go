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
		{menuLayout, screenLanding, viewLayouts},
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

func TestQuitFromEveryLandingView(t *testing.T) {
	msgs := []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune{'q'}},
		{Type: tea.KeyCtrlC},
	}
	for _, view := range []landingView{viewMenu, viewSettings, viewLayouts} {
		for _, msg := range msgs {
			m := landingModel(t)
			m.landing.view = view
			_, cmd := pressLanding(m, msg)
			if cmd == nil {
				t.Fatalf("view %d, msg %+v: no quit command", view, msg)
			}
			if m.screen != screenLanding {
				t.Fatalf("view %d, msg %+v: screen = %d, want landing", view, msg, m.screen)
			}
		}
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

func TestRecencySpringForwardDay(t *testing.T) {
	m := landingModel(t)
	m.now = func() time.Time {
		return time.Date(2026, 3, 30, 12, 0, 0, 0, time.Local)
	}
	m.data.History = []engine.SessionStats{{
		StartedAt: time.Date(2026, 3, 29, 12, 0, 0, 0, time.Local),
	}}
	if got := m.recency(); got != "yesterday" {
		t.Fatalf("recency = %q, want %q", got, "yesterday")
	}
}

func TestLandingLinesFitWidth(t *testing.T) {
	for _, w := range []int{40, 50, 80} {
		for _, view := range []landingView{viewMenu, viewSettings, viewLayouts} {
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

func TestStatusLineHiddenBelow50Columns(t *testing.T) {
	m := landingModel(t)
	m.width, m.height = 45, 24
	if out := m.viewLanding(); strings.Contains(out, m.statusLine()) {
		t.Fatalf("status line visible at 45 cols:\n%s", out)
	}
	m.width, m.height = 60, 24
	if out := m.viewLanding(); !strings.Contains(out, m.statusLine()) {
		t.Fatalf("status line missing at 60 cols:\n%s", out)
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

func TestLayoutViewListsBoards(t *testing.T) {
	m := landingModel(t)
	m.landing.view = viewLayouts
	out := m.viewLayouts()
	for _, id := range []string{"colemak-dhm-corne", "colemak-standard", "dvorak-standard", "qwerty-standard"} {
		if !strings.Contains(out, id) {
			t.Fatalf("picker missing %q:\n%s", id, out)
		}
	}
	if !strings.Contains(out, "* colemak-dhm-corne") {
		t.Fatalf("active board not marked:\n%s", out)
	}
	if !strings.Contains(out, "not started") {
		t.Fatalf("unstarted board not labelled:\n%s", out)
	}
}

func TestLayoutPickerRowCount(t *testing.T) {
	m := landingModel(t)
	p, ok := m.set.Get("colemak-standard")
	if !ok {
		t.Fatal("colemak-standard missing")
	}
	m.data.Settings.Progress["colemak-standard"] = store.LayoutProgress{Unlocked: p.UnlockGroups[0]}
	out := m.viewLayouts()
	var row string
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "colemak-standard") {
			row = line
		}
	}
	if row == "" {
		t.Fatal("colemak-standard row missing")
	}
	if !strings.Contains(row, "1 of 3 rows") {
		t.Fatalf("colemak-standard row = %q, want %q", row, "1 of 3 rows")
	}
}

func TestLayoutSelectSwitchesPersistsAndResolves(t *testing.T) {
	set := testProfiles(t)
	m := landingModel(t)
	m.set = set
	m.landing.view = viewLayouts
	m.landing.cursor = 2 // dvorak-standard by name order
	p, ok := set.Get("dvorak-standard")
	if !ok {
		t.Fatal("dvorak-standard missing")
	}
	m.selectLayout(p)
	if m.data.Settings.LayoutID != "dvorak-standard" || m.profile.ID != "dvorak-standard" {
		t.Fatalf("layout %q profile %q", m.data.Settings.LayoutID, m.profile.ID)
	}
	if m.landing.view != viewMenu {
		t.Fatalf("view = %d, want menu", m.landing.view)
	}
	loaded, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.LayoutID != "dvorak-standard" {
		t.Fatalf("persisted layout = %q", loaded.Settings.LayoutID)
	}
	m.startLesson()
	for _, w := range m.words {
		for i := 0; i < len(w); i++ {
			if !strings.Contains("aoeuidhtns", w[i:i+1]) {
				t.Fatalf("word %q uses %q outside the new board's unlocked keys", w, w[i:i+1])
			}
		}
	}
}

func TestLayoutSelectOnActiveBoardIsNoOp(t *testing.T) {
	set := testProfiles(t)
	m := landingModel(t)
	m.set = set
	m.landing.view = viewLayouts
	before := m.data.LayoutProgress()
	p, _ := set.Get("colemak-dhm-corne")
	m.selectLayout(p)
	if m.data.LayoutProgress() != before {
		t.Fatalf("active board re-seeded: %+v → %+v", before, m.data.LayoutProgress())
	}
	if m.landing.view != viewMenu {
		t.Fatalf("view = %d, want menu", m.landing.view)
	}
}

func TestLayoutEscCancels(t *testing.T) {
	m := landingModel(t)
	m.landing.view = viewLayouts
	m.landing.cursor = 3
	pressLanding(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.landing.view != viewMenu || m.data.Settings.LayoutID != "colemak-dhm-corne" {
		t.Fatalf("view %d layout %q", m.landing.view, m.data.Settings.LayoutID)
	}
}

func TestCtrlPReturnsToSameView(t *testing.T) {
	m := landingModel(t)
	m.landing.view = viewLayouts
	pressLanding(m, tea.KeyMsg{Type: tea.KeyCtrlP})
	if m.screen != screenProgress {
		t.Fatalf("screen = %d, want progress", m.screen)
	}
	m.updateProgress(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenLanding || m.landing.view != viewLayouts {
		t.Fatalf("screen %d view %d, want landing/layouts", m.screen, m.landing.view)
	}
}

func TestLayoutPickerOpensOnActiveBoard(t *testing.T) {
	set := testProfiles(t)
	m := landingModel(t)
	m.set = set
	m.data.Settings.LayoutID = "dvorak-standard"
	m.landing.cursor = menuLayout
	pressLanding(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.landing.view != viewLayouts {
		t.Fatalf("view = %d, want picker", m.landing.view)
	}
	want := 0
	for i, p := range set.List() {
		if p.ID == "dvorak-standard" {
			want = i
		}
	}
	if m.landing.cursor != want {
		t.Fatalf("cursor = %d, want %d (the active board)", m.landing.cursor, want)
	}
	if out := m.viewLayouts(); !strings.Contains(out, "› * dvorak-standard") {
		t.Fatalf("active row not marked and selected:\n%s", out)
	}
}
