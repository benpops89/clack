# clack

An offline, keybr-style touch-typing trainer for the terminal. Built with Go and Bubble Tea.

Clack adapts to you the way keybr.com does: it starts with the most frequent
letters, draws lesson text from real English words composed only of your
unlocked letters, weights words toward the keys you're weakest on, and
unlocks new letters as your current keys reach your target speed with few
errors. All state lives locally — no internet required.

## Install

    go install ./cmd/clack

## Usage

    clack

Keys:

- `Tab` — toggle exercise/practice mode
- `ctrl+p` — key progress
- `ctrl+c` — quit
- `enter` — next lesson (results screen)
- `esc` — go back

Typing: letters a–z and space. The cursor advances only on the correct key;
wrong presses are counted against the key you should have pressed.

## Data

Stats live in `$XDG_DATA_HOME/clack/stats.json` (default
`~/.local/share/clack/`). Override the directory with `CLACK_DATA_DIR`.
Settings: target speed (default 35 wpm), lesson length (default 300 chars),
mode, and unlocked letters.

## Word list

Lesson text is generated from a character bigram model trained on
[dwyl/english-words](https://github.com/dwyl/english-words) (Unlicense /
public domain), filtered to lowercase words of length 3–8.

## How it adapts

1. Filter the embedded word list to words composed only of unlocked letters.
2. Sample words with probability weighted by per-letter weakness (exercise
   mode) or base frequencies (practice mode) — weak keys attract practice.
3. Track per-key samples, errors, and speed; persist after every lesson.
4. When every unlocked key clears the target speed with ≤4% errors and ≥50
   samples, the next most frequent letter unlocks.
