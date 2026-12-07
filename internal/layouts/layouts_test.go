package layouts

import (
	"strings"
	"testing"
	"testing/fstest"
)

// validConfig is a well-formed layout body shared by the acceptance tests.
const validConfig = `id: ok
name: Ok
rows:
  - {left: abc, right: def}
initial: abc
unlock_groups: [abc, def]
`

func TestAllProfilesValid(t *testing.T) {
	set, err := All()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range set.List() {
		ids = append(ids, p.ID)
	}
	want := []string{"colemak-standard", "colemak-dhm-corne", "dvorak-standard", "qwerty-standard"}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("ids = %v, want %v (sorted by name)", ids, want)
	}
	if set.Default().ID != DefaultID {
		t.Fatalf("default = %q, want %q", set.Default().ID, DefaultID)
	}
}

func TestShippedBoardShapes(t *testing.T) {
	set, err := All()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		id      string
		initial string
		groups  []string
	}{
		{"colemak-dhm-corne", "arstgmneio", []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"}},
		{"qwerty-standard", "asdfghjkl", []string{"asdfghjkl", "qwertyuiop", "zxcvbnm"}},
		{"colemak-standard", "arstdhneio", []string{"arstdhneio", "qwfpgjluy", "zxcvbkm"}},
		{"dvorak-standard", "aoeuidhtns", []string{"aoeuidhtns", "pyfgcrl", "qjkxbmwvz"}},
	}
	for _, c := range cases {
		p, ok := set.Get(c.id)
		if !ok {
			t.Fatalf("%s missing", c.id)
		}
		if p.Initial != c.initial || strings.Join(p.UnlockGroups, ",") != strings.Join(c.groups, ",") {
			t.Fatalf("%s = initial %q groups %v", c.id, p.Initial, p.UnlockGroups)
		}
		if len(p.AllKeys()) != 26 {
			t.Fatalf("%s has %d keys, want 26", c.id, len(p.AllKeys()))
		}
		if err := p.Validate(); err != nil {
			t.Fatalf("%s invalid: %v", c.id, err)
		}
	}
}

func TestNewFSRejectsInvalid(t *testing.T) {
	const valid = validConfig
	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"empty row", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\n  - {left: \"\", right: \"\"}\ninitial: abc\nunlock_groups: [abc, def]\n"}, "empty row"},
		{"duplicate key", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: abd}\ninitial: abc\nunlock_groups: [abc, abd]\n"}, "duplicate key"},
		{"uncovered letter", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\ninitial: abc\nunlock_groups: [abc]\n"}, "do not cover"},
		{"initial mismatch", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\ninitial: def\nunlock_groups: [abc, def]\n"}, "initial keys do not match"},
		{"duplicate id", map[string]string{"ok.yaml": valid, "other.yaml": valid}, "duplicate layout id"},
		{"empty group", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\ninitial: abc\nunlock_groups: [abc, \"\", def]\n"}, "is empty"},
		{"bad yaml", map[string]string{"ok.yaml": "id: [\n"}, "yaml"},
		{"unknown field", map[string]string{"ok.yaml": valid + "bogus: 1\n"}, "bogus"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := fstest.MapFS{}
			for name, body := range c.files {
				fsys[name] = &fstest.MapFile{Data: []byte(body)}
			}
			_, err := NewFS(fsys)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want containing %q", err, c.want)
			}
		})
	}
}

func TestNewFSAcceptsValid(t *testing.T) {
	set, err := NewFS(fstest.MapFS{"anything.yaml": &fstest.MapFile{Data: []byte(validConfig)}})
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := set.Get("ok"); !ok || p.Initial != "abc" {
		t.Fatalf("Get(ok) = %v, %v", p.Initial, ok)
	}
	if len(set.List()) != 1 {
		t.Fatalf("listed %d layouts, want 1", len(set.List()))
	}
}

func TestNewFSSkipsNonYAML(t *testing.T) {
	set, err := NewFS(fstest.MapFS{
		"layout.yaml":  &fstest.MapFile{Data: []byte(validConfig)},
		"notes.txt":    &fstest.MapFile{Data: []byte("not a layout\n")},
		"data/ok.yaml": &fstest.MapFile{Data: []byte(validConfig)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.List()) != 1 {
		t.Fatalf("listed %d layouts, want 1", len(set.List()))
	}
}

func TestGetUnknownID(t *testing.T) {
	set, err := All()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := set.Get("nope"); ok {
		t.Fatal("Get(nope) reported a layout")
	}
	var zero Set
	if _, ok := zero.Get(DefaultID); ok {
		t.Fatal("zero Set reported a layout")
	}
}
