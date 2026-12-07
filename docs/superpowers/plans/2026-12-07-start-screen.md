# Start Screen Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Replace the stats-first hub with a menu-first start screen: five actions, a settings sub-view, a board picker, one muted status line, and no charts.

**Architecture:** `screenLanding` gains a `landingView` sub-state (`viewMenu`, `viewSettings`, `viewLayouts`) rather than new `screen` constants, so `prevScreen` and every existing round-trip keep working. `landing.go` is rewritten around per-view update and render functions. The `Model` keeps the `layouts.Set` it is given so the picker can re-resolve the active profile.

**Tech Stack:** Go 1.24.2, Bubble Tea, Lipgloss. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-07-start-screen-design.md`

## Global Constraints

- Go 1.24.2; `go` is not on `PATH`: prefix every command with `mise exec -- `.
- No new dependencies. Truncation is hand-rolled; do not import `charmbracelet/x/ansi`.
- No new `screen` constants: the two new views live inside `screenLanding`.
- `internal/ui/chart.go` and `internal/ui/chart_test.go` are deleted, not parked.
- Nothing the landing screen renders may exceed the terminal width at 40, 50 or 80 columns.
- `store.Settings` is the only home for lesson values; the UI holds no copies.
- Tests use the shipped registry (`layouts.All()`), never fixtures of layouts that do not ship.

## Review Focus

Each line names an input or condition the spec implies but does not spell out, and gets a test in the task that owns the code.

1. A terminal shorter than the menu (height 8) — the menu still renders fully, nothing panics, and `lipgloss.Place` gets no negative size (Task 1).
2. A status line too long for 40 columns — it is truncated and no rendered line exceeds the width (Task 1).
3. `q` pressed during practice — types the letter instead of quitting (Task 1).
4. `enter` on the board that is already active — no save, no re-seed, no progress reset (Task 2).
5. A board with all rows unlocked — the lesson draws from all 26 letters (Task 2).

---

### Task 1: Menu shell, settings view, status line

**Files:**
- Modify: `internal/ui/app.go` (`Model` gains `now`; `New` sets it)
- Modify: `internal/ui/landing.go` (rewrite; delete `statsBlock`, `sparklineWidth`)
- Delete: `internal/ui/chart.go`, `internal/ui/chart_test.go`
- Modify: `internal/ui/landing_test.go`, `internal/ui/app_test.go`

**Interfaces:**
- Consumes: `engine.LayoutProfile.RowsUnlocked([]byte) int`, `store.Settings.TokenMode`/`Mode`, `engine.NextTokenMode`/`PrevTokenMode`, `store.Save`, `store.Data.History`.
- Produces:
  - `type landingView int` with `viewMenu`, `viewSettings`, `viewLayouts` (the last unused until Task 2)
  - `type landingState struct { view landingView; cursor int }`
  - `const (menuStart = iota; menuSettings; menuProgress; menuQuit; menuRows)`
  - `const (settingsToken = iota; settingsWeight; settingsRows)`
  - `func (m *Model) updateLanding(tea.KeyMsg) (tea.Model, tea.Cmd)` — landing-wide keys, then per-view dispatch
  - `func (m *Model) updateMenu(tea.KeyMsg) (tea.Model, tea.Cmd)`
  - `func (m *Model) updateSettings(tea.KeyMsg) (tea.Model, tea.Cmd)`
  - `func (m *Model) viewLanding() string`, `viewMenu() string`, `viewSettings() string`
  - `func (m *Model) statusLine() string`, `rowState() string`, `recency() string`
  - `func fitWidth(s string, w int) string`
  - `func (m *Model) cycleSetting(forward bool)`
  - `Model.now func() time.Time`

- [ ] **Step 1: Write the failing tests**

In `internal/ui/landing_test.go`, replace the menu tests with (keep `landingModel` and `padBlock` tests, updating the helper to set `now`):

```go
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
```

This replaces today's `TestLandingCyclesTokenModeAndPersists` and `TestLandingCyclesWeighting`, which drove `cycleLandingValue` directly; that function is renamed `cycleSetting` and the tests now drive it through the settings view.

```go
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
```

`Settings.Unlocked` no longer exists — progress lives in `Settings.Progress`, keyed by layout id.

```go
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
```

Keep `TestLandingHidesBannerWhenSmall` and `TestPadBlockEqualisesWidths`. In the `landingModel` helper, set `now: func() time.Time { return time.Now() }` and `set: testProfiles(t)` so every landing test has a registry. Replace `TestLandingViewShowsBlocks` and `TestLandingViewWithoutHistory` with:

```go
func TestLandingViewShowsMenu(t *testing.T) {
	m := landingModel(t)
	out := m.viewLanding()
	for _, want := range []string{"start lesson", "settings", "progress", "quit", "esc"} {
		if !strings.Contains(out, want) {
			t.Fatalf("menu missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "wpm") {
		t.Fatalf("charts still rendered:\n%s", out)
	}
}
```

In `internal/ui/app_test.go`, update `TestLandingInteractionWorksThroughUpdate` to use the new row constants, and add:

```go
func TestQDuringPracticeTypesQ(t *testing.T) {
	m := landingModel(t)
	m.screen = screenPractice
	m.words = []string{"q"}
	m.runner = engine.NewRunner(m.words, m.keyMap())
	_, cmd := m.updatePractice(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if cmd != nil {
		t.Fatal("q during practice returned a command; it must type")
	}
	if m.runner.Pos() != 1 {
		t.Fatalf("pos = %d, want 1: q must type, not quit", m.runner.Pos())
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `mise exec -- go test ./internal/ui -run 'TestMenu|TestSettings|TestStatusLine|TestLanding|TestQDuring' -v`
Expected: FAIL to compile — `undefined: menuRows`, `undefined: viewSettings`, `m.now` undefined, `m.statusLine` undefined.

- [ ] **Step 3: Implement the landing shell**

In `internal/ui/app.go`: add `now func() time.Time` to `Model` and set `now: time.Now` in `New`.

In `internal/ui/landing.go`, implement the state and dispatch:

```go
type landingView int

const (
	viewMenu landingView = iota
	viewSettings
	viewLayouts
)

const (
	menuStart = iota
	menuSettings
	menuProgress
	menuQuit
	menuRows
)

const (
	settingsToken = iota
	settingsWeight
	settingsRows
)

type landingState struct {
	view   landingView
	cursor int
}
```

`updateLanding` handles the landing-wide keys first — `ctrl+c` → `tea.Quit`; `q` (a `tea.KeyRunes` with `msg.Runes[0] == 'q'`) → `tea.Quit`; `ctrl+p` → `prevScreen = screenLanding`, `screen = screenProgress` — then dispatches to `updateMenu` or `updateSettings` by `m.landing.view`. `updateMenu`: up/down wrap over `menuRows`; `enter` switches on the cursor — `menuStart` → `m.startLesson()`, `menuSettings` → `m.landing.view = viewSettings; m.landing.cursor = 0`, `menuProgress` → progress screen, `menuQuit` → `tea.Quit`. `updateSettings`: up/down wrap over `settingsRows`, left/right call `cycleSetting`, `esc` and `enter` set `view = viewMenu; cursor = 0`.

`cycleSetting` is today's `cycleLandingValue` with the switch on `settingsToken`/`settingsWeight`, keeping the immediate `store.Save`.

Rendering: `viewLanding` builds the block for the current view (falling back to the menu for any view it does not know yet — `viewLayouts` arrives in Task 2) and centres it with `lipgloss.Place` only when `m.width > 0 && m.height > 0`. `viewMenu` renders, in order: banner (only when `width >= 60 && height >= 20`), blurb line `a terminal trainer for learning a keyboard layout`, the rows with a `› ` marker on the cursor row (`start lesson`, `settings`, `progress`, `quit`), then `statusLine()` only when `width >= 50 && height >= 12`, then the hint line `↑↓ move · enter select · q quit` styled `styles.footer`. The blurb renders only when `width >= 50`. `viewSettings` renders `settings`, a blank line, the two value rows read from `m.data.Settings`, then `←→ change · esc back`.

`rowState` returns `home row` for one unlocked group, `top row` for two, `all rows unlocked` when every group is unlocked (check complete first), else `fmt.Sprintf("%d of %d rows", rows, len(m.profile.UnlockGroups))`, using `m.profile.RowsUnlocked(m.unlockedKeys())`.

`recency` uses `now := time.Now; if m.now != nil { now = m.now() }`, compares calendar dates in local time with the newest `m.data.History` entry's `StartedAt`: 0 days → `today`, 1 → `yesterday`, n → `N days ago`, empty history → `no sessions yet`.

`statusLine` is `fmt.Sprintf("%s · %s · %s", m.data.Settings.LayoutID, m.rowState(), m.recency())`.

`fitWidth(s string, w int)` returns `s` unchanged when `w <= 0` or it fits; otherwise it keeps the longest prefix of runes whose width is `w-1` and appends `…`. Apply it to every plain line before styling: build the line unstyled, truncate, then style the whole line (this is why truncation must not run on styled output — it would cut escape sequences).

Delete `statsBlock`, `sparklineWidth`, and `internal/ui/chart.go` with `internal/ui/chart_test.go`.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `mise exec -- go test ./internal/ui -v`
Expected: PASS. `chart_test.go` no longer exists; no test references `sparkline` or `summary`.

- [ ] **Step 5: Run the whole suite**

Run: `mise exec -- go test ./... && mise exec -- go vet ./...`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
git add -A internal/ui
git commit -m "feat: menu-first start screen with settings view and status line"
```

---

### Task 2: Layout picker

**Files:**
- Modify: `internal/ui/app.go` (`Model` gains `set layouts.Set`; `New` stores it)
- Modify: `internal/ui/landing.go` (`menuLayout` row, `updateLayouts`, `viewLayouts`, selection)
- Modify: `internal/ui/landing_test.go`, `internal/ui/app_test.go`

**Interfaces:**
- Consumes: `layouts.Set.Get/List`, `store.SetLayout(d, id, profile) bool`, `store.Save`, `store.LayoutProgress`, `engine.LayoutProfile.RowsUnlocked`.
- Produces:
  - `Model.set layouts.Set`
  - `const (menuStart = iota; menuLayout; menuSettings; menuProgress; menuQuit; menuRows)` — `menuLayout` inserted at index 1
  - `func (m *Model) updateLayouts(tea.KeyMsg) (tea.Model, tea.Cmd)`
  - `func (m *Model) viewLayouts() string`
  - `func (m *Model) selectLayout(p engine.LayoutProfile)` — activates, saves, re-resolves

- [ ] **Step 1: Write the failing tests**

```go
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
	before := m.data.LayoutProgress()
	p, _ := set.Get("colemak-dhm-corne")
	m.selectLayout(p)
	if m.data.LayoutProgress() != before {
		t.Fatalf("active board re-seeded: %+v → %+v", before, m.data.LayoutProgress())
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
```

```go
func TestAllRowsUnlockedLessonsUseWholeAlphabet(t *testing.T) {
	set := testProfiles(t)
	m := landingModel(t)
	m.set = set
	p, _ := set.Get("colemak-dhm-corne")
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	full := ""
	for _, g := range p.UnlockGroups {
		full += g
	}
	m.data.Settings.Progress[p.ID] = store.LayoutProgress{Unlocked: full}
	m.profile = p
	if got := len(m.unlockedKeys()); got != 26 {
		t.Fatalf("unlocked = %d keys, want 26", got)
	}
	m.startLesson()
	for _, w := range m.words {
		for i := 0; i < len(w); i++ {
			if !strings.Contains(full, w[i:i+1]) {
				t.Fatalf("word %q uses %q outside the unlocked alphabet", w, w[i:i+1])
			}
		}
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `mise exec -- go test ./internal/ui -run 'TestLayout' -v`
Expected: FAIL — `undefined: viewLayouts` exists but `m.selectLayout`, `m.set`, `menuLayout` do not.

- [ ] **Step 3: Implement**

- `app.go`: add `set layouts.Set` to `Model`; `New(set layouts.Set)` stores it alongside the resolved profile.
- `landing.go`: insert `menuLayout` after `menuStart`; the menu row shows `layout` with the active board id as its value, truncated with `fitWidth`. `updateMenu` on `menuLayout` sets `view = viewLayouts; cursor = 0`.
- `viewLayouts` renders `layout`, then one line per `m.set.List()`: `* ` or two spaces, id padded, name padded, then the progress column — `not started` when `m.data.Settings.Progress[id]` is absent, else `<RowsUnlocked> of <len(UnlockGroups)> rows` computed from that board's own profile and entry — then `enter select · esc back`.
- `selectLayout(p)`: if `p.ID == m.data.Settings.LayoutID`, return without saving. Otherwise `store.SetLayout(m.data, p.ID, p)`, `_ = store.Save(m.data)`, `m.profile = p`, `m.landing.view = viewMenu`, `m.landing.cursor = 0`.
- `updateLayouts`: up/down over `len(m.set.List())`, `enter` → `selectLayout(list[cursor])`, `esc` → menu.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `mise exec -- go test ./internal/ui -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/ui
git commit -m "feat: board picker on the start screen"
```

---

### Task 3: Practice wording, footers, README

**Files:**
- Modify: `internal/ui/practice.go` (header, footer)
- Modify: `internal/ui/results.go` (footer)
- Modify: `README.md`
- Modify: `internal/ui/app_test.go`

**Interfaces:**
- Consumes: nothing new.
- Produces: no API change; strings only.

- [ ] **Step 1: Write the failing tests**

```go
func TestPracticeHeaderShowsChars(t *testing.T) {
	m := landingModel(t)
	m.screen = screenPractice
	out := m.viewPractice()
	if !strings.Contains(out, "chars") || strings.Contains(out, "target") {
		t.Fatalf("header = %q, want chars and no target", out)
	}
}

func TestFootersMentionEsc(t *testing.T) {
	m := landingModel(t)
	m.words = []string{"a"}
	m.runner = engine.NewRunner(m.words, m.keyMap())
	m.screen = screenPractice
	if !strings.Contains(m.viewPractice(), "esc") {
		t.Fatal("practice footer does not name esc")
	}
	m.result = engine.SessionStats{WPM: 30, Accuracy: 0.95}
	if !strings.Contains(m.viewResults(), "esc") {
		t.Fatal("results footer does not name esc")
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `mise exec -- go test ./internal/ui -run 'TestPracticeHeader|TestFooters' -v`
Expected: FAIL — header contains `target`, footers contain no `esc`.

- [ ] **Step 3: Implement**

- `viewPractice` header format becomes `"%s · %s · %d chars · %d wpm · %.0f%% acc"`.
- Practice footer: `ctrl+l length · Tab weighting · ctrl+p progress · esc hub · ctrl+c quit`.
- Results footer: `enter next lesson · ctrl+p progress · esc hub · ctrl+c quit`.
- `README.md`: replace the "Landing screen" section with the five rows, the `settings` and `layout` sub-views, `q`, the muted status line, and no charts. Keep the existing "Unlock requirements" text. Update the usage key list so `esc` reads "back to the hub".

- [ ] **Step 4: Run the tests to verify they pass**

Run: `mise exec -- go test ./... && mise exec -- go vet ./... && mise exec -- go build ./...`
Expected: all pass.

- [ ] **Step 5: Commit**

```bash
git add internal/ui README.md
git commit -m "fix: name esc in footers and label lesson length as chars"
```
