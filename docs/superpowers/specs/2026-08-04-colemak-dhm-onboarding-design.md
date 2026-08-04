# Colemak-DHm Corne Onboarding Design

**Status:** Approved design, pending written-spec review
**Date:** 2026-08-04
**Related:** `docs/superpowers/specs/2026-08-03-clack-typing-trainer-design.md`

## Goal

Make clack effective for learning a completely new keyboard layout by making Colemak-DHm on a Corne the built-in default profile, starting with short tokens and the physical home row rather than English-frequency unlock order.

Generic layout and keyboard-file support is explicitly deferred, but the internal boundary should make those future additions possible without rewriting the adaptive engine.

## User Experience

The default profile is:

```text
Profile ID: colemak-dhm-corne

Top:    q w f p b   j l u y
Home:   a r s t g   m n e i o
Bottom: z x c d v   k h
```

Only alphabetic keys are included in this iteration. Punctuation, numbers, thumb keys, and additional Corne layers remain deferred.

### Initial and Unlock Groups

All ten home-row letters are available immediately:

```text
arstgmneio
```

The profile unlocks the remaining alphabet in physical-row groups:

1. Home row: `arstgmneio` — initially available
2. Top row: `qwfpb jluy` — unlocked as one group after the home row is confident
3. Bottom row: `zxcdvkh` — unlocked as one group after the current set is confident

Spaces remain available as separators but are not part of the layout unlock groups.

Confidence uses the existing thresholds: every key in the current unlocked set must have at least 50 successful samples, no more than 4% errors, and speed at or above the configured target before the next group is added.

## Token Modes

Token mode is a persisted user setting. The default is `bigrams`.

```text
bigrams — mixed actual two-letter words and corpus-derived adjacent letter pairs
short   — real words/tokens of length 2–4
normal  — real words of length 3–8
```

### Bigrams

The bigram pool combines:

- Actual two-letter English words available in the embedded word list
- Adjacent two-letter pairs extracted from words in the embedded corpus

This preserves the real-word feel where possible while providing enough transition variety for the initial home-row alphabet. Bigrams are separated by the existing visible middle-dot space marker.

### Short and Normal

`short` samples real corpus words of length 2–4 whose letters are all unlocked. `normal` samples real corpus words of length 3–8 under the same unlocked-letter restriction. The embedded source list is filtered to lowercase words of length 2–8 so actual two-letter words are available. In every mode, word selection remains weighted by per-letter weakness.

### Controls and Persistence

`ctrl+l` cycles modes in this order:

```text
bigrams → short → normal → bigrams
```

The current mode is shown in the practice header/footer. Changing mode saves the setting immediately, because it is a user preference rather than lesson statistics. Lesson statistics continue to save at lesson completion.

## Architecture

Add a layout-profile boundary without adding external configuration parsing yet:

```text
internal/engine/layout.go       — LayoutProfile and built-in Colemak-DHm Corne profile
internal/engine/tokens.go       — token pool construction and token-mode selection
internal/engine/generator.go    — weighted sampling from a token pool
```

The profile is compiled into the binary for now. Its data should be represented through a profile struct containing:

- Stable profile ID and display name
- Physical rows/halves for future visualizations
- Initial alphabet
- Ordered unlock groups
- Alphabet membership used to filter corpus words

The engine consumes a `LayoutProfile`; the UI selects the default profile. Future config files can deserialize the same shape from a user directory such as `$XDG_CONFIG_HOME/clack/layouts/` without changing lesson, stats, or sampling logic.

## Persistence and Migration

Extend persisted settings with:

```json
{
  "layout_id": "colemak-dhm-corne",
  "token_mode": "bigrams"
}
```

Existing data created before layout profiles has no `layout_id`. On load:

- Assume `colemak-dhm-corne`
- Reset invalid/frequency-based unlock progress to the profile's initial home-row set
- Preserve compatible per-key statistics
- Save the migrated settings with the next persistence operation

A future non-default layout must not reuse unlock progress from another profile; profile-specific unlock state must be isolated before additional layouts are supported.

## UI Changes

- Practice screen displays the current token mode.
- Footer adds `ctrl+l length`.
- Existing `Tab` exercise/practice weighting, `ctrl+p` progress, and `ctrl+c` quit controls remain unchanged.
- The centered practice block, persistent red error positions, underlined current character, and visible dot spaces remain part of the experience.

## Error Handling

- If a configured/default profile has an empty initial alphabet or unlock group, reject it during validation and fall back to the built-in profile.
- If a token mode has no matching corpus tokens, fall back to the nearest broader mode rather than producing an empty lesson.
- Invalid persisted `layout_id` or `token_mode` falls back to `colemak-dhm-corne` and `bigrams` respectively.
- Mode changes should not interrupt the current lesson beyond regenerating the next lesson with the selected mode.

## Testing

- Layout profile tests verify the default ID, rows, initial alphabet, and top-then-bottom unlock groups.
- Token-pool tests verify bigrams contain only unlocked letters, include corpus-derived pairs, and fall back safely when a pool is empty.
- Generator tests verify each mode's length constraints, deterministic seeded selection, and weakness weighting.
- Persistence tests verify default settings, immediate token-mode save, and migration of old data without `layout_id`.
- UI tests verify `ctrl+l` cycles and persists modes, the header/footer displays the selected mode, and existing error/centering behavior remains intact.

## Deferred Work

- Automatic difficulty progression based on recent accuracy and speed
- User-editable layout files
- QWERTY, Colemak, Dvorak, and additional split-keyboard profiles
- Thumb keys, layers, numbers, punctuation, and symbols
- Corne keyboard heatmap and finger guidance
