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

// LayoutProgress tracks unlock progress for a single layout. Unlock progress
// is per-layout, while per-key statistics are shared across every board.
type LayoutProgress struct {
	Unlocked           string `json:"unlocked"`
	LessonsSinceUnlock int    `json:"lessons_since_unlock"`
}

// ProfileLookup resolves a layout id to its profile.
type ProfileLookup func(id string) (engine.LayoutProfile, bool)

// Settings are user-tunable trainer options, persisted with the stats.
type Settings struct {
	TargetWPM float64                   `json:"target_wpm"`
	LessonLen int                       `json:"lesson_len"`
	Mode      string                    `json:"mode"`
	LayoutID  string                    `json:"layout_id"`
	TokenMode engine.TokenMode          `json:"token_mode"`
	Progress  map[string]LayoutProgress `json:"progress"`

	legacyUnlocked    string
	legacySinceUnlock int
	hasLegacy         bool
}

// UnmarshalJSON decodes settings and captures the flat unlock fields from
// schema v2 into unexported scratch fields, so Normalize can fold them into
// the per-layout progress map. Only UnmarshalJSON is defined: Marshal uses the
// exported fields, so the legacy values are never written back.
func (s *Settings) UnmarshalJSON(raw []byte) error {
	type alias Settings
	aux := struct {
		alias
		Unlocked           string `json:"unlocked"`
		LessonsSinceUnlock *int   `json:"lessons_since_unlock"`
	}{}
	if err := json.Unmarshal(raw, &aux); err != nil {
		return err
	}
	*s = Settings(aux.alias)
	s.legacyUnlocked = aux.Unlocked
	if aux.LessonsSinceUnlock != nil {
		s.legacySinceUnlock = *aux.LessonsSinceUnlock
	}
	s.hasLegacy = aux.Unlocked != "" || aux.LessonsSinceUnlock != nil
	return nil
}

// Data is the entire persisted state.
type Data struct {
	Version  int                        `json:"version"`
	Keys     map[string]engine.KeyStats `json:"keys"`
	Settings Settings                   `json:"settings"`
	History  []engine.SessionStats      `json:"history"`
}

// DefaultData returns fresh state for the given default profile.
func DefaultData(defaultProfile engine.LayoutProfile) *Data {
	return &Data{
		Version: 3,
		Keys:    map[string]engine.KeyStats{},
		Settings: Settings{
			TargetWPM: engine.TargetWPM,
			LessonLen: engine.DefaultLessonLen,
			Mode:      "exercise",
			LayoutID:  defaultProfile.ID,
			TokenMode: engine.TokenBigrams,
			Progress: map[string]LayoutProgress{
				defaultProfile.ID: {Unlocked: string(defaultProfile.InitialKeys())},
			},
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
// is backed up to stats.json.bak and defaults are returned. Migration is in
// memory only: Load never writes to disk.
func Load(defaultProfile engine.LayoutProfile, lookup ProfileLookup) (*Data, error) {
	fresh := func() *Data {
		d := DefaultData(defaultProfile)
		Normalize(d, defaultProfile, lookup)
		return d
	}
	p, err := Path()
	if err != nil {
		return fresh(), err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return fresh(), nil
	}
	if err != nil {
		return fresh(), err
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		_ = os.Rename(p, p+".bak")
		return fresh(), nil
	}
	if d.Keys == nil {
		d.Keys = map[string]engine.KeyStats{}
	}
	if d.History == nil {
		d.History = []engine.SessionStats{}
	}
	Normalize(&d, defaultProfile, lookup)
	return &d, nil
}

// Normalize upgrades persisted settings to the current schema and profile
// defaults. It preserves compatible statistics, history, and per-layout unlock
// progress. It reports whether anything changed.
func Normalize(d *Data, defaultProfile engine.LayoutProfile, lookup ProfileLookup) bool {
	changed := false

	if d.Version < 3 {
		d.Version = 3
		changed = true
	}

	if d.Settings.Progress == nil {
		d.Settings.Progress = map[string]LayoutProgress{}
		changed = true
	}

	// Resolve the active layout before folding legacy fields, so the fold
	// targets the resolved entry.
	if _, ok := lookup(d.Settings.LayoutID); !ok {
		d.Settings.LayoutID = defaultProfile.ID
		changed = true
	}

	if d.Settings.hasLegacy {
		p := d.Settings.Progress[d.Settings.LayoutID]
		if p.Unlocked == "" {
			p.Unlocked = d.Settings.legacyUnlocked
		}
		if p.LessonsSinceUnlock == 0 {
			p.LessonsSinceUnlock = d.Settings.legacySinceUnlock
		}
		d.Settings.Progress[d.Settings.LayoutID] = p
		d.Settings.legacyUnlocked = ""
		d.Settings.legacySinceUnlock = 0
		d.Settings.hasLegacy = false
		changed = true
	}

	for id, p := range d.Settings.Progress {
		profile, ok := lookup(id)
		if !ok {
			// Unknown layout ids are kept but not validated.
			continue
		}
		if valid := string(profile.UnlockedKeys(p.Unlocked)); valid != p.Unlocked {
			p.Unlocked = valid
			d.Settings.Progress[id] = p
			changed = true
		}
	}

	if d.Settings.Progress[d.Settings.LayoutID].Unlocked == "" {
		if profile, ok := lookup(d.Settings.LayoutID); ok {
			p := d.Settings.Progress[d.Settings.LayoutID]
			p.Unlocked = string(profile.InitialKeys())
			d.Settings.Progress[d.Settings.LayoutID] = p
			changed = true
		}
	}

	if !engine.ValidTokenMode(d.Settings.TokenMode) {
		d.Settings.TokenMode = engine.TokenBigrams
		changed = true
	}

	return changed
}

// LayoutProgress returns the active layout's unlock progress.
func (d *Data) LayoutProgress() LayoutProgress {
	return d.Settings.Progress[d.Settings.LayoutID]
}

// SetLayoutProgress stores the active layout's unlock progress.
func (d *Data) SetLayoutProgress(p LayoutProgress) {
	if d.Settings.Progress == nil {
		d.Settings.Progress = map[string]LayoutProgress{}
	}
	d.Settings.Progress[d.Settings.LayoutID] = p
}

// SetLayout switches the active layout, seeding its progress entry from the
// profile's initial keys when absent. It reports whether the layout changed.
func SetLayout(d *Data, id string, p engine.LayoutProfile) bool {
	if d.Settings.LayoutID == id {
		return false
	}
	d.Settings.LayoutID = id
	if d.Settings.Progress == nil {
		d.Settings.Progress = map[string]LayoutProgress{}
	}
	if _, ok := d.Settings.Progress[id]; !ok {
		d.Settings.Progress[id] = LayoutProgress{Unlocked: string(p.InitialKeys())}
	}
	return true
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
