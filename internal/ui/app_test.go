package ui

import (
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clack/internal/engine"
	"clack/internal/layouts"
	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func testProfiles(t *testing.T) layouts.Set {
	t.Helper()
	set, err := layouts.All()
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func testModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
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
		if strings.Contains(ln, "chars") {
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
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	for _, c := range set.Default().InitialKeys() {
		d.Keys[string(c)] = engine.KeyStats{
			Key:     string(c),
			Samples: 50,
			Elapsed: 15 * time.Second,
			Speed:   40,
		}
	}
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	if m.unlockedGroup != "qwfpbjluy" {
		t.Fatalf("unlockedGroup = %q, want top row", m.unlockedGroup)
	}
	if !strings.Contains(m.data.LayoutProgress().Unlocked, "qwfpbjluy") {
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
	set := testProfiles(t)
	d := store.DefaultData(set.Default())
	d.Settings.LessonLen = 12
	if err := store.Save(d); err != nil {
		t.Fatal(err)
	}
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("saved mode = %q, want short", loaded.Settings.TokenMode)
	}
}

func TestProfileStartsOnHomeRowAndUnlocksTopGroup(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	d.SetLayoutProgress(store.LayoutProgress{Unlocked: "arstgmneio"})
	for _, c := range []byte("arstgmneio") {
		d.Keys[string(c)] = engine.KeyStats{Key: string(c), Samples: 100, Errors: 1, Speed: 40}
	}
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.finishLesson()
	if !strings.Contains(m.data.LayoutProgress().Unlocked, "qwfpbjluy") {
		t.Fatalf("top row was not unlocked: %q", m.data.LayoutProgress().Unlocked)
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

func TestRenderTextConstrainedWidth(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 300
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.width = 120
	maxWidth := 120 * 4 / 5 // 80%
	for _, line := range strings.Split(m.renderText(), "\n") {
		if line == "" {
			continue
		}
		if w := lipgloss.Width(line); w > maxWidth {
			t.Fatalf("line width %d exceeds 80%% of terminal (%d): %q", w, maxWidth, line)
		}
	}
}

func TestFinishLessonIncrementsLessonsSinceUnlock(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.finishLesson()
	if m.data.LayoutProgress().LessonsSinceUnlock != 1 {
		t.Fatalf("lessons since unlock = %d, want 1", m.data.LayoutProgress().LessonsSinceUnlock)
	}
}

func TestFinishLessonResetsCounterOnUnlock(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	set := testProfiles(t)
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	p := d.LayoutProgress()
	p.LessonsSinceUnlock = 7
	d.SetLayoutProgress(p)
	for _, c := range []byte("arstgmneio") {
		d.Keys[string(c)] = engine.KeyStats{Key: string(c), Samples: 100, Errors: 0, Speed: 40}
	}
	m := &Model{data: d, profile: set.Default(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.finishLesson()
	if m.data.LayoutProgress().Unlocked != "arstgmneioqwfpbjluy" {
		t.Fatalf("unlocked = %q, want home+top", m.data.LayoutProgress().Unlocked)
	}
	if m.data.LayoutProgress().LessonsSinceUnlock != 0 {
		t.Fatalf("counter = %d, want 0 after unlock", m.data.LayoutProgress().LessonsSinceUnlock)
	}
	if m.unlockedGroup != "qwfpbjluy" {
		t.Fatalf("unlockedGroup = %q, want top row", m.unlockedGroup)
	}
}

func TestProgressViewShowsGateStatus(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 100, 40
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	v := m.View()
	for _, want := range []string{"gate", "confident", "backstop"} {
		if !strings.Contains(v, want) {
			t.Fatalf("progress view missing %q:\n%s", want, v)
		}
	}
}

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
	m.screen = screenLanding
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m.Update(tea.KeyMsg{Type: tea.KeyDown})
	if m.landing.cursor != menuSettings {
		t.Fatalf("cursor = %d, want %d", m.landing.cursor, menuSettings)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if m.landing.view != viewSettings || m.landing.cursor != 0 {
		t.Fatalf("view %d cursor %d, want settings/0", m.landing.view, m.landing.cursor)
	}
}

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

func TestNewHonoursPersistedLayout(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	p, err := store.Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":3,"keys":{},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"dvorak-standard","token_mode":"bigrams","progress":{"dvorak-standard":{"unlocked":"aoeuidhtns","lessons_since_unlock":0}}},"history":[]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	m := New(testProfiles(t)).(*Model)
	if m.profile.ID != "dvorak-standard" {
		t.Fatalf("profile = %q, want dvorak-standard", m.profile.ID)
	}
	if got := string(m.unlockedKeys()); got != "aoeuidhtns" {
		t.Fatalf("unlocked = %q, want aoeuidhtns", got)
	}
	m.startLesson()
	for _, w := range m.words {
		for i := 0; i < len(w); i++ {
			if !strings.Contains("aoeuidhtns", w[i:i+1]) {
				t.Fatalf("word %q uses locked letter %q", w, w[i:i+1])
			}
		}
	}
}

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

func TestPracticeHeaderShowsChars(t *testing.T) {
	m := landingModel(t)
	m.words = []string{"a"}
	m.runner = engine.NewRunner(m.words, m.keyMap())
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
