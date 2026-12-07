# Start Screen Design

**Status:** Draft design, awaiting owner approval
**Date:** 2026-12-07
**Related:** `2026-10-30-landing-screen-design.md` (the screen this
replaces), `2026-12-07-keyboard-layouts-design.md` (the board registry it uses)

## Why

The hub that shipped in October is a stats page with a menu attached: banner,
two sparklines, a learning block whose wording needs the README, three menu
rows, and no key hints anywhere. The owner's complaint is that opening clack
should feel like opening a Neovim dashboard — a few things to do — not like
reading a report.

Two things changed since: layouts are now a real registry, so the hub can offer
board switching; and resuming was settled as "fresh lesson, same settings", so
the hub never has to persist mid-lesson state.

## Goals

- The hub is a menu of actions with visible key hints.
- Board switching is available from the hub, using the existing
  `store.SetLayout` + save.
- Lesson setup (token length, weighting) moves one level down, behind
  `settings`, rather than disappearing.
- Exactly one muted status line answers "where am I".
- No line the hub renders is wider than the terminal; narrow terminals show
  less, never wrapped text.
- Every screen's footer names the way back.

## Non-goals

- Users, per-user storage, or a users row.
- A help screen. `help` waits until there is more to say than the footers.
- Mid-lesson resume, or any change to what `start` does.
- Redesigning the charts or keeping them elsewhere. They leave the app with
  this change; `best`/`avg` are gone with them.
- Per-board gate semantics (shared per-letter stats still gate a newly
  switched board). Documented, not changed here.

## Approaches Considered

How much status the hub itself carries:

**A. One muted line — chosen.** `board · row · recency` under the menu.
Answers "where am I" without the screen becoming a stats page; the gate
detail already lives on the progress screen.

**B. A status block without charts.** Rows unlocked, gate progress, best/avg
wpm. More informative, but it rebuilds the thing being removed.

**C. No status at all.** Cheapest, but the owner's first request was to see
current status on opening.

Where the lesson setup lives:

**1. Inline rows on the hub.** Preserves today's `←`/`→` behaviour, six rows.
Rejected: the hub is meant to be short, and six rows with values is the
current screen.

**2. Practice only (`ctrl+l`, `Tab`).** Rejected: hides two settings entirely.

**3. A `settings` view one level down — chosen.** Hub stays five rows, nothing
is lost, and the pattern generalises when users arrive.

## Design

### Views

`screenLanding` gains a sub-view, not a new screen constant:

```go
type landingView int
const (
    viewMenu landingView = iota
    viewSettings
    viewLayouts
)

type landingState struct {
    view   landingView
    cursor int
}
```

`Model.screen` stays as it is, so `prevScreen`, `ctrl+p` round-trips and the
existing routing are untouched. `esc` in `viewSettings`/`viewLayouts` returns
to `viewMenu`; `esc` on `viewMenu` still does nothing.

### Menu

```text
  ████ █    ████ ████ █  █
  █    █       █ █    █ █
  █    █    ████ █    ██
  █    █    █  █ █    █ █
  ████ ████ ████ ████ █  █

  a terminal trainer for learning a keyboard layout

  › start lesson
    layout        colemak-dhm-corne
    settings
    progress
    quit

  colemak-dhm-corne · home row · 3 days since last session
                                          ↑↓ move · enter select · q quit
```

- Five rows, fixed order: `start lesson`, `layout`, `settings`, `progress`,
  `quit`. Only `layout` shows a value; the others are verbs.
- The status line is `Styles.footer` (muted), one line, centred under the
  menu. Footer hint line sits under it, right-aligned when the terminal is
  wide enough for both.
- Copy: `<board id> · <row state> · <recency>`. Row state names the row being
  trained, which the gate's newest group already identifies: `home row` with
  one group unlocked, `top row` with two, `all rows unlocked` with three. There
  is no `bottom row` state — with three unlock groups, clearing the top row is
  what unlocks the bottom row, so the third state is "finished". Recency is
  `today`, `yesterday`, `N days ago`, or `no sessions yet` when history is
  empty.
- No charts, no `best`/`avg`, no sessions count.

### Settings view

```text
  settings

  › token length   bigrams
    weighting      exercise

  ←→ change · esc back
```

`↑`/`↓` move, `←`/`→` cycle the value and save immediately (existing
`store.Save` behaviour), `esc` and `enter` return to the menu. Values are read
from and written to `store.Settings`, never held in UI state.

### Layout view

```text
  layout

  › * colemak-dhm-corne    Colemak-DHm · Corne   home row 2/3
      colemak-standard     Colemak              not started
      dvorak-standard      Dvorak              home row 1/3
      qwerty-standard      QWERTY              not started

  enter select · esc back
```

`↑`/`↓` move, `enter` calls `store.SetLayout(d, id, profile)`, saves, and
returns to the menu with the new board as the `layout` row's value. `esc`
cancels. The `*` marks the active board.

Selecting a board must also re-resolve the model's active profile: today
`New` reads `layouts.Set` once and discards it. `Model` therefore keeps the
`Set` in a new field, and the picker sets `m.profile` to the chosen profile
after saving. Without that, the menu would show the new board while
`startLesson`, `unlockedKeys` and the progress screen kept using the old one.

The right-hand column reads the board's own `Settings.Progress` entry: `2 of 3
rows` when one exists, `not started` when it does not. Because `SetLayout`
seeds an entry on selection, a board visited once and never trained shows
`1 of 3 rows` rather than `not started` — truthful, and it avoids adding
per-board sample counts, which the layouts spec rules out.

### Small terminals

- `width < 60` or `height < 20`: hide the banner.
- `width < 50`: also hide the blurb and the status line.
- `height < 12`: hide the status line.
- The menu, `settings` and `layout` rows always render.
- Every line is truncated to the terminal width with `…` rather than allowed
  to wrap. This is the bug that makes the current hub wrap at 50 columns.

### Navigation summary

| Screen / view | Keys |
|---|---|
| Menu | `↑↓` move, `enter` activate |
| Settings | `↑↓` move, `←→` change (saved), `esc`/`enter` back |
| Layouts | `↑↓` move, `enter` select and save, `esc` back |
| Practice | unchanged, plus the footer names `esc hub` |
| Results | unchanged, plus the footer names `esc hub` |

Landing-wide, in every one of the three views: `ctrl+c` quits, `q` quits, and
`ctrl+p` opens the progress screen. Returning from progress preserves the view
it was opened from, since `prevScreen` is unchanged by sub-views. `q` is new
and is never bound in practice, where it is a typing key.

### Removals and adjacent fixes

- Delete `internal/ui/chart.go`, `internal/ui/chart_test.go`, and the
  `statsBlock`/`summarize`/`sparkline`/`sparklineWidth` references, plus
  `TestLandingViewShowsBlocks`' chart expectations.
- Practice header: `target %d` means lesson length and reads as target wpm
  next to live wpm. Render `%d chars` instead.
- Practice and results footers gain `esc hub` (the README already documents
  it; the screens never did).

## Testing

- Menu: cursor wraps at both ends; `enter` on each row routes to the right
  action (`start` → practice, `layout` → `viewLayouts`, `settings` →
  `viewSettings`, `progress` → progress screen, `quit` → `quit` cmd); `q`
  and `ctrl+c` quit from the menu and from both sub-views; `ctrl+p` opens
  progress from a sub-view and returns to that same sub-view.
- Settings: values cycle in both directions, write through to `Settings` and
  persist; `esc`/`enter` return to the menu; view state resets when
  re-entered.
- Layouts: picker lists all four boards with `*` on the active one; `enter`
  switches `layout_id`, seeds that board's progress and persists it; the menu's
  `layout` value reflects the switch; `esc` changes nothing; switching to a
  board keeps the other board's progress; after switching, a started lesson
  draws only that board's unlocked letters (`m.profile` was re-resolved).
- Layouts column: a board with no `Settings.Progress` entry reads `not
  started`; an entry with one group unlocked reads `1 of 3 rows`.
- Status line: with history (recency text), without history (`no sessions
  yet`), and for each reachable row state (`home row`, `top row`, `all rows
  unlocked`).
- Width: no rendered line exceeds the terminal width at 40, 50 and 80 columns;
  banner hidden below 60 wide; status hidden below 50 wide.
- Footers: practice and results mention `esc`; practice header contains
  `chars` and not `target`.
- Regression: existing `TestEscFromPracticeReturnsToLanding`,
  `TestEscFromResultsReturnsToLanding`, `TestProgressBackReturnsToResults`,
  `TestNewHonoursPersistedLayout` still pass unchanged.

## Documentation

README's "Landing screen" section is rewritten: five rows, the two sub-views,
`q`, the status line, and the fact that charts are gone. The "Unlock
requirements" section keeps its gate wording.

## Left to the Builder

- Exact truncation helper and its use (one function, applied to every rendered
  line).
- Whether the footer hint sits under or beside the status line at wide widths.
- Column widths in the layout picker and the exact "rows unlocked" phrasing.
- Recency wording for older than a week (`9 days ago` is acceptable).
- Names of the new style fields, if any beyond `footer`/`title`/`current`.
