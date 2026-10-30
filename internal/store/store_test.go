package store

import (
	"os"
	"path/filepath"
	"testing"

	"clack/internal/engine"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d := DefaultData()
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 10}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Keys["e"].Samples != 10 {
		t.Fatalf("loaded e samples = %d, want 10", got.Keys["e"].Samples)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := Load()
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
}

func TestLoadCorruptBacksUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLACK_DATA_DIR", dir)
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
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Keys) != 0 {
		t.Fatal("expected fresh data after corrupt file")
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatalf("expected corrupt file backed up: %v", err)
	}
}

func TestMergeLessonBoundsHistory(t *testing.T) {
	d := DefaultData()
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

func TestDefaultDataUsesColemakBigrams(t *testing.T) {
	d := DefaultData()
	if d.Settings.LayoutID != "colemak-dhm-corne" {
		t.Fatalf("layout = %q", d.Settings.LayoutID)
	}
	if d.Settings.Unlocked != "arstgmneio" {
		t.Fatalf("unlocked = %q", d.Settings.Unlocked)
	}
	if d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("token mode = %q", d.Settings.TokenMode)
	}
}

func TestLoadMigratesOldSettings(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d := DefaultData()
	d.Version = 1
	d.Settings.LayoutID = ""
	d.Settings.TokenMode = ""
	d.Settings.Unlocked = "eniarlt"
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 12}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.LayoutID != "colemak-dhm-corne" || got.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("settings were not migrated: %+v", got.Settings)
	}
	if got.Settings.Unlocked != "arstgmneio" {
		t.Fatalf("old unlock was not reset: %q", got.Settings.Unlocked)
	}
	if got.Keys["e"].Samples != 12 {
		t.Fatal("compatible key stats were lost")
	}
}

func TestInvalidTokenModeNormalizesToBigrams(t *testing.T) {
	d := DefaultData()
	d.Settings.TokenMode = "invalid"
	if !Normalize(d) || d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("invalid mode was not normalized: %+v", d.Settings)
	}
}

func TestLessonsSinceUnlockPersists(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d := DefaultData()
	d.Settings.LessonsSinceUnlock = 4
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.LessonsSinceUnlock != 4 {
		t.Fatalf("lessons since unlock = %d, want 4", got.Settings.LessonsSinceUnlock)
	}
}
