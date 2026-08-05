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
	"github.com/muesli/termenv"
)

func testModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	return m
}

func pressRune(t *testing.T, m *Model, b byte) {
	t.Helper()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(b)}})
}

func TestTypingCompletesLesson(t *testing.T) {
	m := testModel(t)
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	if len(m.data.History) != 1 {
		t.Fatalf("history length = %d, want 1", len(m.data.History))
	}
	total := 0
	for _, ks := range m.data.Keys {
		total += ks.Samples
	}
	if total < 12 {
		t.Fatalf("total samples = %d, want >= 12 (all lesson chars typed)", total)
	}
	if !strings.Contains(m.View(), "Lesson complete") {
		t.Fatal("expected results view after lesson")
	}
}

func TestErrorKeepsPosition(t *testing.T) {
	m := testModel(t)
	target := m.runner.Target()
	wrong := byte('z')
	if wrong == target {
		wrong = 'y'
	}
	pressRune(t, m, wrong)
	if m.runner.Target() != target {
		t.Fatal("wrong key must not advance the cursor")
	}
	if m.runner.Stats().Get(string(target)).Errors != 1 {
		t.Fatal("expected one error recorded on the target key")
	}
	if !m.runner.HadError(m.runner.Pos()) {
		t.Fatal("expected error recorded at the current position")
	}
}

func TestErrorPersistsAfterCorrection(t *testing.T) {
	m := testModel(t)
	target := m.runner.Target()
	wrong := byte('z')
	if wrong == target {
		wrong = 'y'
	}
	pressRune(t, m, wrong)  // error on the first char
	pressRune(t, m, target) // correct it, advancing past it
	v := m.renderText()
	if !strings.Contains(v, m.styles.error.Render(string(target))) {
		t.Fatal("expected corrected char to still render in error style")
	}
}

func TestViewPracticeCentered(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	v := m.viewPractice()
	lines := strings.Split(v, "\n")
	headerIdx, footerIdx := -1, -1
	for i, ln := range lines {
		if strings.Contains(ln, "target") {
			headerIdx = i
		}
		if strings.Contains(ln, "ctrl+c quit") {
			footerIdx = i
		}
	}
	if headerIdx <= 0 {
		t.Fatalf("header on line %d, want vertically centered (not at top)", headerIdx)
	}
	if footerIdx <= 0 || footerIdx >= len(lines)-1 {
		t.Fatalf("footer on line %d of %d, want interior", footerIdx, len(lines))
	}
}

func TestModeToggle(t *testing.T) {
	m := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.data.Settings.Mode != "practice" {
		t.Fatalf("mode = %q, want practice", m.data.Settings.Mode)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.data.Settings.Mode != "exercise" {
		t.Fatalf("mode = %q, want exercise", m.data.Settings.Mode)
	}
}

func TestUnlockOnConfidentStats(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	for _, c := range engine.DefaultLayout().InitialKeys() {
		d.Keys[string(c)] = engine.KeyStats{
			Key:     string(c),
			Samples: 50,
			Elapsed: 15 * time.Second,
			Speed:   40,
		}
	}
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	if m.unlocked != 'q' {
		t.Fatalf("unlocked = %q, want %q", m.unlocked, 'q')
	}
	if !strings.Contains(m.data.Settings.Unlocked, "qwfpbjluy") {
		t.Fatal("expected top-row keys persisted in unlocked settings")
	}
	if !strings.Contains(m.View(), "Unlocked") {
		t.Fatal("expected unlock toast on results view")
	}
}

func TestProgressView(t *testing.T) {
	m := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if m.screen != screenProgress {
		t.Fatal("expected progress screen")
	}
	v := m.View()
	for _, s := range []string{"Key progress", "unlocked", "locked"} {
		if !strings.Contains(v, s) {
			t.Fatalf("progress view missing %q", s)
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenPractice {
		t.Fatal("expected back to practice")
	}
}

func TestSpaceAdvancesBetweenWords(t *testing.T) {
	m := testModel(t)
	if len(m.words) < 2 {
		t.Fatal("test lesson must have at least two words")
	}
	for _, c := range m.words[0] {
		pressRune(t, m, byte(c))
	}
	if m.runner.Target() != ' ' {
		t.Fatalf("Target() = %q, want space between words", m.runner.Target())
	}
	// bubbletea delivers the space key as KeySpace, not KeyRunes.
	m.Update(tea.KeyMsg{Type: tea.KeySpace})
	if m.runner.Target() != byte(m.words[1][0]) {
		t.Fatalf("Target() = %q, want first char %q of next word", m.runner.Target(), m.words[1][0])
	}
}

func TestRenderSpacesAsDots(t *testing.T) {
	m := testModel(t)
	if !strings.Contains(m.renderText(), "·") {
		t.Fatal("expected spaces rendered as dots")
	}
}

func TestTokenModeCyclesAndPersistsImmediately(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLACK_DATA_DIR", dir)
	d := store.DefaultData()
	d.Settings.LessonLen = 12
	if err := store.Save(d); err != nil {
		t.Fatal(err)
	}
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("saved mode = %q, want short", loaded.Settings.TokenMode)
	}
}

func TestProfileStartsOnHomeRowAndUnlocksTopGroup(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	d.Settings.Unlocked = "arstgmneio"
	for _, c := range []byte("arstgmneio") {
		d.Keys[string(c)] = engine.KeyStats{Key: string(c), Samples: 100, Errors: 1, Speed: 40}
	}
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.finishLesson()
	if !strings.Contains(m.data.Settings.Unlocked, "qwfpbjluy") {
		t.Fatalf("top row was not unlocked: %q", m.data.Settings.Unlocked)
	}
}

func TestPracticeViewShowsTokenMode(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	if !strings.Contains(m.viewPractice(), "bigrams") {
		t.Fatal("practice view does not show token mode")
	}
}

func TestProgressBackReturnsToResults(t *testing.T) {
	m := testModel(t)
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if m.screen != screenProgress {
		t.Fatal("expected progress screen")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenResults {
		t.Fatalf("expected back to results, got %d", m.screen)
	}
}

func TestPracticeViewHasSolidBackground(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	m := testModel(t)
	m.width, m.height = 80, 24
	if !strings.Contains(m.viewPractice(), "\x1b[48;5;236m") {
		t.Fatal("expected solid background behind practice text")
	}
}

func TestResultsViewCoversFullTerminal(t *testing.T) {
	lipgloss.SetColorProfile(termenv.ANSI256)
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	m.width, m.height = 80, 24
	lines := strings.Split(m.View(), "\n")
	if len(lines) < 24 {
		t.Fatalf("expected at least %d lines, got %d", 24, len(lines))
	}
	for _, ln := range lines[:24] {
		if !strings.Contains(ln, "\x1b[48;5;236m") {
			t.Fatal("expected background on every screen line")
		}
	}
}
