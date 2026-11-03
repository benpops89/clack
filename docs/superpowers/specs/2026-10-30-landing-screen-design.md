# Landing Screen Design

**Status:** Approved design
**Date:** 2026-10-30
**Related:** `2026-08-04-colemak-dhm-onboarding-design.md`, `2026-10-30-unlock-gate-design.md`

## Goal

Add a landing screen ("hub") that opens when clack starts. It shows the app banner, progress charts, current learning state, and lesson setup, so the user can see where they are and start the right kind of practice in one screen.

## Scope

**In scope:** landing screen UI, sparkline charts from existing session history, lesson setup menu, hub navigation flow.

**Explicitly deferred:** multiple users. Changing user requires per-user storage paths, migration, a user picker, and isolated unlock progress per user. That is a separate sub-project with its own spec. The landing screen is built for a single user; adding a user slot later should not require redesigning it.

## Architecture

One file per screen, following the existing pattern:

```text
internal/ui/landing.go   — landing state, update, view
internal/ui/chart.go     — pure chart maths: sparkline(), summarize()
internal/ui/banner.go    — static "clack" ASCII banner
internal/ui/app.go       — boot to landing; screenLanding in routing
internal/ui/practice.go  — esc abandons lesson → landing
internal/ui/results.go   — esc → landing
```

`landingState` holds only UI-local state so `app.go` stays lean:

```go
type landingState struct {
	cursor int // selected menu row
}
```

Lesson values are not duplicated in the landing state; they are read from and written to `m.data.Settings` (`TokenMode`, `Mode`), which is already persisted.

`chart.go` has no TUI dependencies and is unit-testable in isolation:

```go
// sparkline renders values as ▁▂▃▄▅▆▇█ scaled to the value range.
func sparkline(values []float64, width int) string

// summarize computes best, average and count over session history.
func summarize(history []engine.SessionStats) headline
```

## Layout

Vertically centered, top to bottom:

```text
  ██████╗██╗      █████╗  ██████╗██╗  ██╗
 ██╔════╝██║     ██╔══██╗██╔════╝██║ ██╔╝
 ██║     ██║     ███████║██║     █████╔╝
 ██║     ██║     ██╔══██║██║     ██╔═██╗
 ╚██████╗███████╗██║  ██║╚██████╗██║  ██╗
  ╚═════╝╚══════╝╚═╝  ╚═╝ ╚═════╝╚═╝  ╚═╝

  wpm  ▂▃▄▃▅▆▅▇█▆▇▇█   best 62 · avg 41
  acc  ██▇██▆▇███▇██    best 99% · avg 96% · 18 sessions

  home row 1/3 · gate: qwfpbjluy 7/9 confident · backstop in 6
  focus: g

  › token length   bigrams
    weighting      exercise
    start lesson
```

### Chart block

- Sparklines show the last 20 sessions, oldest to newest, newest at the right edge.
- `best` and `avg` are computed over all stored history (up to 50 sessions), so "best ever" does not change when the window slides.
- Fewer than two sessions: the sparkline area shows `not enough sessions yet` instead of a misleading single bar.
- Accuracy is plotted as a percentage (0–100) so its scale is independent of WPM.

### Learning state

- `home row 1/3` is rows unlocked, derived from the profile's unlock groups.
- The gate line reuses `LayoutProfile.EvaluateGate`; when every row is unlocked it reads `all rows unlocked`.
- `focus` is the weakest unlocked key by confidence — the same key the weighting already boosts.

### Menu

- `›` marks the cursor; the selected row is highlighted.
- `←`/`→` cycle the value on `token length` and `weighting`; no-op on `start lesson`.
- Values are read directly from persisted settings, so the screen always reflects stored state.

### Small terminals

- width < 60 or height < 20 → hide the banner.
- height < 12 → hide the learning-state block.
- The menu always renders; content is never pushed off-screen.

## Navigation

| Context | Key | Action |
|---|---|---|
| Landing | `↑`/`↓` | move cursor between rows |
| Landing | `←`/`→` | change the selected row's value; saved immediately |
| Landing | `enter` | start a lesson |
| Landing | `ctrl+p` | key progress |
| Landing | `ctrl+c` | quit |
| Practice | `esc` | abandon lesson → landing |
| Practice | `ctrl+l` / `Tab` | existing shortcuts, unchanged |
| Results | `enter` | next lesson |
| Results | `esc` | landing |

`esc` does nothing on landing, so `ctrl+c` remains the only quit path there.

Boot goes to landing instead of straight into practice.

## Edge Cases

- **Abandoned lessons leave no trace.** The runner mutates a cloned `KeyMap`, so `esc` from practice persists nothing. This matches the existing "save at lesson completion" rule.
- **Flattened sparkline.** If all plotted values are equal, min-max scaling divides by zero; render mid-height bars.
- **Empty or single-session history.** Placeholder text, never a broken chart.
- **Resize.** Landing recomputes chart width and block visibility on `WindowSizeMsg`.
- **Progress round-trip.** The existing `prevScreen` field means `ctrl+p` returns to landing, practice, or results depending on where it was opened.

## Testing

- `chart_test.go` — sparkline width and length, min-max scaling, identical values, empty input; `summarize` best/average/count.
- `landing_test.go` — cursor wraps at both ends; value cycling writes through to `Settings` and persists; `enter` starts a lesson; `esc` from practice and results lands on landing; progress opened from landing returns to landing.
- `smoke_test.go` — boot renders the banner and menu.

## Documentation

README gains a "Landing screen" section covering the hub flow and its keys.

## Deferred

- Multiple users and per-user storage
- Custom layouts and additional keyboard profiles
- Automatic difficulty progression
