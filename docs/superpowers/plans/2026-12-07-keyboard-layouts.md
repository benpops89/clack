# Keyboard Layouts Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ship four keyboard layouts as embedded YAML, picked at startup, with unlock progress stored per layout.

**Architecture:** A new `internal/layouts` package embeds and validates YAML configs into `engine.LayoutProfile` values and exposes a `Set` registry. `store` gains a versioned per-layout `Progress` map and stays free of the layouts package by taking a default profile plus a `ProfileLookup`. `ui.New` takes the registry, resolves the active profile once, and engine's hardcoded profile is deleted.

**Tech Stack:** Go 1.24.2, Bubble Tea, Lipgloss, `gopkg.in/yaml.v3` (new).

**Spec:** `docs/superpowers/specs/2026-12-07-keyboard-layouts-design.md`

## Global Constraints

- Go 1.24.2. `go` is not on `PATH` in this environment; prefix every command with `mise exec -- ` (e.g. `mise exec -- go test ./...`).
- One new dependency only: `gopkg.in/yaml.v3`. `internal/engine` gains no imports.
- CLI parsing uses the standard library `flag` package.
- Four layout ids, exactly: `colemak-dhm-corne` (default), `qwerty-standard`, `colemak-standard`, `dvorak-standard`.
- Persisted data stays at `<data dir>/stats.json`, schema version 3, because losing a user's progress is the one unrecoverable failure here.
- No new screens; the TUI stays alt-screen and keyboard-only.
- Layouts describe letters `a`–`z` only.
- `Load` never writes to disk.

## Review Focus

Each line names an input or condition the spec implies but does not spell out, and gets a test in the task that owns the code.

1. A version 2 file whose `settings` has no `unlocked` key at all — must migrate to seeded initial keys without touching keys or history (Task 2).
2. `layout_id` naming a board this binary does not ship — must fall back to the default and keep every other board's progress (Task 2).
3. A progress entry whose `unlocked` is garbage for that board — resets only that entry, leaving the active board's progress intact (Task 2).
4. A 7-letter unlock row — must still unlock at 6 of 7 confident keys, since `groupRequired(7)` is 6 (Task 2).
5. `--list-layouts` and `--layout` on a machine with no data directory yet — listing must not create it, `--layout` must (Task 3).

---

### Task 1: Layout registry

**Files:**
- Create: `internal/layouts/layouts.go`
- Create: `internal/layouts/layouts_test.go`
- Create: `internal/layouts/data/colemak-dhm-corne.yaml`
- Create: `internal/layouts/data/qwerty-standard.yaml`
- Create: `internal/layouts/data/colemak-standard.yaml`
- Create: `internal/layouts/data/dvorak-standard.yaml`
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- Consumes: `engine.LayoutProfile`, `engine.LayoutRow`, `LayoutProfile.Validate() error`.
- Produces:
  - `const DefaultID = "colemak-dhm-corne"`
  - `type Set` (opaque; `byID map[string]engine.LayoutProfile`, `list []engine.LayoutProfile`)
  - `func All() (Set, error)`
  - `func NewFS(fsys fs.FS) (Set, error)` — reads `*.yaml` at the root of `fsys`
  - `func (s Set) Get(id string) (engine.LayoutProfile, bool)`
  - `func (s Set) Default() engine.LayoutProfile`
  - `func (s Set) List() []engine.LayoutProfile` — sorted by `Name`, then `ID`

- [ ] **Step 1: Add the YAML dependency**

Run: `mise exec -- go get gopkg.in/yaml.v3@v3.0.1`
Expected: `go.mod` shows it under `require`.

- [ ] **Step 2: Write the failing tests**

Create `internal/layouts/layouts_test.go` (package `layouts`, internal tests):

```go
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
	// validConfig is a package-level const used by both acceptance tests.
	const valid = validConfig
	cases := []struct {
		name string
		files map[string]string
		want string
	}{
		{"empty row", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\n  - {left: \"\", right: \"\"}\ninitial: abc\nunlock_groups: [abc, def]\n"}, "empty row"},
		{"duplicate key", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: abd}\ninitial: abc\nunlock_groups: [abc, abd]\n"}, "duplicate key"},
		{"uncovered letter", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\ninitial: abc\nunlock_groups: [abc]\n"}, "do not cover"},
		{"initial mismatch", map[string]string{"ok.yaml": "id: ok\nname: Ok\nrows:\n  - {left: abc, right: def}\ninitial: def\nunlock_groups: [abc, def]\n"}, "initial keys do not match"},
		{"duplicate id", map[string]string{"ok.yaml": valid, "other.yaml": valid}, "duplicate layout id"},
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

func TestGetUnknownID(t *testing.T) { ... set.Get("nope") returns false ... }
```

`TestNewFSAcceptsValid` reuses the `valid` body from the table: hoist it to a package-level test constant so both tests share it.

- [ ] **Step 3: Run the tests to verify they fail**

Run: `mise exec -- go test ./internal/layouts -v`
Expected: FAIL — `undefined: All`, `undefined: NewFS`.

- [ ] **Step 4: Write the four config files**

`internal/layouts/data/colemak-dhm-corne.yaml`:

```yaml
id: colemak-dhm-corne
name: Colemak-DHm · Corne
rows:
  - {left: qwfpb, right: jluy}
  - {left: arstg, right: mneio}
  - {left: zxcdv, right: kh}
initial: arstgmneio
unlock_groups: [arstgmneio, qwfpbjluy, zxcdvkh]
```

The group strings are the row halves concatenated in row order. Write the other three the same way:

| file | rows (left / right) | initial | unlock_groups |
|---|---|---|---|
| `colemak-dhm-corne.yaml` | `qwfpb`/`jluy`, `arstg`/`mneio`, `zxcdv`/`kh` | `arstgmneio` | `[arstgmneio, qwfpbjluy, zxcdvkh]` |
| `qwerty-standard.yaml` | `qwert`/`yuiop`, `asdfg`/`hjkl`, `zxcv`/`bnm` | `asdfghjkl` | `[asdfghjkl, qwertyuiop, zxcvbnm]` |
| `colemak-standard.yaml` | `qwfpg`/`jluy`, `arstd`/`hneio`, `zxcvb`/`km` | `arstdhneio` | `[arstdhneio, qwfpgjluy, zxcvbkm]` |
| `dvorak-standard.yaml` | `pyfgc`/`rl`, `aoeui`/`dhtns`, `qjkxb`/`mwvz` | `aoeuidhtns` | `[aoeuidhtns, pyfgcrl, qjkxbmwvz]` |

Each board's letters are exactly `a`–`z`, once. Names: `Colemak-DHm · Corne`, `QWERTY`, `Colemak`, `Dvorak`.

- [ ] **Step 5: Implement `internal/layouts/layouts.go`**

Shape to implement — the decoder struct is private so `engine.LayoutProfile` stays free of serialization tags:

```go
package layouts

//go:embed data/*.yaml
var embedded embed.FS

const DefaultID = "colemak-dhm-corne"

type Set struct {
	byID map[string]engine.LayoutProfile
	list []engine.LayoutProfile
}

type configFile struct {
	ID           string `yaml:"id"`
	Name         string `yaml:"name"`
	Rows         []struct{ Left, Right string } `yaml:"rows"`
	Initial      string `yaml:"initial"`
	UnlockGroups []string `yaml:"unlock_groups"`
}

func All() (Set, error)      // fs.Sub(embedded, "data") then NewFS
func NewFS(fsys fs.FS) (Set, error)
func (s Set) Get(id string) (engine.LayoutProfile, bool)
func (s Set) Default() engine.LayoutProfile       // byID[DefaultID]; All guarantees presence
func (s Set) List() []engine.LayoutProfile        // copy, sorted by Name then ID
```

`NewFS` reads the root of `fsys`, skips directories and anything not ending `.yaml`, and for each file: decode with `yaml.NewDecoder(bytes.NewReader(raw))` and `dec.KnownFields(true)`; reject a repeated id (`"duplicate layout id %q"`); reject a row with both halves empty (`"empty row %d"`); build `engine.LayoutProfile` and call `Validate()`. Wrap every error with the file name: `fmt.Errorf("%s: %w", name, err)`. Keeping the `yaml` error wrapped keeps the `"bogus"` assertion in `TestNewFSRejectsInvalid` true.

- [ ] **Step 6: Run the tests to verify they pass**

Run: `mise exec -- go test ./internal/layouts -v`
Expected: PASS, all four shipped boards plus the invalid table.

- [ ] **Step 7: Commit**

```bash
git add go.mod go.sum internal/layouts
git commit -m "feat: embed keyboard layouts as validated yaml profiles"
```

---

### Task 2: Per-layout progress and registry wiring

**Files:**
- Modify: `internal/store/store.go` (schema, `DefaultData`, `Load`, `Normalize`, accessors, `SetLayout`)
- Modify: `internal/store/store_test.go`
- Modify: `internal/engine/layout.go` (delete `DefaultLayout`, `ProfileForID`)
- Modify: `internal/engine/layout_test.go`, `internal/engine/lessons_test.go`
- Modify: `internal/ui/app.go` (`New`, `startLesson`, `finishLesson`, `unlockedKeys`)
- Modify: `internal/ui/landing.go`, `internal/ui/progress.go` (drop `DefaultLayout` fallbacks, use `unlockedKeys`)
- Modify: `internal/ui/app_test.go`, `internal/ui/landing_test.go`, `internal/ui/smoke_test.go`
- Modify: `cmd/clack/main.go` (load the set, pass it to `ui.New`)

**Interfaces:**
- Consumes: `layouts.Set`, `layouts.All()`, `Set.Get`, `Set.Default`.
- Produces:
  - `store.LayoutProgress{Unlocked string; LessonsSinceUnlock int}`
  - `store.Settings.Progress map[string]LayoutProgress` (`json:"progress"`)
  - `type store.ProfileLookup func(id string) (engine.LayoutProfile, bool)`
  - `func store.DefaultData(defaultProfile engine.LayoutProfile) *Data`
  - `func store.Load(defaultProfile engine.LayoutProfile, lookup ProfileLookup) (*Data, error)`
  - `func store.Normalize(d *Data, defaultProfile engine.LayoutProfile, lookup ProfileLookup) bool`
  - `func (d *Data) LayoutProgress() LayoutProgress`
  - `func (d *Data) SetLayoutProgress(p LayoutProgress)`
  - `func store.SetLayout(d *Data, id string, p engine.LayoutProfile) bool`
  - `func (m *Model) unlockedKeys() []byte`
  - `func ui.New(set layouts.Set) tea.Model`
  - `func engine` test-only `testProfile() LayoutProfile`

- [ ] **Step 1: Write the failing store tests**

Add to `internal/store/store_test.go` a fixture pair and the tests below. Fixtures must be valid `LayoutProfile` values (the store only reads `ID`, `InitialKeys`, `UnlockedKeys`):

```go
func testProfiles() (engine.LayoutProfile, engine.LayoutProfile, ProfileLookup) {
	corne := engine.LayoutProfile{
		ID: "corne", Name: "Corne",
		Rows: []engine.LayoutRow{{Left: "qwfpb", Right: "jluy"}, {Left: "arstg", Right: "mneio"}, {Left: "zxcdv", Right: "kh"}},
		Initial: "arstgmneio",
		UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
	}
	dvorak := engine.LayoutProfile{
		ID: "dvorak", Name: "Dvorak",
		Rows: []engine.LayoutRow{{Left: "pyfgc", Right: "rl"}, {Left: "aoeui", Right: "dhtns"}, {Left: "qjkxb", Right: "mwvz"}},
		Initial: "aoeuidhtns",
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
```

`TestMigrateV2Progress` — write this file to `store.Path()` (create the dir first), then `Load(corne, lookup)`:

```json
{"version":2,"keys":{"e":{"Key":"e","Samples":12}},"settings":{"target_wpm":35,"lesson_len":200,"mode":"exercise","layout_id":"corne","token_mode":"bigrams","unlocked":"arstgmneioqwfpbjluy","lessons_since_unlock":4},"history":[{"WPM":40,"Accuracy":0.97}]}
```

Assert: no error; `d.Version == 3`; `d.Keys["e"].Samples == 12`; `len(d.History) == 1`; `d.LayoutProgress() == LayoutProgress{Unlocked: "arstgmneioqwfpbjluy", LessonsSinceUnlock: 4}`. Also capture the file bytes before `Load` and assert they are unchanged after it (the "Load never writes" rule). Then `Save(d)`, read the raw file, unmarshal into `map[string]any`, and assert `settings["unlocked"]` is absent while `settings["progress"].(map[string]any)["corne"]` holds the unlocked string — that is the "legacy fields never written back" check.

`TestV2WithoutUnlockedField` (Review Focus 1) — same file with `"settings":{"mode":"exercise","layout_id":"corne","token_mode":"bigrams"}` and one key and one history entry. Assert: `d.Keys` and `d.History` survive; `d.LayoutProgress().Unlocked == "arstgmneio"`; no error.

`TestUnknownLayoutFallsBack` (Review Focus 2) — version 3 file, `layout_id: "gone"`, progress `{"corne":{...unlocked "arstgmneioqwfpbjluy"..., "gone":{"unlocked":"x"}}`. Assert: `d.Settings.LayoutID == "corne"`; `d.Settings.Progress["gone"]` still present; `d.LayoutProgress().Unlocked == "arstgmneioqwfpbjluy"`.

`TestInvalidProgressEntryResetsOnlyThatEntry` (Review Focus 3) — version 3, `layout_id: "dvorak"`, progress `{"corne":{"unlocked":"arstgmneioqwfpbjluy"},"dvorak":{"unlocked":"garbage"}}`. Assert: `d.LayoutProgress().Unlocked == "aoeuidhtns"`; `d.Settings.Progress["corne"].Unlocked == "arstgmneioqwfpbjluy"`.

`TestSetLayoutSeedsAndReportsChange` — `d := DefaultData(corne)`; `SetLayout(d, "dvorak", dvorak)` is `true`; `d.Settings.LayoutID == "dvorak"`; `d.LayoutProgress().Unlocked == "aoeuidhtns"`; a second `SetLayout(d, "dvorak", dvorak)` is `false`.

`TestLayoutProgressIsolation` — `d := DefaultData(corne)`; `d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 9}`; via `LayoutProgress`/`SetLayoutProgress` set corne to `arstgmneioqwfpbjluy`; `SetLayout(d, "dvorak", dvorak)`; assert dvorak's is initial and `d.Keys["e"].Samples` is still 9 (statistics are shared across boards); `SetLayout(d, "corne", corne)`; assert corne's is still `arstgmneioqwfpbjluy`.

Also update the existing tests in this file for the new signatures: `DefaultData(corne)` and `Load(corne, lookup)` everywhere, with `corne, _, lookup := testProfiles()` at the top of each.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `mise exec -- go test ./internal/store -v`
Expected: FAIL to compile — `undefined: LayoutProgress`, `too many arguments in call to Load`.

- [ ] **Step 3: Implement the store changes**

`internal/store/store.go`:

```go
type LayoutProgress struct {
	Unlocked           string `json:"unlocked"`
	LessonsSinceUnlock int    `json:"lessons_since_unlock"`
}

type Settings struct {
	TargetWPM float64                            `json:"target_wpm"`
	LessonLen int                                `json:"lesson_len"`
	Mode      string                             `json:"mode"`
	LayoutID  string                             `json:"layout_id"`
	TokenMode engine.TokenMode                   `json:"token_mode"`
	Progress  map[string]LayoutProgress          `json:"progress"`

	legacyUnlocked    string
	legacySinceUnlock int
	hasLegacy         bool
}

func (s *Settings) UnmarshalJSON(raw []byte) error
```

`UnmarshalJSON` decodes into `struct { alias; Unlocked string \`json:"unlocked"\`; LessonsSinceUnlock *int \`json:"lessons_since_unlock"\` }` where `type alias Settings` (a named type, so no recursion), assigns the alias fields to `*s`, and records the legacy values plus `hasLegacy = aux.Unlocked != "" || aux.LessonsSinceUnlock != nil`. Only `UnmarshalJSON` is defined, so `Marshal` writes exported fields only and the legacy values never come back.

`Normalize(d, defaultProfile, lookup)` returns `changed`, in this order:

1. `d.Version < 3` → 3.
2. `Progress == nil` → empty map.
3. Active id: `lookup(d.Settings.LayoutID)` must succeed, else `LayoutID = defaultProfile.ID`.
4. Legacy fold: if `hasLegacy`, write `legacyUnlocked`/`legacySinceUnlock` into `Progress[LayoutID]` for values not already set, then clear the legacy fields.
5. For every entry whose id resolves, `UnlockedKeys(p.Unlocked)` must equal `p.Unlocked`, else store the fallback. Entries for unknown ids are skipped, not deleted.
6. If `Progress[LayoutID].Unlocked == ""`, seed it from `lookup(LayoutID)`'s `InitialKeys()`.
7. Keep the existing token-mode rule.

`DefaultData(defaultProfile)` returns `Version: 3` with `LayoutID: defaultProfile.ID`, `Progress: {defaultProfile.ID: {Unlocked: string(defaultProfile.InitialKeys())}}`, and the existing defaults. `Load(defaultProfile, lookup)` keeps its current branches but normalizes before returning in all four: path error, missing file, read error, corrupt file (still renaming to `.bak`).

Accessors and the setter, on `*Data` as specified in Interfaces. `SetLayout` returns `false` when `d.Settings.LayoutID == id`, otherwise sets it, seeds `Progress[id]` from `p.InitialKeys()` when that entry is absent, and returns `true`.

- [ ] **Step 4: Run the store tests to verify they pass**

Run: `mise exec -- go test ./internal/store -v`
Expected: PASS.

- [ ] **Step 5: Write the failing engine tests, then remove the hardcoded profile**

In `internal/engine/layout_test.go`, add:

```go
func testProfile() LayoutProfile {
	return LayoutProfile{
		ID: "colemak-dhm-corne", Name: "Colemak-DHm · Corne",
		Rows: []LayoutRow{{Left: "qwfpb", Right: "jluy"}, {Left: "arstg", Right: "mneio"}, {Left: "zxcdv", Right: "kh"}},
		Initial: "arstgmneio",
		UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
	}
}
```

Rename `TestDefaultLayout` to `TestFixtureProfile`; replace every `DefaultLayout()` in `layout_test.go` and `lessons_test.go` with `testProfile()`. Add the Review Focus 4 test:

```go
func TestGateUnlocksSevenKeyRow(t *testing.T) {
	p := LayoutProfile{
		ID: "dvorak", Name: "Dvorak",
		Rows: []LayoutRow{{Left: "pyfgc", Right: "rl"}, {Left: "aoeui", Right: "dhtns"}, {Left: "qjkxb", Right: "mwvz"}},
		Initial: "aoeuidhtns",
		UnlockGroups: []string{"aoeuidhtns", "pyfgcrl", "qjkxbmwvz"},
	}
	unlocked := []byte("aoeuidhtnspyfgcrl")
	stats := confidentStats([]byte("aoeuidhtnspyfgc"))
	got := p.EvaluateGate(unlocked, stats, 35, 0)
	if got.Required != 6 || got.Confident != 6 {
		t.Fatalf("required/confident = %d/%d, want 6/6", got.Required, got.Confident)
	}
	if !got.CanUnlock {
		t.Fatal("7-key row should unlock at 6/7 confident")
	}
}
```

Delete `DefaultLayout` and `ProfileForID` from `internal/engine/layout.go`.

- [ ] **Step 6: Run the engine tests to verify they pass**

Run: `mise exec -- go test ./internal/engine -v`
Expected: PASS. `internal/ui` and `cmd/clack` will not compile yet; that is the next steps.

- [ ] **Step 7: Wire the UI to the registry**

`internal/ui/app.go`:

```go
func New(set layouts.Set) tea.Model {
	defaultProfile := set.Default()
	d, err := store.Load(defaultProfile, set.Get)
	if err != nil {
		d = store.DefaultData(defaultProfile)
	}
	profile, ok := set.Get(d.Settings.LayoutID)
	if !ok {
		profile = defaultProfile
	}
	return &Model{data: d, profile: profile, rnd: rand.New(rand.NewSource(time.Now().UnixNano())), styles: DefaultStyles()}
}

// unlockedKeys returns the active board's unlocked letters.
func (m *Model) unlockedKeys() []byte {
	return m.profile.UnlockedKeys(m.data.LayoutProgress().Unlocked)
}
```

- `startLesson`: `unlocked := m.unlockedKeys()`; delete the `if m.profile.ID == ""` block.
- `finishLesson`: replace direct `m.data.Settings.Unlocked` / `LessonsSinceUnlock` use with `p := m.data.LayoutProgress()`; on unlock set `p.Unlocked = string(unlocked) + string(gate.NextGroup)` and `p.LessonsSinceUnlock = 0`, else `p.LessonsSinceUnlock++`; then `m.data.SetLayoutProgress(p)` before `store.Save`.
- `internal/ui/landing.go` `viewLanding` and `learningBlock`, and `internal/ui/progress.go` `viewProgress` and `gateSummary`: delete the `engine.DefaultLayout()` fallback, and read `m.unlockedKeys()` instead of `m.profile.UnlockedKeys(m.data.Settings.Unlocked)`.
- `cmd/clack/main.go`:

```go
set, err := layouts.All()
if err != nil {
	fmt.Fprintln(os.Stderr, "clack:", err)
	os.Exit(1)
}
p := tea.NewProgram(ui.New(set), tea.WithAltScreen())
```

- [ ] **Step 8: Update the UI tests and add the persisted-layout test**

Add to the UI tests:

```go
func testProfiles(t *testing.T) layouts.Set {
	t.Helper()
	set, err := layouts.All()
	if err != nil {
		t.Fatal(err)
	}
	return set
}
```

Then in `app_test.go` and `landing_test.go`: `set := testProfiles(t)` at the top of each helper, `store.Load(set.Default(), set.Get)`, `store.DefaultData(set.Default())`, and `profile: set.Default()` for every `Model` literal that used `engine.DefaultLayout()`. `smoke_test.go`: `teatest.NewTestModel(t, New(testProfiles(t)), teatest.WithInitialTermSize(120, 30))`.

New test, in `app_test.go`:

```go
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
```

- [ ] **Step 9: Run the full suite**

Run: `mise exec -- go test ./...`
Expected: PASS for `engine`, `layouts`, `store`, `ui`, `wordlist`. Nothing may still reference `engine.DefaultLayout`.

- [ ] **Step 10: Commit**

```bash
git add internal cmd
git commit -m "feat: store unlock progress per layout and boot from the registry"
```

---

### Task 3: Layout selection from the command line

**Files:**
- Modify: `cmd/clack/main.go`
- Create: `cmd/clack/main_test.go`
- Modify: `README.md`

**Interfaces:**
- Consumes: `layouts.Set`, `store.Load`, `store.Save`, `store.SetLayout`, `ui.New`.
- Produces:
  - `func run(args []string, out, errOut io.Writer, start func(tea.Model) error) error`
  - `main` calls `run(os.Args[1:], os.Stdout, os.Stderr, startTUI)` where `startTUI` builds `tea.NewProgram(m, tea.WithAltScreen())` and runs it.

Behaviour to implement:

- `--list-layouts`: print one line per layout, `id<TAB>name`, prefixed `* ` for the default and two spaces otherwise; then return `nil` without starting the UI.
- `--layout <id>`: unknown id returns an error naming the id and listing the available ids (sorted); a known id loads the store, calls `store.SetLayout`, saves, and then starts the UI on that board.
- No flags: start the UI with the persisted board.

- [ ] **Step 1: Write the failing tests**

`cmd/clack/main_test.go` (package `main`):

```go
func TestListLayouts(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	started := false
	err := run([]string{"--list-layouts"}, &out, &errOut, func(tea.Model) error { started = true; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started {
		t.Fatal("started the UI for --list-layouts")
	}
	for _, id := range []string{"colemak-dhm-corne", "qwerty-standard", "colemak-standard", "dvorak-standard"} {
		if !strings.Contains(out.String(), id) {
			t.Fatalf("output missing %s:\n%s", id, out.String())
		}
	}
	if !strings.Contains(out.String(), "* colemak-dhm-corne") {
		t.Fatalf("default not marked:\n%s", out.String())
	}
}

func TestLayoutFlagSwitchesAndPersists(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	var started tea.Model
	err := run([]string{"--layout", "dvorak-standard"}, &out, &errOut, func(m tea.Model) error { started = m; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started == nil {
		t.Fatal("did not start the UI")
	}
	set, err := layouts.All()
	if err != nil {
		t.Fatal(err)
	}
	d, err := store.Load(set.Default(), set.Get)
	if err != nil {
		t.Fatal(err)
	}
	if d.Settings.LayoutID != "dvorak-standard" {
		t.Fatalf("layout = %q, want dvorak-standard", d.Settings.LayoutID)
	}
	if got := d.LayoutProgress().Unlocked; got != "aoeuidhtns" {
		t.Fatalf("unlocked = %q, want aoeuidhtns", got)
	}
}

func TestUnknownLayoutFlagFails(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	var out, errOut bytes.Buffer
	started := false
	err := run([]string{"--layout", "nope"}, &out, &errOut, func(tea.Model) error { started = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatalf("err = %v, want an error naming nope", err)
	}
	if started {
		t.Fatal("started the UI after a failed layout switch")
	}
}

func TestNoArgsStartsUI(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	started := 0
	err := run(nil, io.Discard, io.Discard, func(tea.Model) error { started++; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("started %d times, want 1", started)
	}
}

func TestListLayoutsWithoutDataDir(t *testing.T) {   // Review Focus 5
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("CLACK_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	if err := run([]string{"--list-layouts"}, &out, &errOut, func(tea.Model) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("listing created the data dir")
	}
}

func TestLayoutFlagCreatesDataDir(t *testing.T) {   // Review Focus 5
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("CLACK_DATA_DIR", dir)
	if err := run([]string{"--layout", "qwerty-standard"}, io.Discard, io.Discard, func(tea.Model) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "stats.json")); err != nil {
		t.Fatalf("expected stats.json: %v", err)
	}
}
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `mise exec -- go test ./cmd/clack -v`
Expected: FAIL — `undefined: run`.

- [ ] **Step 3: Implement `run` and rewrite `main`**

`flag.NewFlagSet("clack", flag.ContinueOnError)` with `SetOutput(errOut)`; `layout := fs.String("layout", "", ...)`; `list := fs.Bool("list-layouts", false, ...)`. Parse `args`, then `layouts.All()` (error is fatal — the registry is embedded and tested). `--list-layouts` prints and returns. `--layout` resolves via `set.Get` (miss → error `%q is not a known layout; available: %s`), loads the store with `set.Default()`/`set.Get`, `store.SetLayout(d, id, p)`, `store.Save(d)`. Then `start(ui.New(set))`. `main` keeps its `fmt.Fprintln(os.Stderr, "clack:", err)` + `os.Exit(1)` shape and the `tea.WithAltScreen()` program.

- [ ] **Step 4: Run the tests to verify they pass**

Run: `mise exec -- go test ./cmd/clack -v`
Expected: PASS.

- [ ] **Step 5: Write the README section**

Replace the sentence "Other layouts and keyboard profiles are future work." in "Default layout" with a pointer to the new section, and add a `## Keyboard layouts` section after it covering: the four boards in a table (id, name, starting row); `--layout <id>` and `--list-layouts` with a short example; unlock progress is per board while WPM, accuracy and history are shared; adding a board means dropping `internal/layouts/data/<id>.yaml` in, rebuilding, and running `mise exec -- go test ./internal/layouts`; and the letters-only scope.

- [ ] **Step 6: Verify the whole thing**

Run: `mise exec -- go test ./... && mise exec -- go vet ./... && mise exec -- go build ./...`
Expected: all three succeed.

- [ ] **Step 7: Commit**

```bash
git add cmd/clack README.md
git commit -m "feat: select keyboard layouts with --layout and --list-layouts"
```
