# clack — Offline keybr-style Typing Trainer (Design)

**Status:** Approved design
**Date:** 2026-08-03
**Target:** A terminal typing trainer that emulates the keybr.com learning model — adaptive, per-key tracked, offline — built in Go with the charmbracelet stack. The same role octotype plays for monkeytype, but for keybr.

## Background & Motivation

The user is learning to touch type on a choc Corne v4.1 (42-key split, columnar stagger) with a Colemak-DH layout, working toward making it their daily driver for terminal-based development. keybr.com is the recommended web trainer, but it requires an internet connection. This project provides the same adaptive learning experience as a local TUI that runs anywhere.

## Scope

**In v1:**

- Adaptive lessons based on keybr's model: start with the most frequent English letters, generate word-shaped lesson text from a character-level phonetic model, weight text toward weak keys, unlock new letters once current keys are confident
- Per-key statistics (samples, errors, speed, derived confidence) persisted across sessions
- Two modes: *exercise* (adaptive weighting + current-key boost, the default) and *practice* (balanced weights over unlocked letters)
- Results screen with session stats and unlock notifications
- Progress screen with a per-key table
- Session history (bounded, last 50) — groundwork for future charts

**Explicitly deferred:**

- On-screen keyboard heatmap/diagram (a Corne-shaped one was considered; skipped for v1)
- Long-term charts/graphs
- Custom layouts (QWERTY/Dvorak switching) — v1 targets Colemak-DH content progression, but per-key stats are per-character and layout-agnostic
- Configuration file — settings live in the store file
- Sound, haptics, multi-user, network sync

## Architecture

```
cmd/clack/main.go        — entry point, debug logging, boot Bubble Tea
internal/engine/         — pure logic, no TUI imports (the testable core)
  stats.go               — KeyStats, SessionStats, WPM/accuracy math
  model.go               — character bigram model trained from embedded wordlist
  generator.go           — word-shaped text sampling restricted to unlocked letters
  lessons.go             — unlocked-letter set, confidence, unlock decisions
internal/ui/             — Bubble Tea + Lipgloss
  app.go                 — root model, screen routing (practice/results/progress)
  practice.go            — typing view + input handling
  results.go             — end-of-lesson summary
  progress.go            — per-key stats table
  styles.go              — all lipgloss styling in one place
internal/store/          — JSON persistence, atomic writes, XDG paths
internal/wordlist/       — go:embed'd common-words list (~5–10k words)
```

**Module:** `clack` (directory `clack` in the user's github workspace). Only Bubble Tea and Lipgloss as external UI dependencies; the engine has none.

**Key architectural rule:** the engine knows nothing about the terminal; the UI knows nothing about frequencies or unlocks. All state changes flow through one function:

```go
engine.ProcessKeystroke(stats, target, pressed) → (result, newText?)
```

This keeps the adaptive algorithm testable and tunable without touching UI code.

## Data Model

Per key (a–z):

```go
type KeyStats struct {
    Key      string
    Samples  int            // times this key was the current target char
    Errors   int            // wrong presses made against this key
    Elapsed  time.Duration  // time spent with this key as target → per-key speed
    Speed    float64        // rolling WPM for this key
}
```

Confidence per key is **derived**, not stored: a function of speed and error rate. A key is *confident* when it clears the target speed (default ~35 WPM) with a low error rate and has enough samples to be trusted.

Session stats (duration, chars typed, errors, WPM, accuracy) are computed per lesson and appended to a bounded history (last ~50 sessions). WPM is gross speed: `(correct chars / 5) / minutes`, reported alongside accuracy rather than folded into a net score.

**Store file:** JSON at `$XDG_DATA_HOME/clack/stats.json` (`~/.local/share/clack/` by default), containing per-key stats, settings (target speed, lesson length, initial letters, default mode), and session history. Written atomically (temp file + rename) at lesson completion — never on every keystroke.

## Text Generation

**Phonetic model:** at startup, train a character bigram model from the embedded wordlist — count how often letter *x* follows letter *y* within words, plus word-boundary probabilities (how words start/end). Roughly 26×26 floats; tiny and fast; nothing to compile.

**Word sampling:** generate a word of length 2–7 by sampling the first letter from the start-letter distribution, then each next letter from the bigram row of the previous letter, **restricted to the unlocked set** (out-of-set samples are re-sampled; fallback to uniform among unlocked). Words are joined with spaces to form lesson text. With a small unlocked set this produces keybr's feel (`alien real linen rare era`); as letters unlock, text becomes more varied and word-like.

**Letter weights:**
- *Base frequency:* English letter frequencies (keybr's order: `E N I A R L T O S U D ...`)
- *Adaptive boost:* each unlocked key's weight scaled by weakness — worse confidence → more practice; the single weakest unlocked key gets a strong "current key" boost

## Unlock Logic & Modes

**Unlock:** start with the top ~7 letters by frequency. A new letter unlocks when every unlocked key is confident (target speed reached, low error rate, min samples). Thresholds are exposed as tunable constants. Unlocking surfaces as a toast on the results screen ("Unlocked: S") and as more keys in the progress view. No explicit level UI.

**Modes** (toggle with `Tab`):
- *Exercise* (default): adaptive weights + current-key boost — the core keybr loop
- *Practice*: balanced weights over the unlocked set

## Typing Interaction

The keybr model: the cursor advances only on the correct character; a wrong press records an error on *that key*, renders the position red, and keeps the cursor put. No backspace — errors are visible and counted, keeping per-key accounting honest.

## UI Screens

1. **Practice screen** — header with mode, target, live WPM/accuracy; 2–3 lines of lesson text (typed-correct = normal, errors = red, current position highlighted, completed text scrolls up); footer hints (`Tab` mode, `ctrl+p` progress, `ctrl+c` quit). Bare letters a–z and space always type — commands live on Tab/ctrl+ keys so they never collide with unlocked letters. Lesson ends when the target length is typed.
2. **Results screen** — session WPM/accuracy/errors, top-3 worst keys, "Unlocked: X" toast if applicable. `enter` → next lesson, `ctrl+p` → progress. Stats saved on entry to this screen.
3. **Progress screen** — table of all keys: samples, error rate, speed, confidence, unlocked/locked. Esc/`p` back.

## Error Handling

- Typing input accepts only a–z and space; everything else falls through to app keybindings. Non-issue failures (unusual key events) are ignored.
- Resize just re-lays-out via Lipgloss.
- The unlocked set is always seeded, so the generator can never be asked for an empty alphabet.
- Corrupt or missing stats file → back it up to `stats.json.bak` and start fresh; never crash.

## Testing

The engine is the priority and is pure-function territory:

- **Generator:** property tests — every generated char is in the unlocked set; weights shift toward weak keys (inject weak stats → weak letters dominate output)
- **Unlock:** confident stats → next letter added; weak stats → no unlock
- **Stats math:** known keystroke sequences → exact WPM/accuracy/error-rate values
- **Store:** round-trip, corrupt-file recovery, atomic-write behavior
- **UI:** one or two `teatest` smoke tests (app boots, renders practice view); no pixel-perfect assertions

## Future (post-v1, not designed yet)

- Corne-shaped per-key heatmap (the defining feature for split-board users)
- Long-term charts from session history
- Custom layouts, additional modes, config file
