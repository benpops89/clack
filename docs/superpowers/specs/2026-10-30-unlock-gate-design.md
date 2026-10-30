# Unlock Gate Redesign

**Status:** Approved design
**Date:** 2026-10-30
**Supersedes:** the all-keys gate described in `2026-08-04-colemak-dhm-onboarding-design.md`

## Decision

The unlock gate is a **pacing gate**, not a mastery gate. Its only job is to prevent a difficulty cliff; mastery is enforced by the existing weakness weighting, which already scales practice toward weak keys. The conveyor must keep moving.

## Problems With the Previous Gate

1. **Compounding bar.** After the top row unlocked, the bottom-row gate required all 19 keys to be confident.
2. **One key could veto the whole row.** A single clumsy key blocked ten good ones.
3. **Unfair measurement.** Per-key `Elapsed` accrued wall-clock time including pauses and idle time, so one interruption permanently dragged a key's lifetime speed down — and the gate reads lifetime speed.

## Gate Rules

Evaluated at lesson completion, in exercise mode only. Let:

- **G** = the newest unlocked group (initially the home row)
- **R** = all older unlocked keys
- `lessons_since_unlock` = persisted counter, reset to 0 whenever a group unlocks

**Fast path** — both required:

- **G:** at least 80% of the group is confident, i.e. `ceil(0.8 × len(G))` keys meeting `IsConfident` (8 of 9 top-row keys, 6 of 7 bottom-row keys)
- **R:** no regression — every older key has ≥50 samples, ≥20 wpm, and ≤10% errors

**Backstop path** — when `lessons_since_unlock ≥ 10`:

- every key in **G** meets the loose floor (≥50 samples, ≥20 wpm, ≤10% errors)

`CanUnlock = fastPath || backstop`.

The backstop guarantees forward motion after ten lessons but still refuses to unlock when a key is genuinely broken, rather than merely slow.

## Consequences

- The bar stays roughly constant (~9 keys, then ~7) instead of growing to 15-of-19.
- The home row is never re-certified; weighting keeps it sharp.
- One or two struggling keys in the newest group cannot stall progression.

## Supporting Changes

1. **Cap idle time** — each keystroke contributes at most 5 seconds to a key's `Elapsed`, so pauses do not poison per-key speed.
2. **Persist `lessons_since_unlock`** in settings, incremented on every completed lesson and reset on unlock.
3. **Progress screen shows gate status** — e.g. `top row: 7/9 confident · unlock in ≤3 lessons` — so "why haven't I unlocked?" is always answerable.
4. **README documents the unlock requirements.**

## Constants

```go
GroupConfidentRatio = 0.8   // ceil of this fraction must be confident
LooseMinWPM         = 20.0
LooseMaxErrorRate   = 0.10
BackstopLessons     = 10
MaxKeyElapsed       = 5 * time.Second
```

Unchanged: `MinSamples = 50`, `MaxErrorRate = 0.04`, `TargetWPM = 35`.
