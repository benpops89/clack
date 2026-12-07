# Multiple Keyboard Layouts

**Status:** Draft design, awaiting owner approval
**Date:** 2026-12-07
**Related:** `2026-08-04-colemak-dhm-onboarding-design.md`,
`2026-10-30-unlock-gate-design.md`, `2026-10-30-landing-screen-design.md`

## Why

clack teaches exactly one board. `engine.DefaultLayout()` is a Go literal, and
`store.Normalize` force-resets `layout_id` to it on every load, so a second
layout cannot exist even by hand-editing JSON. Several people will use one
install, and they will not all type on Colemak-DHm Corne. The first release
ships four boards: Colemak-DHm on a Corne, and standard-row QWERTY, Colemak and
Dvorak.

This shard makes layouts data: YAML files compiled into the binary, picked at
startup, each with its own unlock progress. It deliberately adds no new screens
— the dashboard project (later) adds the layout picker row, and will call the
same setter this shard introduces.

## Goals

- Several layouts ship in the binary, authored as YAML, validated at load.
- The active layout persists and can be chosen without editing JSON.
- Unlock progress is per layout: switching boards starts at that board's
  initial row, and switching back resumes that board's progress.
- Existing on-disk progress survives the upgrade with no data loss.
- Adding a layout is: drop a YAML file in, rebuild, run the tests.

## Non-goals

- Users. Per-user storage, a user picker, and migration into user directories
  are the next project, and this schema should not have to change for it.
- A layout picker screen or menu row. That belongs to the dashboard.
- Resuming an interrupted lesson. Decided: mid-lesson state is never
  persisted; "resume" means a fresh lesson under the same settings.
- Layouts loaded from disk at runtime (`$XDG_CONFIG_HOME`). The loader is
  built on `fs.FS` so this is a change of source later, not a rewrite.
- Non-letter keys, thumb keys, layers, numbers and punctuation. Configs
  describe the letters `a`–`z` only, as the engine does today.
- Per-layout statistics or history.

## Anti-goals

- Making the engine depend on YAML, or on any new dependency.
- A second navigation model or temporary in-app switcher that the dashboard
  later replaces.
- Splitting stats per layout. It would duplicate history and charts, and the
  next project splits storage by user, not by layout.

## Constraints

- Go 1.24.2, stdlib `flag` for CLI options.
- `internal/engine` stays dependency-free; YAML parsing lives elsewhere.
- One new dependency: `gopkg.in/yaml.v3`.
- The TUI is alt-screen and keyboard-only; nothing here adds a screen.
- Existing data at `<data dir>/stats.json` must load and migrate, and the next
  explicit save must write only the new schema.

## Approaches Considered

**A. Plumbing only — chosen.** Embedded YAML, a registry, per-layout unlock
progress, and a `--layout` flag. No UI work. The dashboard later exposes the
same setter, so nothing is thrown away.

**B. Plumbing plus a temporary `ctrl+k` switcher.** Faster to click, but it is
UI the dashboard replaces, and a second navigation model kept in step with the
existing `←`/`→` menu rows.

**C. Separate stats file per layout.** Cleanest isolation, but duplicates
history and charts, and splits on the wrong axis: the next project splits by
user.

A was chosen because the thing this shard must produce is the data model:
a profile registry plus unlock state that follows the layout.

## Design

### Config files

`internal/layouts/data/*.yaml`, embedded with `go:embed`. One file per board,
named after its id.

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

A config fuses a board with a letter arrangement: there is no separate board
shape type. The row halves are the only board-specific data the app uses, and
the engine sees letters only, so splitting the two axes waits for a heatmap.

- `rows` preserves the physical left/right split, for the future heatmap.
- `initial` must equal the first unlock group (the row you start on).
- Unlock groups are ordered; each is a set of letters drawn from the rows.
  Mapping one group per physical row is the norm, not a requirement.
- `unlock_groups` must together cover every letter in `rows`, exactly once.

A file is decoded into a private DTO and mapped onto `engine.LayoutProfile`, so
the engine type carries no serialization tags.

### Layouts that ship

Four files land in `internal/layouts/data/`. Each row is split 5/5 across the
halves where the row allows it, so `rows` still describes left and right hand.

| id | name | rows (left / right) | initial |
|---|---|---|---|
| `colemak-dhm-corne` | Colemak-DHm · Corne | `qwfpb`/`jluy`, `arstg`/`mneio`, `zxcdv`/`kh` | `arstgmneio` |
| `qwerty-standard` | QWERTY | `qwert`/`yuiop`, `asdfg`/`hjkl`, `zxcv`/`bnm` | `asdfghjkl` |
| `colemak-standard` | Colemak | `qwfpg`/`jluy`, `arstd`/`hneio`, `zxcvb`/`km` | `arstdhneio` |
| `dvorak-standard` | Dvorak | `pyfgc`/`rl`, `aoeui`/`dhtns`, `qjkxb`/`mwvz` | `aoeuidhtns` |

Unlock groups are one per row, in table order: home, top, bottom. The standard
boards have no DHm, and their home rows carry a different ten or nine letters,
which the config expresses without engine changes. The gate's thresholds are
group-size relative (80% of the newest row, `ceil`), so 7-, 9- and 10-key rows
need no tuning.

### Registry

New package `internal/layouts`:

```go
const DefaultID = "colemak-dhm-corne"

type Set struct{ /* by id, sorted list */ }

func All() (Set, error)                                  // NewFS(embedded files)
func NewFS(fsys fs.FS) (Set, error)                      // the seam; exported
func (s Set) Get(id string) (engine.LayoutProfile, bool)
func (s Set) Default() engine.LayoutProfile              // panics only if All() lied
func (s Set) List() []engine.LayoutProfile               // sorted by Name
```

`All()` validates every file and returns one error naming the file and the
reason. A test asserts `All()` succeeds, so an invalid config fails CI rather
than a user's startup. Startup treats the error as fatal.

`NewFS` is exported so tests outside the package can build a set from
`fstest.MapFS`; `embed.FS` is the only production source.

Validation rules — the existing `LayoutProfile.Validate` plus:

- `id`, `name`, `initial` non-empty; at least one row; no entirely empty row.
- File name matches `id`.
- No two files share an `id`.
- Every letter is `a`–`z`; no duplicates across rows.
- `initial` equals `unlock_groups[0]`; groups cover the alphabet exactly once.

`engine.DefaultLayout()` and `engine.ProfileForID()` are deleted. Engine tests
build a local fixture profile so `internal/engine` never imports
`internal/layouts`.

### Storage

`store.Settings` gains a per-layout map and loses the two flat fields. File
version goes 2 → 3.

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
}
```

`store` does not import `internal/layouts`; it takes the registry as data:

```go
type ProfileLookup func(id string) (engine.LayoutProfile, bool)

func DefaultData(defaultProfile engine.LayoutProfile) *Data
func Load(defaultProfile engine.LayoutProfile, lookup ProfileLookup) (*Data, error)
func Normalize(d *Data, defaultProfile engine.LayoutProfile, lookup ProfileLookup) bool
```

`Load` normalizes on every path that returns data: a missing or corrupt file
returns `DefaultData` and then normalizes it, so a fresh install has a real
`layout_id` and a seeded `Progress` entry before the first save. The corrupt
path keeps its existing `.bak` backup behaviour.

Accessors on `*Data`, so the UI never indexes the map directly:

```go
func (d *Data) LayoutProgress() LayoutProgress        // active layout's entry
func (d *Data) SetLayoutProgress(p LayoutProgress)
func SetLayout(d *Data, id string, p engine.LayoutProfile) bool  // activate + seed
```

### Migration

A version 2 file has `settings.unlocked` and `settings.lessons_since_unlock`
and no `progress`. `Settings.UnmarshalJSON` decodes legacy fields into
unexported fields; `Normalize` folds them into `Progress[d.Settings.LayoutID]`,
then clears them. They are never written back, so a re-save emits only the new
schema. Marshal stays the default, since the legacy fields are unexported.

**Where migration is written.** `Load` never writes. Migration happens in
memory, and the file is rewritten only by an existing explicit save: lesson
completion, a settings change, or `--layout`. Launching the app does not touch
the user's file, and no save error path is added to startup.

`Normalize` order:

1. `Version < 3` → set 3.
2. Resolve `LayoutID`: if empty or unknown to `lookup`, fall back to the
   default profile's id. Unknown means *not in the registry*, not merely
   "not the default" — that check is what made a second layout impossible.
3. Ensure `Progress` is non-nil; fold legacy fields into the active entry.
4. For every entry whose id resolves, reset `Unlocked` to that profile's
   initial keys when it is not a valid unlock prefix. Entries for unknown ids
   are left untouched, so a removed config that is restored later keeps its
   progress.
5. Seed the active entry from its profile's initial keys when absent.
6. Keep the existing token-mode rule.

### Switching and stats

`store.SetLayout` changes `LayoutID`, seeds the target entry from that board's
initial keys when absent, and reports whether anything changed so the caller
saves. Switching never touches key statistics or history: `KeyStats` describe
letters typed, not fingers used, and the trainer only ever displays letters.
Charts, WPM and history therefore carry across boards; only unlock progress is
per board.

### CLI

`cmd/clack/main.go` parses options before starting Bubble Tea:

- `--layout <id>` — make that layout active and save. Unknown id prints the
  available ids to stderr and exits non-zero.
- `--list-layouts` — print `id<TAB>name` per layout, default marked, and exit 0.

`ui.New` takes the loaded `layouts.Set` so the app and its tests share one
registry:

```go
func New(set layouts.Set) tea.Model
```

Screens are otherwise untouched: `Model.profile` is resolved from the set at
`New`, and landing, practice, progress and results read it as they do now.

## Testing

- `layouts`: embedded files all decode and validate; the four shipped ids are
  present and exactly those four; ids unique; file names match ids; default
  present; `List` sorted; unknown id misses; invalid
  fixtures (missing initial, duplicate letter, empty group, uncovered letter,
  duplicate id, bad YAML) are rejected with the file named.
- `store`: a version 2 JSON fixture migrates in memory to `progress`, and a
  save-then-load round-trip contains no legacy keys and no writes on load;
  defaults are normalized for a fresh install and for a corrupt file;
  per-layout isolation (unlock on one board, switch, see initial keys, switch
  back, see progress); unknown `layout_id` falls back without deleting other
  entries; an invalid prefix resets only its own entry; v3 round-trip.
- `ui`: `New` honours a persisted non-default layout from the shipped set
  (e.g. `dvorak-standard`); invalid YAML fixtures go through
  `layouts.NewFS(fstest.MapFS{...})`; existing tests updated for the new
  signatures; no behaviour change on the landing screen.
- `cmd`: flag parsing via a small `run(args, …) error` seam — `--layout`
  persists, unknown id errors, `--list-layouts` prints and exits.

## Documentation

README gains a "Keyboard layouts" section: the four shipped boards,
`--layout`, `--list-layouts`, per-layout unlock progress versus shared
statistics, the YAML shape, and the rebuild-to-add step. It notes the
letters-only scope.

## Left to the Builder

- Exact wording of validation and CLI error messages.
- Whether `--layout` and `--list-layouts` use `flag` directly or a tiny parser
  struct, and the exact `run` seam for tests.
- Fixture profiles used by engine and UI tests.
- Whether `engine.NextUnlockGroup` (already marked deprecated) is deleted now
  that `EvaluateGate` is the only caller; keeping it is acceptable.
- Display order and formatting of `--list-layouts`.
