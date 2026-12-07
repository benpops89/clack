# clack

An offline, keybr-style touch-typing trainer for the terminal. Built with Go and Bubble Tea.

Clack currently targets learning **Colemak-DHm on a Corne**. It starts with all
ten home-row letters, uses short tokens to reduce the initial cognitive load,
draws real words and corpus-derived pairs from the embedded word list, and
weights practice toward the keys you're weakest on. All state lives locally —
no internet required.

## Install

    go install ./cmd/clack

## Usage

    clack

Keys:

- `ctrl+l` — cycle token length: bigrams → short → normal
- `Tab` — toggle exercise/practice weighting
- `ctrl+p` — key progress
- `ctrl+c` — quit
- `enter` — next lesson (results screen)
- `esc` — back to the hub

## Landing screen

clack opens on a hub: the banner, a one-line blurb, a five-row menu, and a
single muted status line. The five rows are:

- `start lesson` — begin a lesson with the current settings
- `layout` — open the board picker: choose a board, see how many of its rows are
  unlocked. `enter` selects, `esc` goes back
- `settings` — open the settings sub-view: token length and weighting. `←`/`→`
  changes the value (saved immediately), `esc`/`enter` goes back
- `progress` — key progress, same as `ctrl+p`
- `quit` — leave clack

`↑`/`↓` move between rows, `enter` selects, and `q` quits.

The muted status line under the menu shows `board · row · recency`, e.g.
`colemak-dhm-corne · home row · yesterday`. Charts and sparklines are gone; the
hub is menu-first.

`esc` from practice abandons the current lesson without saving; `esc` from the
results screen returns to the hub. The practice and results footers name it.

Typing: letters a–z and space. The cursor advances only on the correct key;
wrong presses are counted against the key you should have pressed and remain
visible in red after correction.

## Default layout

The built-in profile is `colemak-dhm-corne`:

```text
Top:    q w f p b   j l u y
Home:   a r s t g   m n e i o
Bottom: z x c d v   k h
```

All ten home-row letters (`arstgmneio`) are initially available. The top row
unlocks as a group once the newest row has proven itself, followed by the
bottom row. This is the default board; see [Keyboard
layouts](#keyboard-layouts) for the others.

## Keyboard layouts

clack ships four boards. Each starts with its home row unlocked and expands from
there:

| id | name | starting row |
| --- | --- | --- |
| `colemak-dhm-corne` | Colemak-DHm · Corne | `arstgmneio` |
| `colemak-standard` | Colemak | `arstdhneio` |
| `dvorak-standard` | Dvorak | `aoeuidhtns` |
| `qwerty-standard` | QWERTY | `asdfghjkl` |

`--list-layouts` prints them, marking the default with `*`:

```text
  colemak-standard	Colemak
* colemak-dhm-corne	Colemak-DHm · Corne
  dvorak-standard	Dvorak
  qwerty-standard	QWERTY
```

`--layout <id>` switches boards, saves the choice, and starts clack on that
board:

    clack --layout dvorak-standard

Unlock progress is tracked per board, so switching back to a board resumes the
row you had reached there. Speed, accuracy and history are shared across every
board.

To add a board, add `internal/layouts/data/<id>.yaml` to the registry with its
id, name, rows, initial keys and unlock groups. Rebuild, then run
`go test ./internal/layouts` to check it.

Layouts map letters only. clack trains the keys a–z plus space, and does not
type digits or punctuation.

## Unlock requirements

The gate is a **pacing** mechanism: it prevents a difficulty cliff rather than
enforcing mastery. Weakness weighting (below) does the mastery work, so the
conveyor keeps moving.

Evaluated after every lesson in exercise mode. The **newest row** is the group
being tested; **older keys** are everything already unlocked before it.

**Fast path** unlocks the next row when both hold:

- at least **80% of the newest row** is confident (8 of 9 top-row keys, 6 of 7
  bottom-row keys) — so one or two struggling keys cannot veto the row
- **no regression in older keys**: all have ≥50 samples, ≥20 wpm, and ≤10% errors

**Backstop** unlocks the next row after **10 lessons** without an unlock, provided
every key in the newest row meets the loose floor (≥50 samples, ≥20 wpm, ≤10%
errors). It guarantees movement without bulldozing a genuinely broken key.

A key is **confident** at ≥50 samples, ≤4% errors, and speed at or above the
target (default 35 wpm). Pass `ctrl+p` to see the live gate status, e.g.
`gate: qwfpbjluy needs 8/9 confident · 7/9 now · backstop in 6 lessons`.

Per-key idle time is capped at 5 seconds per keystroke, so pausing mid-lesson
does not drag a key's measured speed down.

## Token lengths

- `bigrams` — actual two-letter words plus corpus-derived adjacent pairs
- `short` — real words/tokens of length 2–4
- `normal` — real words of length 3–8

`bigrams` is the default. Press `ctrl+l` to cycle modes; the setting is saved
immediately. Automatic difficulty progression is planned for a future version.

## Data

Stats live in `$XDG_DATA_HOME/clack/stats.json` (default
`~/.local/share/clack/`). Override the directory with `CLACK_DATA_DIR`.
Settings include target speed (default 35 wpm), lesson length (default 300
characters), layout profile, token mode, weighting mode, and unlocked keys.

## Word list

Lesson content uses [dwyl/english-words](https://github.com/dwyl/english-words)
(Unlicense / public domain), embedded in the binary and filtered to lowercase
words of length 2–8.

## How it adapts

1. Start with the Colemak-DHm home row and short tokens.
2. Filter corpus content to letters in the current unlocked set.
3. Sample tokens with probability weighted by per-key weakness (exercise mode)
   or base frequencies (practice mode).
4. Track per-key samples, errors, and speed; persist after every lesson.
5. When the newest row clears the unlock gate (see above), unlock the next
   physical row group.
