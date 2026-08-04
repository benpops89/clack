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
- `esc` — go back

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
unlocks as a group once the current keys are confident, followed by the bottom
row. Other layouts and keyboard profiles are future work.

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
5. When every unlocked key clears the target speed with ≤4% errors and ≥50
   samples, unlock the next physical row group.
