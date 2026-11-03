# Landing Screen Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a hub landing screen that shows the clack banner, WPM/accuracy sparklines, learning state, and a lesson-setup menu, and make it the app's boot screen.

**Architecture:** One file per screen following the existing pattern. Pure chart and banner helpers live in `chart.go`/`banner.go` with no TUI state; the landing screen lives in `landing.go` with a small `landingState`. Three small engine helpers (`PrevTokenMode`, `RowsUnlocked`, `WeakestKey`) keep derived logic in the tested core. Lesson values stay in `store.Settings` — the landing screen reads and writes them directly rather than duplicating state.

**Tech Stack:** Go 1.24+, existing Bubble Tea + Lipgloss stack, `math`, `strings`, `unicode/utf8`. No new dependencies.

## Global Constraints

- Landing is the boot screen; `screenLanding` is the first `screen` constant so the zero value is landing.
- `esc` on landing does nothing; `ctrl+c` is the only quit path there.
- `enter` on landing starts a lesson with the currently persisted settings.
- `←`/`→` change the selected row's value and persist immediately via `store.Save`.
- `↑`/`↓` move the cursor and wrap at both ends.
- Sparklines show the last 20 sessions, oldest → newest; `best`/`avg` come from all stored history.
- Fewer than 2 sessions renders `not enough sessions yet`, never a partial chart.
- Identical sparkline values render mid-height blocks (no division by zero).
- Banner hidden when width < 60 or height < 20; learning state hidden when height < 12; menu always renders.
- `esc` from practice abandons the lesson (nothing is saved — the runner works on a cloned `KeyMap`).
- `esc` from results returns to landing.
- `ctrl+p` uses the existing `prevScreen` field, so progress returns to wherever it was opened.
- Existing behaviour is unchanged: `ctrl+l`, `Tab`, persistent red errors, dot spaces, 80% text width, centered practice, pacing unlock gate.
- Every task ends with `go test ./...` green and a commit.

---

## File Structure

**Create:**
- `internal/ui/chart.go` — `sparkline()`, `summarize()`, `headline`
- `internal/ui/chart_test.go`
- `internal/ui/banner.go` — block-font `banner()`
- `internal/ui/banner_test.go`
- `internal/ui/landing.go` — `landingState`, `updateLanding`, `viewLanding`, block renderers
- `internal/ui/landing_test.go`

**Modify:**
- `internal/engine/tokens.go` — add `PrevTokenMode`
- `internal/engine/tokens_test.go` — cover `PrevTokenMode`
- `internal/engine/layout.go` — add `RowsUnlocked`
- `internal/engine/layout_test.go` — cover `RowsUnlocked`
- `internal/engine/stats.go` — add `WeakestKey`
- `internal/engine/stats_test.go` — cover `WeakestKey`
- `internal/ui/app.go` — `landing` field, `screenLanding` routing, boot to landing
- `internal/ui/practice.go` — `esc` → landing
- `internal/ui/results.go` — `esc` → landing
- `internal/ui/smoke_test.go` — boot asserts landing content
- `README.md` — landing screen docs

---

### Task 1: Engine Helpers for Landing State

**Files:**
- Modify: `internal/engine/tokens.go`
- Modify: `internal/engine/tokens_test.go`
- Modify: `internal/engine/layout.go`
- Modify: `internal/engine/layout_test.go`
- Modify: `internal/engine/stats.go`
- Modify: `internal/engine/stats_test.go`

**Interfaces:**
- Consumes: `TokenMode` constants, `LayoutProfile.UnlockGroups`, `Confidence`.
- Produces:
  - `func PrevTokenMode(mode TokenMode) TokenMode`
  - `func (p LayoutProfile) RowsUnlocked(unlocked []byte) int`
  - `func WeakestKey(unlocked []byte, stats KeyMap, targetWPM float64) (byte, bool)`

- [ ] **Step 1: Write the failing tests**

Append to `internal/engine/tokens_test.go`:

```go
func TestPrevTokenMode(t *testing.T) {
	if PrevTokenMode(TokenBigrams) != TokenNormal ||
		PrevTokenMode(TokenShort) != TokenBigrams ||
		PrevTokenMode(TokenNormal) != TokenShort {
		t.Fatal("unexpected reverse token mode cycle")
	}
}

func TestPrevTokenModeInvertsNext(t *testing.T) {
	for _, mode := range []TokenMode{TokenBigrams, TokenShort, TokenNormal} {
		if got := PrevTokenMode(NextTokenMode(mode)); got != mode {
			t.Fatalf("Prev(Next(%s)) = %s, want %s", mode, got, mode)
		}
	}
}
```

Append to `internal/engine/layout_test.go`:

```go
func TestRowsUnlocked(t *testing.T) {
	p := DefaultLayout()
	if got := p.RowsUnlocked([]byte("arstgmneio")); got != 1 {
		t.Fatalf("home row rows = %d, want 1", got)
	}
	if got := p.RowsUnlocked([]byte("arstgmneioqwfpbjluy")); got != 2 {
		t.Fatalf("home+top rows = %d, want 2", got)
	}
	if got := p.RowsUnlocked([]byte("arstgmneioqwfpbjluyzxcdvkh")); got != 3 {
		t.Fatalf("all rows = %d, want 3", got)
	}
	if got := p.RowsUnlocked(nil); got != 1 {
		t.Fatalf("empty unlocked rows = %d, want 1", got)
	}
}
```

Append to `internal/engine/stats_test.go`:

```go
func TestWeakestKey(t *testing.T) {
	km := KeyMap{}
	km["a"] = &KeyStats{Key: "a", Samples: 100, Errors: 0, Speed: 40}
	km["r"] = &KeyStats{Key: "r", Samples: 100, Errors: 20, Speed: 20}
	km["s"] = &KeyStats{Key: "s", Samples: 100, Errors: 0, Speed: 38}
	key, ok := WeakestKey([]byte("ars"), km, 35)
	if !ok || key != 'r' {
		t.Fatalf("WeakestKey = %q, ok=%v, want 'r'", key, ok)
	}
	if _, ok := WeakestKey(nil, km, 35); ok {
		t.Fatal("empty unlocked set must report no weakest key")
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/engine/ -run 'TestPrevTokenMode|TestRowsUnlocked|TestWeakestKey' -v`

Expected: FAIL — `PrevTokenMode`, `RowsUnlocked`, and `WeakestKey` are undefined.

- [ ] **Step 3: Implement the three helpers**

In `internal/engine/tokens.go`, after `NextTokenMode`:

```go
// PrevTokenMode cycles backwards through the manual token-length modes.
func PrevTokenMode(mode TokenMode) TokenMode {
	switch mode {
	case TokenShort:
		return TokenBigrams
	case TokenNormal:
		return TokenShort
	default:
		return TokenNormal
	}
}
```

In `internal/engine/layout.go`, after `IsUnlocked`:

```go
// RowsUnlocked returns how many complete unlock groups are active. A profile
// always has at least one row available, so the minimum is 1.
func (p LayoutProfile) RowsUnlocked(unlocked []byte) int {
	candidate := ""
	rows := 0
	for _, group := range p.UnlockGroups {
		candidate += group
		if len(candidate) > len(unlocked) || candidate != string(unlocked[:len(candidate)]) {
			break
		}
		rows++
	}
	if rows == 0 {
		return 1
	}
	return rows
}
```

In `internal/engine/stats.go`, after `MeetsLooseFloor`:

```go
// WeakestKey returns the unlocked key with the lowest confidence, which is the
// key the exercise weighting already boosts most.
func WeakestKey(unlocked []byte, stats KeyMap, targetWPM float64) (byte, bool) {
	var weakest byte
	lowest := 0.0
	found := false
	for _, key := range unlocked {
		conf := Confidence(stats[string(key)], targetWPM)
		if !found || conf < lowest {
			lowest = conf
			weakest = key
			found = true
		}
	}
	return weakest, found
}
```

- [ ] **Step 4: Run the engine tests**

Run: `go test ./internal/engine/ -v`

Expected: PASS (all engine tests, including the new ones).

- [ ] **Step 5: Commit**

```bash
git add internal/engine
git commit -m "feat: engine helpers for landing screen state"
```

---

### Task 2: Pure Chart Maths

**Files:**
- Create: `internal/ui/chart.go`
- Create: `internal/ui/chart_test.go`

**Interfaces:**
- Consumes: `engine.SessionStats`.
- Produces:
  - `type headline struct { BestWPM, AvgWPM, BestAcc, AvgAcc float64; Sessions int }`
  - `func sparkline(values []float64, width int) string`
  - `func summarize(history []engine.SessionStats) headline`

- [ ] **Step 1: Write the failing tests**

`internal/ui/chart_test.go`:

```go
package ui

import (
	"testing"
	"unicode/utf8"

	"clack/internal/engine"
)

func TestSparklineEmpty(t *testing.T) {
	if got := sparkline(nil, 20); got != "" {
		t.Fatalf("empty input = %q, want empty", got)
	}
	if got := sparkline([]float64{1, 2}, 0); got != "" {
		t.Fatalf("zero width = %q, want empty", got)
	}
}

func TestSparklineRuneCountMatchesValues(t *testing.T) {
	got := sparkline([]float64{10, 20, 30, 40}, 20)
	if n := utf8.RuneCountInString(got); n != 4 {
		t.Fatalf("rendered %d runes (%q), want 4", n, got)
	}
}

func TestSparklineScalesToRange(t *testing.T) {
	got := []rune(sparkline([]float64{0, 100}, 20))
	blocks := []rune("▁▂▃▄▅▆▇█")
	if got[0] != blocks[0] {
		t.Fatalf("min value rendered %q, want %q", got[0], blocks[0])
	}
	if got[1] != blocks[len(blocks)-1] {
		t.Fatalf("max value rendered %q, want %q", got[1], blocks[len(blocks)-1])
	}
}

func TestSparklineIdenticalValuesDoNotPanic(t *testing.T) {
	got := sparkline([]float64{40, 40, 40}, 20)
	if n := utf8.RuneCountInString(got); n != 3 {
		t.Fatalf("rendered %d runes (%q), want 3", n, got)
	}
}

func TestSparklineKeepsNewestValues(t *testing.T) {
	got := sparkline([]float64{1, 2, 3, 100}, 2)
	if n := utf8.RuneCountInString(got); n != 2 {
		t.Fatalf("rendered %d runes (%q), want 2", n, got)
	}
	blocks := []rune("▁▂▃▄▅▆▇█")
	if []rune(got)[1] != blocks[len(blocks)-1] {
		t.Fatalf("newest value should be the maximum glyph, got %q", got)
	}
}

func TestSummarize(t *testing.T) {
	h := summarize([]engine.SessionStats{
		{WPM: 30, Accuracy: 0.9},
		{WPM: 50, Accuracy: 1.0},
		{WPM: 40, Accuracy: 0.95},
	})
	if h.Sessions != 3 {
		t.Fatalf("sessions = %d, want 3", h.Sessions)
	}
	if h.BestWPM != 50 {
		t.Fatalf("best wpm = %v, want 50", h.BestWPM)
	}
	if h.AvgWPM != 40 {
		t.Fatalf("avg wpm = %v, want 40", h.AvgWPM)
	}
	if h.BestAcc != 1.0 {
		t.Fatalf("best acc = %v, want 1.0", h.BestAcc)
	}
	if h.AvgAcc < 0.94 || h.AvgAcc > 0.96 {
		t.Fatalf("avg acc = %v, want ~0.95", h.AvgAcc)
	}
}

func TestSummarizeEmpty(t *testing.T) {
	h := summarize(nil)
	if h.Sessions != 0 || h.BestWPM != 0 || h.AvgWPM != 0 {
		t.Fatalf("empty summary = %+v, want zeroes", h)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/ -run 'TestSparkline|TestSummarize' -v`

Expected: FAIL — `sparkline` and `summarize` are undefined.

- [ ] **Step 3: Implement `chart.go`**

```go
package ui

import (
	"math"
	"strings"

	"clack/internal/engine"
)

// sparkBlocks are the eight vertical block glyphs used for sparklines.
var sparkBlocks = []rune("▁▂▃▄▅▆▇█")

// sparkline renders values as block glyphs, oldest to newest. When len(values)
// exceeds width only the newest values are drawn. Empty input or non-positive
// width renders nothing. Identical values render at mid height.
func sparkline(values []float64, width int) string {
	if len(values) == 0 || width <= 0 {
		return ""
	}
	if len(values) > width {
		values = values[len(values)-width:]
	}
	min, max := values[0], values[0]
	for _, v := range values {
		if v < min {
			min = v
		}
		if v > max {
			max = v
		}
	}
	span := max - min
	var b strings.Builder
	for _, v := range values {
		idx := len(sparkBlocks) / 2
		if span > 0 {
			idx = int(math.Round((v - min) / span * float64(len(sparkBlocks)-1)))
		}
		b.WriteRune(sparkBlocks[idx])
	}
	return b.String()
}

// headline summarises session history for the landing screen.
type headline struct {
	BestWPM  float64
	AvgWPM   float64
	BestAcc  float64
	AvgAcc   float64
	Sessions int
}

// summarize computes best and average values over the stored history.
func summarize(history []engine.SessionStats) headline {
	h := headline{Sessions: len(history)}
	if len(history) == 0 {
		return h
	}
	var wpmSum, accSum float64
	for _, s := range history {
		if s.WPM > h.BestWPM {
			h.BestWPM = s.WPM
		}
		if s.Accuracy > h.BestAcc {
			h.BestAcc = s.Accuracy
		}
		wpmSum += s.WPM
		accSum += s.Accuracy
	}
	h.AvgWPM = wpmSum / float64(len(history))
	h.AvgAcc = accSum / float64(len(history))
	return h
}
```

- [ ] **Step 4: Run the chart tests**

Run: `go test ./internal/ui/ -run 'TestSparkline|TestSummarize' -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/ui/chart.go internal/ui/chart_test.go
git commit -m "feat: sparkline and session summary helpers"
```

---

### Task 3: ASCII Banner

**Files:**
- Create: `internal/ui/banner.go`
- Create: `internal/ui/banner_test.go`

**Interfaces:**
- Produces: `func banner() []string` — five equal-width lines spelling `clack`.

A tiny block font guarantees uniform line width, unlike hand-drawn art.

- [ ] **Step 1: Write the failing test**

`internal/ui/banner_test.go`:

```go
package ui

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestBannerShape(t *testing.T) {
	lines := banner()
	if len(lines) != 5 {
		t.Fatalf("banner has %d lines, want 5", len(lines))
	}
	width := lipgloss.Width(lines[0])
	if width == 0 {
		t.Fatal("banner first line is empty")
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != width {
			t.Fatalf("line %d width %d, want %d", i, got, width)
		}
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/ui/ -run TestBannerShape -v`

Expected: FAIL — `banner` is undefined.

- [ ] **Step 3: Implement `banner.go`**

```go
package ui

import "strings"

// bannerGlyphs is a 5-row block font. Every glyph is exactly four columns wide
// so the rendered wordmark has uniform line width.
var bannerGlyphs = map[rune][]string{
	'c': {"████", "█   ", "█   ", "█   ", "████"},
	'l': {"█   ", "█   ", "█   ", "█   ", "████"},
	'a': {"████", "   █", "████", "█  █", "████"},
	'k': {"█  █", "█ █ ", "██  ", "█ █ ", "█  █"},
}

// banner renders the clack wordmark as five equal-width lines.
func banner() []string {
	const word = "clack"
	const rows = 5
	lines := make([]string, rows)
	for row := 0; row < rows; row++ {
		parts := make([]string, 0, len(word))
		for _, r := range word {
			parts = append(parts, bannerGlyphs[r][row])
		}
		lines[row] = strings.Join(parts, " ")
	}
	return lines
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/ui/ -run TestBannerShape -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/ui/banner.go internal/ui/banner_test.go
git commit -m "feat: block-font clack banner"
```

---

### Task 4: Landing Screen

**Files:**
- Create: `internal/ui/landing.go`
- Create: `internal/ui/landing_test.go`
- Modify: `internal/ui/app.go` (add `landing landingState` field only — routing comes in Task 5)

**Interfaces:**
- Consumes: `sparkline`, `summarize`, `banner`, `LayoutProfile.RowsUnlocked`, `LayoutProfile.EvaluateGate`, `WeakestKey`, `NextTokenMode`, `PrevTokenMode`, `store.Save`.
- Produces:
  - `type landingState struct { cursor int }`
  - `const landingToken, landingWeight, landingStart` and `landingRows`
  - `func (m *Model) updateLanding(msg tea.KeyMsg) (tea.Model, tea.Cmd)`
  - `func (m *Model) viewLanding() string`
  - `func (m *Model) cycleLandingValue(forward bool)`

- [ ] **Step 1: Write the failing tests**

`internal/ui/landing_test.go`:

```go
package ui

import (
	"math/rand"
	"strings"
	"testing"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
)

func landingModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	return &Model{
		data:    d,
		profile: engine.DefaultLayout(),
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
	m.landing.cursor = landingToken
	pressLanding(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("token mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load()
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/ -run 'TestLanding' -v`

Expected: FAIL — `screenLanding`, `landingState`, `landingRows`, `updateLanding`, and `viewLanding` are undefined.

- [ ] **Step 3: Implement `landing.go` and add the model field**

In `internal/ui/app.go`, make `screenLanding` the first screen constant so the
zero value is landing, and add the landing state to the model:

```go
const (
	screenLanding screen = iota
	screenPractice
	screenResults
	screenProgress
)
```

```go
	landing landingState
```

`internal/ui/landing.go`:

```go
package ui

import (
	"fmt"
	"strings"

	"clack/internal/engine"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// Landing menu rows.
const (
	landingToken = iota
	landingWeight
	landingStart
	landingRows
)

// landingState holds UI-local state for the landing screen. Lesson values live
// in store.Settings, not here.
type landingState struct {
	cursor int
}

// sparklineWidth is how many recent sessions the charts plot.
const sparklineWidth = 20

// updateLanding handles keys on the landing screen.
func (m *Model) updateLanding(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyCtrlP:
		m.prevScreen = screenLanding
		m.screen = screenProgress
	case tea.KeyUp:
		m.landing.cursor = (m.landing.cursor + landingRows - 1) % landingRows
	case tea.KeyDown:
		m.landing.cursor = (m.landing.cursor + 1) % landingRows
	case tea.KeyLeft:
		m.cycleLandingValue(false)
	case tea.KeyRight:
		m.cycleLandingValue(true)
	case tea.KeyEnter:
		m.startLesson()
	}
	return m, nil
}

// cycleLandingValue changes the selected row's value and persists it.
func (m *Model) cycleLandingValue(forward bool) {
	switch m.landing.cursor {
	case landingToken:
		mode := engine.TokenMode(m.data.Settings.TokenMode)
		if forward {
			m.data.Settings.TokenMode = engine.NextTokenMode(mode)
		} else {
			m.data.Settings.TokenMode = engine.PrevTokenMode(mode)
		}
	case landingWeight:
		// There are only two weighting modes, so either direction toggles.
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
	case landingStart:
		return
	}
	_ = store.Save(m.data)
}

// viewLanding renders the hub screen, hiding blocks that do not fit.
func (m *Model) viewLanding() string {
	if m.profile.ID == "" {
		m.profile = engine.DefaultLayout()
	}
	var blocks []string
	if m.width >= 60 && m.height >= 20 {
		var bannerText strings.Builder
		for _, line := range banner() {
			bannerText.WriteString(m.styles.title.Render(line) + "\n")
		}
		blocks = append(blocks, strings.TrimRight(bannerText.String(), "\n"))
	}
	blocks = append(blocks, m.statsBlock())
	if m.height >= 12 {
		blocks = append(blocks, m.learningBlock())
	}
	blocks = append(blocks, m.menuBlock())
	content := strings.Join(blocks, "\n\n")
	if m.width <= 0 || m.height <= 0 {
		return content
	}
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

// statsBlock renders the WPM and accuracy sparklines plus headline numbers.
func (m *Model) statsBlock() string {
	history := m.data.History
	if len(history) < 2 {
		return m.styles.footer.Render("not enough sessions yet")
	}
	recent := history
	if len(recent) > sparklineWidth {
		recent = recent[len(recent)-sparklineWidth:]
	}
	wpm := make([]float64, len(recent))
	acc := make([]float64, len(recent))
	for i, s := range recent {
		wpm[i] = s.WPM
		acc[i] = s.Accuracy * 100
	}
	h := summarize(history)
	wpmLine := fmt.Sprintf("wpm  %s   best %.0f · avg %.0f",
		m.styles.title.Render(sparkline(wpm, sparklineWidth)), h.BestWPM, h.AvgWPM)
	accLine := fmt.Sprintf("acc  %s   best %.0f%% · avg %.0f%% · %d sessions",
		m.styles.done.Render(sparkline(acc, sparklineWidth)), h.BestAcc*100, h.AvgAcc*100, h.Sessions)
	return wpmLine + "\n" + accLine
}

// learningBlock shows rows unlocked, the gate line, and the focus key.
func (m *Model) learningBlock() string {
	unlocked := m.profile.UnlockedKeys(m.data.Settings.Unlocked)
	rows := m.profile.RowsUnlocked(unlocked)
	gate := m.profile.EvaluateGate(unlocked, m.keyMap(), m.data.Settings.TargetWPM, m.data.Settings.LessonsSinceUnlock)
	var gateLine string
	if gate.Group == "" {
		gateLine = "all rows unlocked"
	} else {
		remaining := gate.Backstop - gate.LessonsSince
		if remaining < 0 {
			remaining = 0
		}
		gateLine = fmt.Sprintf("gate: %s %d/%d confident · backstop in %d",
			gate.Group, gate.Confident, gate.GroupSize, remaining)
	}
	stateLine := fmt.Sprintf("rows %d/%d · %s", rows, len(m.profile.UnlockGroups), gateLine)
	focusLine := ""
	if key, ok := engine.WeakestKey(unlocked, m.keyMap(), m.data.Settings.TargetWPM); ok {
		focusLine = fmt.Sprintf("\nfocus: %s", string(key))
	}
	return m.styles.footer.Render(stateLine + focusLine)
}

// menuBlock renders the lesson setup menu with the cursor marker.
func (m *Model) menuBlock() string {
	rows := []struct {
		label string
		value string
	}{
		{"token length", string(m.data.Settings.TokenMode)},
		{"weighting", m.data.Settings.Mode},
		{"start lesson", ""},
	}
	lines := make([]string, 0, len(rows))
	for i, row := range rows {
		marker := "  "
		text := row.label
		if row.value != "" {
			text = fmt.Sprintf("%-14s %s", row.label, row.value)
		}
		if i == m.landing.cursor {
			marker = "› "
			text = m.styles.current.Render(text)
		}
		lines = append(lines, marker+text)
	}
	return strings.Join(lines, "\n")
}
```

- [ ] **Step 4: Run the landing tests**

Run: `go test ./internal/ui/ -run 'TestLanding' -v`

Expected: PASS. These tests reach the landing screen directly, so this task is verifiable before routing exists.

- [ ] **Step 5: Commit**

```bash
git add internal/ui/landing.go internal/ui/landing_test.go internal/ui/app.go
git commit -m "feat: landing screen with charts, learning state, and menu"
```

---

### Task 5: Routing and Hub Flow

**Files:**
- Modify: `internal/ui/app.go` (routing, boot screen)
- Modify: `internal/ui/practice.go` (`esc` → landing)
- Modify: `internal/ui/results.go` (`esc` → landing)
- Modify: `internal/ui/app_test.go` (navigation tests)
- Modify: `internal/ui/smoke_test.go` (boot asserts landing)

**Interfaces:**
- Consumes: `screenLanding`, `updateLanding`, `viewLanding`, `landingState`.
- Produces: boot to landing; `esc` from practice and results returns to landing.

- [ ] **Step 1: Write the failing tests**

Add to `internal/ui/app_test.go`:

```go
func TestEscFromPracticeReturnsToLanding(t *testing.T) {
	m := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenLanding {
		t.Fatalf("screen = %d, want landing", m.screen)
	}
}

func TestEscFromResultsReturnsToLanding(t *testing.T) {
	m := testModel(t)
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenLanding {
		t.Fatalf("screen = %d, want landing", m.screen)
	}
}

func TestLandingInteractionWorksThroughUpdate(t *testing.T) {
	m := landingModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.landing.cursor != landingWeight {
		t.Fatalf("cursor = %d, want %d", m.landing.cursor, landingWeight)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.screen != screenPractice {
		t.Fatalf("screen = %d, want practice", m.screen)
	}
}
```

Replace the body of `TestBootRendersPractice` in `internal/ui/smoke_test.go` with:

```go
func TestBootRendersLanding(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	tm := teatest.NewTestModel(t, New(), teatest.WithInitialTermSize(120, 30))
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("token length")) && bytes.Contains(b, []byte("start lesson"))
	}, teatest.WithDuration(3*time.Second))
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/ui/ -v`

Expected: FAIL — `esc` does nothing in practice/results, `screenLanding` is not routed, and boot starts a lesson instead of showing landing.

- [ ] **Step 3: Implement routing and flow**

In `internal/ui/app.go`, `screenLanding` already exists from Task 4. Change
`Init` so boot does not start a lesson:

```go
func (m *Model) Init() tea.Cmd {
	m.screen = screenLanding
	return tea.HideCursor
}
```

Add the landing case to `Update`:

```go
		case screenLanding:
			return m.updateLanding(msg)
```

Add the landing case to `View`:

```go
	case screenLanding:
		return m.viewLanding()
```

In `internal/ui/practice.go`, add to the `updatePractice` switch:

```go
	case tea.KeyEsc:
		m.screen = screenLanding
		return m, nil
```

In `internal/ui/results.go`, change the `esc` case:

```go
	case tea.KeyEsc:
		m.screen = screenLanding
```

- [ ] **Step 4: Run the full UI suite**

Run: `go test ./internal/ui/ -v`

Expected: PASS, including landing interaction tests, navigation tests, and the updated boot smoke test.

- [ ] **Step 5: Commit**

```bash
git add internal/ui
git commit -m "feat: boot to landing screen and hub navigation"
```

---

### Task 6: Documentation and Full Verification

**Files:**
- Modify: `README.md`
- Verify: all packages, build, vet, manual smoke run

**Interfaces:**
- Consumes: completed landing screen.
- Produces: user-facing documentation and a verified build.

- [ ] **Step 1: Update the README**

Add a "Landing screen" section after the Usage key list, and update the key list to include landing keys:

```markdown
## Landing screen

clack opens on a hub showing the banner, WPM and accuracy sparklines for your
last 20 sessions, your learning state (rows unlocked, gate progress, focus key),
and a lesson-setup menu.

- `↑`/`↓` — move between menu rows
- `←`/`→` — change token length or weighting (saved immediately)
- `enter` — start a lesson
- `ctrl+p` — key progress
- `ctrl+c` — quit

`esc` from practice abandons the current lesson without saving; `esc` from the
results screen returns to the landing screen.
```

- [ ] **Step 2: Format and vet**

```bash
gofmt -w internal/engine internal/store internal/ui cmd/clack
go vet ./...
```

Expected: no diagnostics.

- [ ] **Step 3: Run the full suite and build**

```bash
go test ./... -count=1
go build ./...
```

Expected: all tests pass, binary builds.

- [ ] **Step 4: Manual smoke check**

```bash
CLACK_DATA_DIR="$(mktemp -d)" go run ./cmd/clack
```

Verify:

- the app opens on the landing screen with the banner and menu
- `←`/`→` cycle token length and weighting, and the values survive a restart
- `enter` starts a lesson; `esc` returns to landing without saving
- finishing a lesson shows results; `esc` returns to landing
- with history present, both sparklines render and best/avg appear
- shrinking the terminal hides the banner, then the learning block, while the menu stays visible

- [ ] **Step 5: Commit**

```bash
git add README.md
git commit -m "docs: document landing screen and hub navigation"
```

---

## Self-Review

- **Spec coverage:** architecture (Tasks 1–5), chart block (Task 2, rendered in Tasks 4), banner (Task 3), learning state (Task 1 helpers + Task 4), menu and persistence (Task 4), navigation and hub flow (Task 5), small-terminal rules (Task 4 view guards + tests), edge cases (sparkline tests, no-history test), docs (Task 6).
- **No placeholders:** every step carries runnable code or an exact command.
- **Type consistency:** `sparkline`, `summarize`, `headline`, `banner`, `landingState`, `landingRows`, `RowsUnlocked`, `WeakestKey`, `PrevTokenMode` are defined once and referenced with matching signatures downstream.
- **Deferred:** multi-user storage, custom layouts, automatic difficulty progression — none are referenced by the implementation tasks.
