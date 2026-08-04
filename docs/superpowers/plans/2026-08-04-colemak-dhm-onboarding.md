# Colemak-DHm Corne Onboarding Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Adapt clack for learning Colemak-DHm on a Corne by making the layout profile physical-row-aware, starting with all ten home-row letters, adding manual token-length modes, and preserving a future path to automatic difficulty and user-defined layouts.

**Architecture:** Keep the engine independent of Bubble Tea and persistence. Add a built-in `LayoutProfile` that owns physical rows, initial keys, and unlock groups; add a token-pool layer that turns the embedded corpus into mode-specific tokens; keep weighted sampling and lesson generation in the engine. Store layout/token preferences in JSON, migrate old data to the new default profile, and let the UI select the profile and persist `ctrl+l` mode changes immediately.

**Tech Stack:** Go 1.24+, existing Bubble Tea/Lipgloss stack, `math/rand`, `encoding/json`, embedded wordlist; no new runtime dependencies.

## Global Constraints

- The default profile ID is `colemak-dhm-corne`.
- The default profile has all ten initial home-row letters: `arstgmneio`.
- Unlock groups are home row first, then top row `qwfpbjluy`, then bottom row `zxcdvkh`.
- Only alphabetic keys are in scope; punctuation, numbers, thumb keys, and layers remain deferred.
- Token modes are exactly `bigrams`, `short`, and `normal`; the default is `bigrams`.
- `ctrl+l` cycles `bigrams → short → normal → bigrams` and saves immediately.
- The embedded wordlist must contain lowercase words of length 2–8 so actual two-letter words exist.
- Bigrams combine actual two-letter words with corpus-derived adjacent pairs, filtered to the unlocked alphabet.
- `short` uses real words of length 2–4; `normal` uses real words of length 3–8.
- Empty token pools fall back to the nearest broader mode and must never produce an empty lesson.
- Existing exercise/practice weighting, persistent red errors, underlined current character, dot spaces, and centered practice layout remain unchanged.
- Existing stats remain compatible where possible; old data without `layout_id` migrates to the default profile and resets incompatible unlock progress to the home row.
- Future automatic progression and external layout files are explicitly out of scope for this plan.

---

## File Structure

**Create:**

- `internal/engine/layout.go` — `LayoutProfile`, built-in Colemak-DHm Corne data, validation, profile-aware unlock progression
- `internal/engine/tokens.go` — `TokenMode`, mode validation/cycling, token-pool construction
- `internal/engine/layout_test.go` — profile rows, initial keys, unlock groups, validation
- `internal/engine/tokens_test.go` — mode pools, pair extraction, filtering, fallback

**Modify:**

- `internal/wordlist/data/words.txt` — regenerate to include length 2–8 words
- `internal/wordlist/words_test.go` — change the length test name/assertion from 3–8 to 2–8
- `internal/engine/generator.go` — consume weighted mode-specific token pools
- `internal/engine/generator_test.go` — test mode-specific lengths and weighted seeded selection
- `internal/engine/lessons.go` — remove frequency-prefix unlock functions that the profile replaces; retain base letter frequencies for weighting
- `internal/engine/lessons_test.go` — replace frequency-prefix tests with profile integration tests where appropriate
- `internal/store/store.go` — add layout/token settings, version 2 defaults, migration normalization
- `internal/store/store_test.go` — defaults, migration, invalid-setting fallback, immediate-save round trip
- `internal/ui/app.go` — hold the selected profile, use profile-aware unlocked keys, generate mode-specific lessons, unlock groups
- `internal/ui/practice.go` — add `ctrl+l`, display token mode, save mode immediately, restart the next lesson
- `internal/ui/progress.go` — render keys from the selected profile instead of English frequency order
- `internal/ui/app_test.go` — token-mode cycling/persistence, profile unlock behavior, mode-specific lesson generation
- `README.md` — document Colemak-DHm default, token modes, `ctrl+l`, and deferred configuration

**Delete:**

- `internal/engine/model.go` and `internal/engine/model_test.go` if still present; the old bigram phonetic model is no longer used by real-word/token-pool sampling.

---

### Task 1: Expand the Embedded Corpus for Two-Letter Words

**Files:**
- Modify: `internal/wordlist/data/words.txt`
- Modify: `internal/wordlist/words_test.go`

**Interfaces:**
- Consumes: existing `words_alpha.txt` source at `https://raw.githubusercontent.com/dwyl/english-words/master/words_alpha.txt`.
- Produces: `wordlist.Words() []string` containing lowercase `a`–`z` words of length 2–8.

- [ ] **Step 1: Change the failing test expectation**

Update the existing validation test to require length 2–8 and add an explicit two-letter assertion:

```go
func TestWordsIncludeTwoLetterWords(t *testing.T) {
	for _, w := range Words() {
		if len(w) == 2 {
			return
		}
	}
	t.Fatal("embedded word list must contain at least one two-letter word")
}
```

- [ ] **Step 2: Run the focused test to verify it fails**

Run:

```bash
go test ./internal/wordlist/ -run 'TestWordsAreLowerCaseAZLength2To8|TestWordsIncludeTwoLetterWords' -v
```

Expected: the old length test or the new two-letter test fails because the committed corpus currently starts at length 3.

- [ ] **Step 3: Regenerate the committed corpus**

Use the already verified public-domain source and strip its CRLF endings:

```bash
curl -fsSL -o /tmp/words_alpha.txt https://raw.githubusercontent.com/dwyl/english-words/master/words_alpha.txt
awk '{gsub(/\r/,"")} length>=2 && length<=8 && /^[a-z]+$/' /tmp/words_alpha.txt | sort -u > internal/wordlist/data/words.txt
wc -l internal/wordlist/data/words.txt
```

Expected: more than 149,000 entries with the current upstream source. Do not commit `/tmp/words_alpha.txt`.

- [ ] **Step 4: Run the wordlist tests**

Run:

```bash
go test ./internal/wordlist/ -v
```

Expected: PASS, including the two-letter-word test.

- [ ] **Step 5: Commit**

```bash
git add internal/wordlist/data/words.txt internal/wordlist/words_test.go
git commit -m "feat: include two-letter words in embedded corpus"
```

---

### Task 2: Add the Colemak-DHm Corne Layout Profile

**Files:**
- Create: `internal/engine/layout.go`
- Create: `internal/engine/layout_test.go`
- Modify: `internal/engine/lessons.go`
- Modify: `internal/engine/lessons_test.go`

**Interfaces:**
- Consumes: `KeyStats`, `KeyMap`, `IsConfident`, and existing confidence thresholds.
- Produces:

```go
type LayoutRow struct {
	Left  string
	Right string
}

type LayoutProfile struct {
	ID           string
	Name         string
	Rows         []LayoutRow
	Initial      string
	UnlockGroups []string
}

func DefaultLayout() LayoutProfile
func (p LayoutProfile) Validate() error
func (p LayoutProfile) InitialKeys() []byte
func (p LayoutProfile) AllKeys() []byte
func (p LayoutProfile) UnlockedKeys(stored string) []byte
func (p LayoutProfile) IsUnlocked(stored string, key byte) bool
func (p LayoutProfile) NextUnlockGroup(unlocked []byte, stats KeyMap, targetWPM float64) ([]byte, bool)
```

Private implementation helpers required by the profile methods are `validUnlockPrefix(unlocked []byte) bool` and `nextGroup(unlocked []byte) string`; they are not exported.

The built-in profile must contain:

```go
LayoutProfile{
	ID:   "colemak-dhm-corne",
	Name: "Colemak-DHm Corne",
	Rows: []LayoutRow{
		{Left: "qwfpb", Right: "jluy"},
		{Left: "arstg", Right: "mneio"},
		{Left: "zxcdv", Right: "kh"},
	},
	Initial:      "arstgmneio",
	UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
}
```

Use the exact alpha rows without spaces in stored strings: top `qwfpb`/`jluy`, home `arstg`/`mneio`, bottom `zxcdv`/`kh`. `AllKeys` must preserve physical row order and remove duplicates.

`UnlockedKeys` accepts only a prefix formed by complete unlock groups. Empty, malformed, or old frequency-order strings return the initial home-row keys. `NextUnlockGroup` returns the current unlocked set plus the next complete group only when every currently unlocked key is `IsConfident`.

- [ ] **Step 1: Write failing profile tests**

```go
func TestDefaultLayout(t *testing.T) {
	p := DefaultLayout()
	if p.ID != "colemak-dhm-corne" {
		t.Fatalf("ID = %q", p.ID)
	}
	if string(p.InitialKeys()) != "arstgmneio" {
		t.Fatalf("initial = %q", p.InitialKeys())
	}
	if got := string(p.AllKeys()); got != "qwfpbjluyarstgmneiozxcdvkh" {
		t.Fatalf("all keys = %q", got)
	}
}

func TestLayoutUnlockGroups(t *testing.T) {
	p := DefaultLayout()
	if got := string(p.UnlockedKeys("")); got != "arstgmneio" {
		t.Fatalf("empty unlock = %q", got)
	}
	stats := confidentStats(p.InitialKeys())
	next, ok := p.NextUnlockGroup(p.InitialKeys(), stats, 35)
	if !ok || string(next) != "arstgmneioqwfpbjluy" {
		t.Fatalf("next = %q, ok=%v", next, ok)
	}
}

func TestLayoutRejectsMalformedUnlocks(t *testing.T) {
	p := DefaultLayout()
	if got := string(p.UnlockedKeys("eniarlt")); got != "arstgmneio" {
		t.Fatalf("old frequency unlock = %q", got)
	}
	if p.Validate() != nil {
		t.Fatal("default profile must validate")
	}
}
```

Define `confidentStats` in the test package as a helper that gives every supplied key 100 samples, 1 error, and 40 WPM.

- [ ] **Step 2: Run tests to verify they fail**

Run:

```bash
go test ./internal/engine/ -run 'TestDefaultLayout|TestLayout' -v
```

Expected: FAIL because `LayoutProfile` and profile methods do not exist, and the old frequency-prefix functions still define the previous behavior.

- [ ] **Step 3: Implement the profile and replace old unlock behavior**

Create `layout.go` with validated built-in data and profile methods. Replace the old `InitialLetters`, `UnlockedSet`, and `NextLetter` implementation in `lessons.go` with the profile-aware methods; keep `BaseFreq` and `ComputeWeights` because weakness weighting still uses them.

The unlock check must use this shape:

```go
func (p LayoutProfile) NextUnlockGroup(unlocked []byte, stats KeyMap, targetWPM float64) ([]byte, bool) {
	if !p.validUnlockPrefix(unlocked) {
		return nil, false
	}
	for _, key := range unlocked {
		if !IsConfident(stats[string(key)], targetWPM) {
			return nil, false
		}
	}
	if len(unlocked) == len(p.AllKeys()) {
		return nil, false
	}
	return append(append([]byte(nil), unlocked...), []byte(p.nextGroup(unlocked))...), true
}
```

Use exact validation for duplicate keys, empty groups, non-letter keys, and rows whose keys are not represented in the profile’s groups.

- [ ] **Step 4: Run engine tests**

Run:

```bash
go test ./internal/engine/ -v
```

Expected: PASS after updating old lesson tests to use `DefaultLayout`; no frequency-prefix unlock tests remain.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/layout.go internal/engine/layout_test.go internal/engine/lessons.go internal/engine/lessons_test.go
git commit -m "feat: add Colemak-DHm Corne layout profile"
```

---

### Task 3: Add Token Modes and Token-Pool Construction

**Files:**
- Create: `internal/engine/tokens.go`
- Create: `internal/engine/tokens_test.go`

**Interfaces:**
- Consumes: word list, unlocked keys, per-letter weights.
- Produces:

```go
type TokenMode string

const (
	TokenBigrams TokenMode = "bigrams"
	TokenShort   TokenMode = "short"
	TokenNormal  TokenMode = "normal"
)

type WeightedToken struct {
	Text   string
	Weight float64
}

func ValidTokenMode(mode TokenMode) bool
func NextTokenMode(mode TokenMode) TokenMode
func BuildTokenPool(words []string, unlocked []byte, weights map[byte]float64, mode TokenMode) []WeightedToken
```

Filtering rules:

- A token must contain only lowercase letters in `unlocked`.
- `TokenBigrams` includes unique actual corpus words of length 2 plus unique adjacent pairs from every corpus word. Pair extraction must preserve only pairs whose two letters are unlocked.
- `TokenShort` includes words of length 2–4.
- `TokenNormal` includes words of length 3–8.
- Weight is the sum of the configured per-letter weights; use `1.0` as the fallback weight for a letter absent from the map.
- Fallback order is `bigrams → short → normal`; `short → normal`; `normal → all allowed corpus words`. If even the final pool is empty, return a deterministic fallback token made from the first unlocked key repeated twice, or an empty pool only when `unlocked` is empty (which profile validation prevents).

- [ ] **Step 1: Write failing token tests**

```go
func TestTokenModeCycle(t *testing.T) {
	if NextTokenMode(TokenBigrams) != TokenShort ||
		NextTokenMode(TokenShort) != TokenNormal ||
		NextTokenMode(TokenNormal) != TokenBigrams {
		t.Fatal("unexpected token mode cycle")
	}
	if ValidTokenMode("bad") {
		t.Fatal("invalid mode accepted")
	}
}

func TestBigramPoolUsesWordsAndCorpusPairs(t *testing.T) {
	words := []string{"an", "rain", "stone"}
	pool := BuildTokenPool(words, []byte("anristoe"), nil, TokenBigrams)
	texts := tokenTexts(pool)
	if !contains(texts, "an") {
		t.Fatal("expected actual two-letter word an")
	}
	if !contains(texts, "ra") || !contains(texts, "st") {
		t.Fatalf("expected corpus pairs in %v", texts)
	}
	for _, token := range texts {
		if len(token) != 2 {
			t.Fatalf("token %q is not a bigram", token)
		}
	}
}

func TestTokenPoolsRespectLengthsAndUnlockedKeys(t *testing.T) {
	words := []string{"an", "rain", "stone", "treat", "zoo"}
	for _, tc := range []struct {
		mode TokenMode
		min  int
		max  int
	}{
		{TokenShort, 2, 4},
		{TokenNormal, 3, 8},
	} {
		for _, token := range BuildTokenPool(words, []byte("anristoe"), nil, tc.mode) {
			if len(token.Text) < tc.min || len(token.Text) > tc.max {
				t.Fatalf("%s token %q outside %d-%d", tc.mode, token.Text, tc.min, tc.max)
			}
		}
	}
}

func TestTokenPoolFallbackIsNonEmpty(t *testing.T) {
	pool := BuildTokenPool([]string{"zoo"}, []byte("an"), nil, TokenNormal)
	if len(pool) == 0 {
		t.Fatal("expected fallback token pool")
	}
}
```

Add small test helpers `tokenTexts` and `contains` in `tokens_test.go`.

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/engine/ -run 'TestToken' -v`

Expected: FAIL because token modes and pool construction do not exist.

- [ ] **Step 3: Implement `tokens.go`**

Use a stable insertion-order map/set to deduplicate tokens while keeping seeded generator tests deterministic. Build the pool first, then calculate each token’s weight from the supplied letter weights. Do not use English-frequency unlock order in this package; the caller supplies the profile’s unlocked keys and computed weights.

- [ ] **Step 4: Run token tests**

Run: `go test ./internal/engine/ -run 'TestToken' -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/tokens.go internal/engine/tokens_test.go
git commit -m "feat: add manual token modes and corpus token pools"
```

---

### Task 4: Update the Generator to Sample Mode-Specific Tokens

**Files:**
- Modify: `internal/engine/generator.go`
- Modify: `internal/engine/generator_test.go`
- Delete if present: `internal/engine/model.go`, `internal/engine/model_test.go`

**Interfaces:**
- Consumes: `BuildTokenPool`, `WeightedToken`, `TokenMode` (Task 3).
- Produces:

```go
func NewGenerator(words []string, unlocked []byte, weights map[byte]float64, mode TokenMode, rnd *rand.Rand) *Generator
func (g *Generator) Word() string
func (g *Generator) Lesson(targetChars int) []string
```

`Generator` stores the prebuilt token texts, parallel weights, total weight, and seeded RNG. `Word` performs weighted selection. `Lesson` keeps selecting tokens until `sum(token lengths) + number of separators >= targetChars`, with no trailing separator in the returned slice.

- [ ] **Step 1: Rewrite generator tests for the new constructor and modes**

Replace the previous generator tests with:

```go
func TestGeneratorUsesOnlyUnlockedTokens(t *testing.T) {
	words := []string{"the", "hen", "ten", "net", "tea", "eat", "ant", "tan"}
	g := NewGenerator(words, []byte("ent"), nil, TokenNormal, rand.New(rand.NewSource(1)))
	for i := 0; i < 500; i++ {
		word := g.Word()
		for _, c := range word {
			if c != 'e' && c != 'n' && c != 't' {
				t.Fatalf("generated %q contains locked key %q", word, c)
			}
		}
	}
}

func TestGeneratorWeakLetterWeighting(t *testing.T) {
	words := []string{"zoo", "zip", "zap", "cat", "dog"}
	g := NewGenerator(words, []byte("zocdipatg"), map[byte]float64{'z': 100}, TokenNormal, rand.New(rand.NewSource(42)))
	zWords, otherWords := 0, 0
	for i := 0; i < 2000; i++ {
		if strings.ContainsRune(g.Word(), 'z') {
			zWords++
		} else {
			otherWords++
		}
	}
	if zWords <= otherWords {
		t.Fatalf("z words did not dominate: z=%d other=%d", zWords, otherWords)
	}
}

func TestGeneratorSeedIsDeterministic(t *testing.T) {
	words := []string{"ten", "net", "ant", "tan"}
	g1 := NewGenerator(words, []byte("ent"), nil, TokenBigrams, rand.New(rand.NewSource(7)))
	g2 := NewGenerator(words, []byte("ent"), nil, TokenBigrams, rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(g1.Lesson(50), g2.Lesson(50)) {
		t.Fatal("same seed must produce same lesson")
	}
}
```

Keep the existing target-length test, changing constructor calls to pass `TokenShort` or `TokenNormal` and asserting the exact joined text length is at least the target.

- [ ] **Step 2: Run generator tests to verify they fail**

Run: `go test ./internal/engine/ -run 'TestGenerator|TestLesson' -v`

Expected: FAIL to compile because `NewGenerator` has the old signature and token modes are not wired in.

- [ ] **Step 3: Implement the new generator constructor and selection**

Replace the old direct word filtering with:

```go
pool := BuildTokenPool(words, unlocked, weights, mode)
```

Store the pool’s text/weight arrays in the generator. Return the final pool entry if floating-point subtraction leaves a tiny positive remainder. Return an empty string only if the pool is empty; `Lesson` must then stop rather than loop forever.

- [ ] **Step 4: Update UI-independent generator tests and run all engine tests**

Run:

```bash
go test ./internal/engine/ -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/generator.go internal/engine/generator_test.go
# If the old model files still exist, include their deletion:
git add -u internal/engine/model.go internal/engine/model_test.go
git commit -m "feat: generate lessons from real-word token modes"
```

---

### Task 5: Add Settings and Migration for Layout and Token Mode

**Files:**
- Modify: `internal/store/store.go`
- Modify: `internal/store/store_test.go`

**Interfaces:**
- Consumes: `engine.DefaultLayout`, `engine.TokenMode`, and token-mode validation (Tasks 2–3).
- Produces:

```go
type Settings struct {
	TargetWPM float64         `json:"target_wpm"`
	LessonLen int             `json:"lesson_len"`
	Mode      string          `json:"mode"`
	LayoutID  string          `json:"layout_id"`
	TokenMode engine.TokenMode `json:"token_mode"`
	Unlocked  string          `json:"unlocked"`
}

func Normalize(d *Data) bool
```

Set `Version` to 2 in new defaults. `DefaultData` must use `colemak-dhm-corne`, the profile’s home-row initial keys, and `engine.TokenBigrams`.

`Normalize` must:

1. Fill missing `LayoutID` with the default profile ID.
2. If the layout ID is not the built-in profile, replace it with the default ID and reset `Unlocked` to the default initial keys.
3. If `Unlocked` is not a valid prefix of the default profile’s complete unlock groups, reset it to the initial keys.
4. If `TokenMode` is invalid or absent, set `TokenBigrams`.
5. Preserve `Keys`, `History`, target WPM, lesson length, and exercise/practice mode.
6. Return whether it changed persisted settings; do not write from inside `Load`.

Call `Normalize` from `Load` after JSON decoding. The UI’s immediate token-mode save and later lesson completion save will persist normalized values.

- [ ] **Step 1: Write failing store tests**

```go
func TestDefaultDataUsesColemakBigrams(t *testing.T) {
	d := DefaultData()
	if d.Settings.LayoutID != "colemak-dhm-corne" {
		t.Fatalf("layout = %q", d.Settings.LayoutID)
	}
	if d.Settings.Unlocked != "arstgmneio" {
		t.Fatalf("unlocked = %q", d.Settings.Unlocked)
	}
	if d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("token mode = %q", d.Settings.TokenMode)
	}
}

func TestLoadMigratesOldSettings(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d := DefaultData()
	d.Version = 1
	d.Settings.LayoutID = ""
	d.Settings.TokenMode = ""
	d.Settings.Unlocked = "eniarlt"
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 12}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Settings.LayoutID != "colemak-dhm-corne" || got.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("settings were not migrated: %+v", got.Settings)
	}
	if got.Settings.Unlocked != "arstgmneio" {
		t.Fatalf("old unlock was not reset: %q", got.Settings.Unlocked)
	}
	if got.Keys["e"].Samples != 12 {
		t.Fatal("compatible key stats were lost")
	}
}

func TestInvalidTokenModeNormalizesToBigrams(t *testing.T) {
	d := DefaultData()
	d.Settings.TokenMode = "invalid"
	if !Normalize(d) || d.Settings.TokenMode != engine.TokenBigrams {
		t.Fatalf("invalid mode was not normalized: %+v", d.Settings)
	}
}
```

- [ ] **Step 2: Run store tests to verify they fail**

Run: `go test ./internal/store/ -v`

Expected: FAIL because the new settings fields and normalization do not exist.

- [ ] **Step 3: Implement version-2 settings and normalization**

Add JSON fields without changing existing key-stat serialization. Ensure `Load` still backs up malformed JSON and initializes nil maps/slices. Keep `Save` atomic. Do not save automatically from `Load`; return normalized in-memory data and let the next explicit save persist it.

- [ ] **Step 4: Run store tests**

Run: `go test ./internal/store/ -v`

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/store/store.go internal/store/store_test.go
git commit -m "feat: persist layout profile and token mode settings"
```

---

### Task 6: Wire the Profile and `ctrl+l` into the UI

**Files:**
- Modify: `internal/ui/app.go`
- Modify: `internal/ui/practice.go`
- Modify: `internal/ui/progress.go`
- Modify: `internal/ui/app_test.go`
- Modify: `internal/ui/smoke_test.go` if footer assertions are added

**Interfaces:**
- Consumes: `DefaultLayout`, profile unlock methods, `TokenMode`, `NextTokenMode`, `NewGenerator`, `store.Normalize`, and `store.Save`.
- Produces:
  - `Model.profile engine.LayoutProfile`
  - `func (m *Model) startLesson()` using profile unlocked keys and persisted token mode
  - `ctrl+l` handling that cycles, saves immediately, and starts the next lesson
  - profile-aware finish/progress rendering

Implementation details:

- `New` loads data, calls `store.Normalize`, and sets `profile = engine.DefaultLayout()`.
- `startLesson` uses `profile.UnlockedKeys(m.data.Settings.Unlocked)`, `engine.ComputeWeights`, and:

```go
engine.NewGenerator(
	wordlist.Words(),
	unlocked,
	weights,
	engine.TokenMode(m.data.Settings.TokenMode),
	m.rnd,
)
```

- `finishLesson` calls `profile.NextUnlockGroup` instead of the old single-letter `NextLetter`; append the complete group to `Settings.Unlocked`, show the first newly unlocked key/group in the existing result notification, and save the completed lesson.
- In `updatePractice`, handle `tea.KeyCtrlL`:

```go
case tea.KeyCtrlL:
	m.data.Settings.TokenMode = engine.NextTokenMode(engine.TokenMode(m.data.Settings.TokenMode))
	_ = store.Save(m.data)
	m.startLesson()
	return m, nil
```

- Show both weighting mode and token mode in the header/footer, for example `exercise · bigrams` and `ctrl+l length`.
- Progress rows iterate `m.profile.AllKeys()` and use `m.profile.IsUnlocked` rather than the old English-frequency `LetterFreq` order.
- Preserve `Tab`, `ctrl+p`, `ctrl+c`, `enter`, and `esc` behavior.

- [ ] **Step 1: Write failing UI tests**

Add:

```go
func TestTokenModeCyclesAndPersistsImmediately(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLACK_DATA_DIR", dir)
	d := store.DefaultData()
	d.Settings.LessonLen = 12
	if err := store.Save(d); err != nil {
		t.Fatal(err)
	}
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlL})
	if m.data.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("mode = %q, want short", m.data.Settings.TokenMode)
	}
	loaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Settings.TokenMode != engine.TokenShort {
		t.Fatalf("saved mode = %q, want short", loaded.Settings.TokenMode)
	}
}

func TestProfileStartsOnHomeRowAndUnlocksTopGroup(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	d.Settings.Unlocked = "arstgmneio"
	for _, c := range []byte("arstgmneio") {
		d.Keys[string(c)] = engine.KeyStats{Key: string(c), Samples: 100, Errors: 1, Speed: 40}
	}
	m := &Model{data: d, profile: engine.DefaultLayout(), rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	m.finishLesson()
	if !strings.Contains(m.data.Settings.Unlocked, "qwfpbjluy") {
		t.Fatalf("top row was not unlocked: %q", m.data.Settings.Unlocked)
	}
}

func TestPracticeViewShowsTokenMode(t *testing.T) {
	m := testModel(t)
	m.width, m.height = 80, 24
	if !strings.Contains(m.viewPractice(), "bigrams") {
		t.Fatal("practice view does not show token mode")
	}
}
```

Update `testModel` to initialize `profile: engine.DefaultLayout()` and import `engine`, `time` only where the existing unlock test needs them.

- [ ] **Step 2: Run UI tests to verify they fail**

Run: `go test ./internal/ui/ -v`

Expected: FAIL because the model has no profile field, no token-mode setting, and `ctrl+l` is not handled.

- [ ] **Step 3: Implement UI integration**

Add profile initialization, mode-aware generator construction, immediate save on `ctrl+l`, profile unlock handling, and profile-ordered progress rendering. Ensure test-created `Model` values default the profile if it is zero-valued so existing tests remain safe.

- [ ] **Step 4: Run all UI tests**

Run: `go test ./internal/ui/ -v`

Expected: PASS, including smoke, typing, persistent errors, centering, token cycling, and profile unlock tests.

- [ ] **Step 5: Commit**

```bash
git add internal/ui

git commit -m "feat: wire Colemak profile and token mode controls into UI"
```

---

### Task 7: Documentation and Full Verification

**Files:**
- Modify: `README.md`
- Verify: all packages and binary

**Interfaces:**
- Consumes: completed profile/token-mode behavior.
- Produces: user-facing documentation and a verified build.

- [ ] **Step 1: Update README usage and data sections**

Document:

```markdown
## Default layout

clack currently trains Colemak-DHm on a Corne. The initial home-row keys are
`arstgmneio`; the top row unlocks next, followed by the bottom row.

## Token lengths

- `bigrams` — two-letter words and corpus-derived pairs
- `short` — real words/tokens of length 2–4
- `normal` — real words of length 3–8

Press `ctrl+l` to cycle modes. The setting is saved immediately.
```

State clearly that automatic difficulty progression, custom layout files, and other layouts/keyboards are future work.

- [ ] **Step 2: Run formatting and static checks**

```bash
gofmt -w internal/engine internal/store internal/ui cmd/clack
go vet ./...
```

Expected: no vet diagnostics.

- [ ] **Step 3: Run the complete test and build suite**

```bash
go test ./... -count=1
go build ./...
```

Expected: all tests pass and the binary builds.

- [ ] **Step 4: Run the application smoke check**

```bash
CLACK_DATA_DIR="$(mktemp -d)" go run ./cmd/clack
```

Verify manually that:

- the default header shows `colemak`-appropriate token mode `bigrams`
- practice content starts from home-row-only letters
- `ctrl+l` cycles modes and survives restarting the app
- progress shows profile row order and home-row keys unlocked
- a completed confident home-row lesson unlocks the complete top group

- [ ] **Step 5: Commit documentation and final verification**

```bash
git add README.md
git commit -m "docs: document Colemak-DHm onboarding modes"
```

## Plan Self-Review

- Spec coverage: profile/default rows (Task 2), initial and group unlocks (Tasks 2 and 6), token modes/pools (Tasks 3 and 4), immediate persistence/migration (Task 5 and 6), UI controls (Task 6), fallback/error handling (Tasks 2–3), tests (every task), documentation/deferred work (Task 7).
- No automatic progression or external config parsing is included.
- No placeholders or undefined future functions are used in task interfaces.
- The new generator signature is defined in Task 4 and consumed by UI only in Task 6.
- Profile unlock methods are defined in Task 2 and used by store migration and UI in later tasks.
