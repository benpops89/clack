// Package layouts embeds the shipped keyboard layouts as YAML and validates
// them into engine profiles.
package layouts

import (
	"bytes"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"clack/internal/engine"
)

// DefaultID is the layout selected when none has been chosen.
const DefaultID = "colemak-dhm-corne"

//go:embed data/*.yaml
var embedded embed.FS

// Set is a collection of validated layout profiles.
type Set struct {
	byID map[string]engine.LayoutProfile
	list []engine.LayoutProfile
}

// configFile mirrors the on-disk YAML so engine.LayoutProfile stays free of
// serialization tags.
type configFile struct {
	ID           string                         `yaml:"id"`
	Name         string                         `yaml:"name"`
	Rows         []struct{ Left, Right string } `yaml:"rows"`
	Initial      string                         `yaml:"initial"`
	UnlockGroups []string                       `yaml:"unlock_groups"`
}

// All returns the embedded layouts.
func All() (Set, error) {
	dir, err := fs.Sub(embedded, "data")
	if err != nil {
		return Set{}, err
	}
	return NewFS(dir)
}

// NewFS reads every *.yaml file at the root of fsys as a layout.
func NewFS(fsys fs.FS) (Set, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return Set{}, err
	}
	set := Set{byID: map[string]engine.LayoutProfile{}}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".yaml") {
			continue
		}
		profile, err := decodeFile(fsys, name)
		if err != nil {
			return Set{}, err
		}
		if _, ok := set.byID[profile.ID]; ok {
			return Set{}, fmt.Errorf("%s: duplicate layout id %q", name, profile.ID)
		}
		set.byID[profile.ID] = profile
		set.list = append(set.list, profile)
	}
	sort.Slice(set.list, func(i, j int) bool {
		if set.list[i].Name != set.list[j].Name {
			return set.list[i].Name < set.list[j].Name
		}
		return set.list[i].ID < set.list[j].ID
	})
	return set, nil
}

// decodeFile reads and validates one layout file.
func decodeFile(fsys fs.FS, name string) (engine.LayoutProfile, error) {
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return engine.LayoutProfile{}, fmt.Errorf("%s: %w", name, err)
	}
	var cfg configFile
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&cfg); err != nil {
		return engine.LayoutProfile{}, fmt.Errorf("%s: %w", name, err)
	}
	rows := make([]engine.LayoutRow, len(cfg.Rows))
	for i, row := range cfg.Rows {
		if row.Left == "" && row.Right == "" {
			return engine.LayoutProfile{}, fmt.Errorf("%s: empty row %d", name, i)
		}
		rows[i] = engine.LayoutRow{Left: row.Left, Right: row.Right}
	}
	profile := engine.LayoutProfile{
		ID:           cfg.ID,
		Name:         cfg.Name,
		Rows:         rows,
		Initial:      cfg.Initial,
		UnlockGroups: cfg.UnlockGroups,
	}
	if err := profile.Validate(); err != nil {
		return engine.LayoutProfile{}, fmt.Errorf("%s: %w", name, err)
	}
	return profile, nil
}

// Get returns the layout with the given id.
func (s Set) Get(id string) (engine.LayoutProfile, bool) {
	profile, ok := s.byID[id]
	return profile, ok
}

// Default returns the default layout. All guarantees it is present.
func (s Set) Default() engine.LayoutProfile {
	return s.byID[DefaultID]
}

// List returns every layout sorted by name, then id.
func (s Set) List() []engine.LayoutProfile {
	return append([]engine.LayoutProfile(nil), s.list...)
}
