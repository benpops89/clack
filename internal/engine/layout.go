package engine

import "fmt"

// LayoutRow describes the alphabetic keys on one physical row of a split
// keyboard. Left and Right are stored without visual separator characters.
type LayoutRow struct {
	Left  string
	Right string
}

// LayoutProfile describes a keyboard layout and its learning progression.
type LayoutProfile struct {
	ID           string
	Name         string
	Rows         []LayoutRow
	Initial      string
	UnlockGroups []string
}

// DefaultLayout returns the built-in Colemak-DHm Corne profile.
func DefaultLayout() LayoutProfile {
	return LayoutProfile{
		ID:   "colemak-dhm-corne",
		Name: "Colemak-DHm Corne",
		Rows: []LayoutRow{
			{Left: "qwfpb", Right: "jluy"},
			{Left: "arstg", Right: "mneio"},
			{Left: "zxcdv", Right: "kh"},
		},
		Initial:      "arstgmneio",
		UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
	}
}

// ProfileForID resolves the currently supported profile ID.
func ProfileForID(id string) (LayoutProfile, bool) {
	profile := DefaultLayout()
	return profile, id == profile.ID
}

// Validate verifies that rows, initial keys, and unlock groups describe the
// same duplicate-free alphabet.
func (p LayoutProfile) Validate() error {
	if p.ID == "" || p.Name == "" {
		return fmt.Errorf("layout profile requires ID and name")
	}
	all := p.AllKeys()
	if len(all) == 0 {
		return fmt.Errorf("layout profile has no keys")
	}
	seen := map[byte]bool{}
	for _, key := range all {
		if key < 'a' || key > 'z' {
			return fmt.Errorf("layout contains non-letter %q", key)
		}
		if seen[key] {
			return fmt.Errorf("layout contains duplicate key %q", key)
		}
		seen[key] = true
	}
	if len(p.UnlockGroups) == 0 || p.Initial == "" || p.UnlockGroups[0] != p.Initial {
		return fmt.Errorf("layout initial keys do not match first unlock group")
	}
	groupKeys := map[byte]bool{}
	for i, group := range p.UnlockGroups {
		if group == "" {
			return fmt.Errorf("layout unlock group %d is empty", i)
		}
		for _, runeKey := range group {
			key := byte(runeKey)
			if !seen[key] {
				return fmt.Errorf("unlock key %q is not in layout rows", key)
			}
			if groupKeys[key] {
				return fmt.Errorf("unlock key %q appears more than once", key)
			}
			groupKeys[key] = true
		}
	}
	if len(groupKeys) != len(seen) {
		return fmt.Errorf("unlock groups do not cover layout alphabet")
	}
	return nil
}

// InitialKeys returns a copy of the profile's initial home-row keys.
func (p LayoutProfile) InitialKeys() []byte {
	return []byte(p.Initial)
}

// AllKeys returns keys in physical row order, left half then right half.
func (p LayoutProfile) AllKeys() []byte {
	var keys []byte
	for _, row := range p.Rows {
		keys = append(keys, row.Left...)
		keys = append(keys, row.Right...)
	}
	return keys
}

// validUnlockPrefix reports whether unlocked is exactly a complete sequence of
// profile unlock groups.
func (p LayoutProfile) validUnlockPrefix(unlocked []byte) bool {
	candidate := ""
	for _, group := range p.UnlockGroups {
		candidate += group
		if string(unlocked) == candidate {
			return true
		}
	}
	return false
}

// UnlockedKeys validates persisted progress, falling back to the home row for
// empty, malformed, or old frequency-ordered values.
func (p LayoutProfile) UnlockedKeys(stored string) []byte {
	if stored != "" && p.validUnlockPrefix([]byte(stored)) {
		return []byte(stored)
	}
	return p.InitialKeys()
}

// IsUnlocked reports whether key belongs to the currently unlocked profile set.
func (p LayoutProfile) IsUnlocked(stored string, key byte) bool {
	for _, unlocked := range p.UnlockedKeys(stored) {
		if unlocked == key {
			return true
		}
	}
	return false
}

// NextUnlockGroup returns the next complete physical-row group when all
// currently unlocked keys are confident.
func (p LayoutProfile) NextUnlockGroup(unlocked []byte, stats KeyMap, targetWPM float64) ([]byte, bool) {
	if !p.validUnlockPrefix(unlocked) {
		return nil, false
	}
	for _, key := range unlocked {
		if !IsConfident(stats[string(key)], targetWPM) {
			return nil, false
		}
	}
	candidate := ""
	for i, group := range p.UnlockGroups {
		candidate += group
		if candidate == string(unlocked) {
			if i+1 >= len(p.UnlockGroups) {
				return nil, false
			}
			return append(append([]byte(nil), unlocked...), []byte(p.UnlockGroups[i+1])...), true
		}
	}
	return nil, false
}
