// Package store persists trainer state as JSON in the XDG data dir.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"clack/internal/engine"
)

// MaxHistory bounds the persisted session history.
const MaxHistory = 50

// Settings are user-tunable trainer options, persisted with the stats.
type Settings struct {
	TargetWPM float64          `json:"target_wpm"`
	LessonLen int              `json:"lesson_len"`
	Mode      string           `json:"mode"`
	LayoutID  string           `json:"layout_id"`
	TokenMode engine.TokenMode `json:"token_mode"`
	Unlocked  string           `json:"unlocked"`
	// LessonsSinceUnlock counts completed lessons since the newest unlock
	// group became active; it drives the anti-stall backstop.
	LessonsSinceUnlock int `json:"lessons_since_unlock"`
}

// Data is the entire persisted state.
type Data struct {
	Version  int                        `json:"version"`
	Keys     map[string]engine.KeyStats `json:"keys"`
	Settings Settings                   `json:"settings"`
	History  []engine.SessionStats      `json:"history"`
}

// DefaultData returns fresh state with sane defaults.
func DefaultData() *Data {
	return &Data{
		Version: 2,
		Keys:    map[string]engine.KeyStats{},
		Settings: Settings{
			TargetWPM: engine.TargetWPM,
			LessonLen: engine.DefaultLessonLen,
			Mode:      "exercise",
			LayoutID:  engine.DefaultLayout().ID,
			TokenMode: engine.TokenBigrams,
			Unlocked:  string(engine.DefaultLayout().InitialKeys()),
		},
		History: []engine.SessionStats{},
	}
}

// DataDir returns the data directory, honoring CLACK_DATA_DIR (used by tests).
func DataDir() (string, error) {
	if d := os.Getenv("CLACK_DATA_DIR"); d != "" {
		return d, nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "clack"), nil
}

// Path returns the stats file path.
func Path() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "stats.json"), nil
}

// Load reads the stats file. A missing file returns defaults; a corrupt file
// is backed up to stats.json.bak and defaults are returned.
func Load() (*Data, error) {
	p, err := Path()
	if err != nil {
		return DefaultData(), err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return DefaultData(), nil
	}
	if err != nil {
		return DefaultData(), err
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		_ = os.Rename(p, p+".bak")
		return DefaultData(), nil
	}
	if d.Keys == nil {
		d.Keys = map[string]engine.KeyStats{}
	}
	if d.History == nil {
		d.History = []engine.SessionStats{}
	}
	Normalize(&d)
	return &d, nil
}

// Normalize upgrades persisted settings to the current built-in profile and
// token-mode defaults. It preserves compatible statistics and history.
func Normalize(d *Data) bool {
	changed := false
	profile := engine.DefaultLayout()
	if d.Version < 2 {
		d.Version = 2
		changed = true
	}
	if d.Settings.LayoutID != profile.ID {
		d.Settings.LayoutID = profile.ID
		d.Settings.Unlocked = string(profile.InitialKeys())
		changed = true
	}
	if !engine.ValidTokenMode(d.Settings.TokenMode) {
		d.Settings.TokenMode = engine.TokenBigrams
		changed = true
	}
	validUnlocked := string(profile.UnlockedKeys(d.Settings.Unlocked))
	if validUnlocked != d.Settings.Unlocked {
		d.Settings.Unlocked = validUnlocked
		changed = true
	}
	return changed
}

// Save writes the stats file atomically (temp file + rename).
func Save(d *Data) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// MergeLesson folds a finished lesson into persistent state: per-key stats are
// replaced by the runner's accumulated map (which already includes prior
// history), and the session is appended to the bounded history.
func MergeLesson(d *Data, ks engine.KeyMap, s engine.SessionStats) {
	for k, v := range ks {
		d.Keys[k] = *v
	}
	d.History = append(d.History, s)
	if len(d.History) > MaxHistory {
		d.History = append([]engine.SessionStats(nil), d.History[len(d.History)-MaxHistory:]...)
	}
}
