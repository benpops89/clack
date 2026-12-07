package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"clack/internal/engine"
)

func testProfiles() (engine.LayoutProfile, engine.LayoutProfile, ProfileLookup) {
	corne := engine.LayoutProfile{
		ID: "corne", Name: "Corne",
		Rows:         []engine.LayoutRow{{Left: "qwfpb", Right: "jluy"}, {Left: "arstg", Right: "mneio"}, {Left: "zxcdv", Right: "kh"}},
		Initial:      "arstgmneio",
		UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
	}
	dvorak := engine.LayoutProfile{
		ID: "dvorak", Name: "Dvorak",
		Rows:         []engine.LayoutRow{{Left: "pyfgc", Right: "rl"}, {Left: "aoeui", Right: "dhtns"}, {Left: "qjkxb", Right: "mwvz"}},
		Initial:      "aoeuidhtns",
		UnlockGroups: []string{"aoeuidhtns", "pyfgcrl", "qjkxbmwvz"},
	}
	lookup := func(id string) (engine.LayoutProfile, bool) {
		switch id {
		case corne.ID:
			return corne, true
		case dvorak.ID:
			return dvorak, true
		}
		return engine.LayoutProfile{}, false
	}
	return corne, dvorak, lookup
}

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	d := DefaultData(corne)
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 10}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if got.Keys["e"].Samples != 10 {
		t.Fatalf("loaded e samples = %d, want 10", got.Keys["e"].Samples)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Keys) != 0 {
		t.Fatal("expected empty keys map")
	}
	if d.Settings.TargetWPM != engine.TargetWPM {
		t.Fatalf("target wpm = %v, want %v", d.Settings.TargetWPM, engine.TargetWPM)
	}
	if d.Settings.Mode != "exercise" {
		t.Fatalf("mode = %q, want exercise", d.Settings.Mode)
	}
	if d.Settings.LessonLen != engine.DefaultLessonLen {
		t.Fatalf("lesson len = %d, want %d", d.Settings.LessonLen, engine.DefaultLessonLen)
	}
	if d.Version != 3 {
		t.Fatalf("version = %d, want 3", d.Version)
	}
	if got := d.LayoutProgress().Unlocked; got != "arstgmneio" {
		t.Fatalf("unlocked = %q, want arstgmneio", got)
	}
}

func TestLoadCorruptBacksUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLACK_DATA_DIR", dir)
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Keys) != 0 {
		t.Fatal("expected fresh data after corrupt file")
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatalf("expected corrupt file backed up: %v", err)
	}
	if d.Version != 3 {
		t.Fatalf("version = %d, want 3", d.Version)
	}
	if got := d.LayoutProgress().Unlocked; got != "arstgmneio" {
		t.Fatalf("unlocked = %q, want arstgmneio", got)
	}
}

func TestMergeLessonBoundsHistory(t *testing.T) {
	corne, _, _ := testProfiles()
	d := DefaultData(corne)
	ks := engine.KeyMap{}
	ks.Get("e").Samples = 3
	for i := 0; i < 60; i++ {
		MergeLesson(d, ks, engine.SessionStats{Chars: i})
	}
	if len(d.History) != MaxHistory {
		t.Fatalf("history length = %d, want %d", len(d.History), MaxHistory)
	}
	if d.Keys["e"].Samples != 3 {
		t.Fatalf("keys merged: e samples = %d, want 3", d.Keys["e"].Samples)
	}
}

func TestDefaultDataUsesDefaultProfile(t *testing.T) {
	corne, _, _ := testProfiles()
	d := DefaultData(corne)
	if d.Settings.LayoutID != "corne" {
		t.Fatalf("layout = %q", d.Settings.LayoutID)
	}
	if d.LayoutProgress().Unlocked != "arstgmneio" {
		t.Fatalf("unlocked = %q", d.LayoutProgress().Unlocked)
	}
	if d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("token mode = %q", d.Settings.TokenMode)
	}
}

func TestLoadMigratesOldSettings(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":1,"keys":{"e":{"Key":"e","Samples":12}},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"","token_mode":"","unlocked":"eniarlt"},"history":[]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.LayoutID != "corne" || got.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("settings were not migrated: %+v", got.Settings)
	}
	if got.LayoutProgress().Unlocked != "arstgmneio" {
		t.Fatalf("old unlock was not reset: %q", got.LayoutProgress().Unlocked)
	}
	if got.Keys["e"].Samples != 12 {
		t.Fatal("compatible key stats were lost")
	}
}

func TestInvalidTokenModeNormalizesToBigrams(t *testing.T) {
	corne, _, lookup := testProfiles()
	d := DefaultData(corne)
	d.Settings.TokenMode = "invalid"
	if !Normalize(d, corne, lookup) || d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("invalid mode was not normalized: %+v", d.Settings)
	}
}

func TestLessonsSinceUnlockPersists(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	d := DefaultData(corne)
	p := d.LayoutProgress()
	p.LessonsSinceUnlock = 4
	d.SetLayoutProgress(p)
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if got.LayoutProgress().LessonsSinceUnlock != 4 {
		t.Fatalf("lessons since unlock = %d, want 4", got.LayoutProgress().LessonsSinceUnlock)
	}
}

func TestMigrateV2Progress(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":2,"keys":{"e":{"Key":"e","Samples":12}},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"corne","token_mode":"bigrams","unlocked":"arstgmneioqwfpbjluy","lessons_since_unlock":4},"history":[{"WPM":40,"Accuracy":0.97}]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if d.Version != 3 {
		t.Fatalf("version = %d, want 3", d.Version)
	}
	if d.Keys["e"].Samples != 12 {
		t.Fatalf("keys e samples = %d, want 12", d.Keys["e"].Samples)
	}
	if len(d.History) != 1 {
		t.Fatalf("history length = %d, want 1", len(d.History))
	}
	want := LayoutProgress{Unlocked: "arstgmneioqwfpbjluy", LessonsSinceUnlock: 4}
	if d.LayoutProgress() != want {
		t.Fatalf("LayoutProgress() = %+v, want %+v", d.LayoutProgress(), want)
	}
	after, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("Load must not write to disk")
	}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatal(err)
	}
	settings := m["settings"].(map[string]any)
	if _, ok := settings["unlocked"]; ok {
		t.Fatal("legacy unlocked field was written back")
	}
	progress := settings["progress"].(map[string]any)
	corneEntry := progress["corne"].(map[string]any)
	if corneEntry["unlocked"] != "arstgmneioqwfpbjluy" {
		t.Fatalf("progress corne unlocked = %v, want arstgmneioqwfpbjluy", corneEntry["unlocked"])
	}
}

func TestV2WithoutUnlockedField(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":2,"keys":{"e":{"Key":"e","Samples":12}},"settings":{"mode":"exercise","layout_id":"corne","token_mode":"bigrams"},"history":[{"WPM":40,"Accuracy":0.97}]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if d.Keys["e"].Samples != 12 {
		t.Fatalf("keys e samples = %d, want 12", d.Keys["e"].Samples)
	}
	if len(d.History) != 1 {
		t.Fatalf("history length = %d, want 1", len(d.History))
	}
	if d.LayoutProgress().Unlocked != "arstgmneio" {
		t.Fatalf("unlocked = %q, want arstgmneio", d.LayoutProgress().Unlocked)
	}
}

func TestUnknownLayoutFallsBack(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":3,"keys":{},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"gone","token_mode":"bigrams","progress":{"corne":{"unlocked":"arstgmneioqwfpbjluy"},"gone":{"unlocked":"x"}}},"history":[]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings.LayoutID != "corne" {
		t.Fatalf("LayoutID = %q, want corne", d.Settings.LayoutID)
	}
	if _, ok := d.Settings.Progress["gone"]; !ok {
		t.Fatal("unknown layout progress entry should be preserved")
	}
	if d.LayoutProgress().Unlocked != "arstgmneioqwfpbjluy" {
		t.Fatalf("unlocked = %q, want arstgmneioqwfpbjluy", d.LayoutProgress().Unlocked)
	}
}

func TestInvalidProgressEntryResetsOnlyThatEntry(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	corne, _, lookup := testProfiles()
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	raw := `{"version":3,"keys":{},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"dvorak","token_mode":"bigrams","progress":{"corne":{"unlocked":"arstgmneioqwfpbjluy"},"dvorak":{"unlocked":"garbage"}}},"history":[]}`
	if err := os.WriteFile(p, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load(corne, lookup)
	if err != nil {
		t.Fatal(err)
	}
	if d.LayoutProgress().Unlocked != "aoeuidhtns" {
		t.Fatalf("unlocked = %q, want aoeuidhtns", d.LayoutProgress().Unlocked)
	}
	if d.Settings.Progress["corne"].Unlocked != "arstgmneioqwfpbjluy" {
		t.Fatalf("corne unlocked = %q, want arstgmneioqwfpbjluy", d.Settings.Progress["corne"].Unlocked)
	}
}

func TestSetLayoutSeedsAndReportsChange(t *testing.T) {
	corne, dvorak, _ := testProfiles()
	d := DefaultData(corne)
	if !SetLayout(d, "dvorak", dvorak) {
		t.Fatal("SetLayout should report a change")
	}
	if d.Settings.LayoutID != "dvorak" {
		t.Fatalf("LayoutID = %q, want dvorak", d.Settings.LayoutID)
	}
	if d.LayoutProgress().Unlocked != "aoeuidhtns" {
		t.Fatalf("unlocked = %q, want aoeuidhtns", d.LayoutProgress().Unlocked)
	}
	if SetLayout(d, "dvorak", dvorak) {
		t.Fatal("second SetLayout to the same id should report no change")
	}
}

func TestLayoutProgressIsolation(t *testing.T) {
	corne, dvorak, _ := testProfiles()
	d := DefaultData(corne)
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 9}
	p := d.LayoutProgress()
	p.Unlocked = "arstgmneioqwfpbjluy"
	d.SetLayoutProgress(p)
	SetLayout(d, "dvorak", dvorak)
	if d.LayoutProgress().Unlocked != "aoeuidhtns" {
		t.Fatalf("dvorak unlocked = %q, want aoeuidhtns", d.LayoutProgress().Unlocked)
	}
	if d.Keys["e"].Samples != 9 {
		t.Fatalf("keys e samples = %d, want 9 (statistics are shared across boards)", d.Keys["e"].Samples)
	}
	SetLayout(d, "corne", corne)
	if d.LayoutProgress().Unlocked != "arstgmneioqwfpbjluy" {
		t.Fatalf("corne unlocked = %q, want arstgmneioqwfpbjluy", d.LayoutProgress().Unlocked)
	}
}
