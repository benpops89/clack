# clack — Offline keybr-style Typing Trainer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build `clack`, an offline terminal typing trainer that emulates the keybr.com adaptive learning model, in Go with Bubble Tea and Lipgloss.

**Architecture:** A pure, testable `engine` package (phonetic bigram model, weighted pseudo-word generator, per-key stats, confidence-based unlocking, lesson runner) with no TUI imports; a thin Bubble Tea `ui` layer over it (practice/results/progress screens); and a `store` package for atomic JSON persistence in the XDG data dir. The UI never computes frequencies or unlocks; the engine never renders.

**Tech Stack:** Go 1.24+, `github.com/charmbracelet/bubbletea` (v1), `github.com/charmbracelet/lipgloss` (v1), `github.com/charmbracelet/x/exp/teatest` (tests only), embedded wordlist from `dwyl/english-words` (Unlicense/public domain).

## Global Constraints

- Module name is `clack`; `go.mod` declares `go 1.24`.
- `clack/internal/engine` MUST NOT import `clack/internal/ui`, `clack/internal/store`, bubbletea, or lipgloss. Stdlib only (`math/rand`, `time`, ...).
- `clack/internal/ui` MUST NOT implement letter frequencies, weighting, or unlock logic itself — always call `engine` functions.
- Store writes happen only at lesson completion, atomically (write `stats.json.tmp`, then `os.Rename`).
- WPM is gross speed: `(correct chars / 5) / minutes`. Accuracy is `correct / (correct + errors)`.
- Defaults: `TargetWPM = 35.0`, `LessonLen = 300`, `MinSamples = 50`, `MaxErrorRate = 0.04`.
- Letter frequency order (unlock order): `eniarltosudycghpmkbwfzvxqj`; initial unlocked set is the first 7: `eniarlt`.
- Unlock rule: when every currently unlocked key satisfies `IsConfident` (≥50 samples, ≤4% error rate, speed ≥ target), the next letter in frequency order unlocks.
- Unlock progress persists as a *prefix* of the frequency string in `Settings.Unlocked`; invalid stored values fall back to the initial set.
- Stats file: `$XDG_DATA_HOME/clack/stats.json` (fallback `~/.local/share/clack/`); `CLACK_DATA_DIR` overrides the whole data dir (tests must set it).
- Key bindings: `Tab` toggles mode, `ctrl+p` opens progress, `ctrl+c` quits, `enter` starts next lesson (results screen), `esc` goes back. Bare letters a–z and space ALWAYS type — no exceptions.
- External deps limited to bubbletea, lipgloss, teatest (test-only).
- Every task ends with `go test ./...` green and a commit.

---

### Task 1: Project Scaffold and Embedded Wordlist

**Files:**
- Create: `go.mod`
- Create: `internal/wordlist/data/words.txt` (generated, committed)
- Create: `internal/wordlist/words.go`
- Test: `internal/wordlist/words_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `wordlist.Words() []string` — parsed embedded word list, called by `engine.Train` (Task 2) and `ui.startLesson` (Task 8).

- [ ] **Step 1: Initialize the module and fetch dependencies**

```bash
cd /home/ben/github/clack
go mod init clack
go get github.com/charmbracelet/bubbletea@v1 github.com/charmbracelet/lipgloss@v1
```

Expected: `go.mod` with module `clack`, `go 1.24`, and the two deps.

- [ ] **Step 2: Download and verify the wordlist license**

```bash
curl -fsSL -o /tmp/words_alpha.txt https://raw.githubusercontent.com/dwyl/english-words/master/words_alpha.txt
curl -fsSL https://raw.githubusercontent.com/dwyl/english-words/master/LICENSE.md | head -12
```

Expected: the LICENSE.md output starts with "This is free and unencumbered software released into the public domain." If the license is anything else, STOP and pick another wordlist before continuing.

- [ ] **Step 3: Filter and embed the wordlist**

The raw list is 370k lines with CRLF endings — the `\r` must be stripped or `$` never matches.

```bash
mkdir -p internal/wordlist/data
awk '{gsub(/\r/,"")} length>=3 && length<=8 && /^[a-z]+$/' /tmp/words_alpha.txt | sort -u > internal/wordlist/data/words.txt
wc -l internal/wordlist/data/words.txt
```

Expected: `148736 internal/wordlist/data/words.txt` (exact count may vary if upstream changed; must be > 100,000). Do NOT commit the raw `/tmp/words_alpha.txt`.

- [ ] **Step 4: Write the failing test**

`internal/wordlist/words_test.go`:

```go
package wordlist

import "testing"

func TestWordsNonEmpty(t *testing.T) {
	if len(Words()) == 0 {
		t.Fatal("embedded word list is empty")
	}
}

func TestWordsAreLowerCaseAZLength3To8(t *testing.T) {
	for _, w := range Words() {
		if len(w) < 3 || len(w) > 8 {
			t.Fatalf("word %q outside length 3-8", w)
		}
		for _, c := range w {
			if c < 'a' || c > 'z' {
				t.Fatalf("word %q contains non a-z char %q", w, c)
			}
		}
	}
}
```

- [ ] **Step 5: Run test to verify it fails**

Run: `go test ./internal/wordlist/ -v`
Expected: FAIL — package `wordlist` has no Go files / `Words` undefined.

- [ ] **Step 6: Write the implementation**

`internal/wordlist/words.go`:

```go
package wordlist

import (
	_ "embed"
	"strings"
	"sync"
)

//go:embed data/words.txt
var raw string

var (
	once  sync.Once
	words []string
)

// Words returns the embedded word list, parsed once.
func Words() []string {
	once.Do(func() {
		for _, w := range strings.Split(raw, "\n") {
			if w != "" {
				words = append(words, w)
			}
		}
	})
	return words
}
```

- [ ] **Step 7: Run test to verify it passes**

Run: `go test ./internal/wordlist/ -v`
Expected: PASS (both tests).

- [ ] **Step 8: Commit**

```bash
git add go.mod go.sum internal/wordlist
git commit -m "feat: scaffold module and embed filtered wordlist"
```

---

### Task 2: Engine — Phonetic Bigram Model

**Files:**
- Create: `internal/engine/model.go`
- Test: `internal/engine/model_test.go`

**Interfaces:**
- Consumes: `wordlist.Words()` (Task 1).
- Produces:
  - `type Model struct { starts [26]float64; next [26][26]float64 }`
  - `func Train(words []string) *Model`
  - `func (m *Model) StartProb(b byte) float64`
  - `func (m *Model) NextProb(prev, next byte) float64`

All probabilities use Laplace smoothing so every pair is non-zero (the generator in Task 4 depends on no dead-end states).

- [ ] **Step 1: Write the failing test**

`internal/engine/model_test.go`:

```go
package engine

import "testing"

func TestTrainStartProb(t *testing.T) {
	m := Train([]string{"the", "the", "hen"})
	got := m.StartProb('t')
	if got <= 0 || got >= 1 {
		t.Fatalf("StartProb('t') = %v, want in (0,1)", got)
	}
	total := 0.0
	for i := 0; i < 26; i++ {
		total += m.StartProb(byte('a' + i))
	}
	if total < 0.99 || total > 1.01 {
		t.Fatalf("start probabilities sum to %v, want ~1", total)
	}
}

func TestTrainNextProb(t *testing.T) {
	m := Train([]string{"the", "the", "the"})
	if m.NextProb('t', 'h') <= 0 {
		t.Fatal("NextProb(t,h) should be > 0")
	}
	if m.NextProb('t', 'z') <= 0 {
		t.Fatal("smoothing failed: NextProb(t,z) should be > 0")
	}
	if m.NextProb('t', 'h') <= m.NextProb('t', 'z') {
		t.Fatalf("expected th > tz, got th=%v tz=%v", m.NextProb('t', 'h'), m.NextProb('t', 'z'))
	}
}

func TestTrainIgnoresNonLetters(t *testing.T) {
	m := Train([]string{"the", "t-he!"})
	if m.NextProb('t', 'h') <= 0 {
		t.Fatal("expected th > 0")
	}
	if m.StartProb('t') <= 0 {
		t.Fatal("expected t start probability > 0")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/engine/ -run TestTrain -v`
Expected: FAIL — `Train` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/engine/model.go`:

```go
// Package engine implements the adaptive typing-trainer core. It must never
// import UI or persistence packages.
package engine

// Model is a character bigram model of word-shaped text, trained from a word
// list. All probabilities use Laplace smoothing so every pair is non-zero.
type Model struct {
	starts [26]float64      // probability a word starts with each letter
	next   [26][26]float64  // probability letter j follows letter i
}

// Train builds a Model from words. Non a-z characters are ignored.
func Train(words []string) *Model {
	var startCounts [26]int
	var pairCounts [26][26]int
	totalWords := 0
	for _, w := range words {
		if w == "" {
			continue
		}
		if w[0] >= 'a' && w[0] <= 'z' {
			startCounts[w[0]-'a']++
			totalWords++
		}
		for i := 0; i+1 < len(w); i++ {
			if w[i] >= 'a' && w[i] <= 'z' && w[i+1] >= 'a' && w[i+1] <= 'z' {
				pairCounts[w[i]-'a'][w[i+1]-'a']++
			}
		}
	}
	m := &Model{}
	for i := 0; i < 26; i++ {
		m.starts[i] = float64(startCounts[i]+1) / float64(totalWords+26)
		rowTotal := 0
		for j := 0; j < 26; j++ {
			rowTotal += pairCounts[i][j]
		}
		for j := 0; j < 26; j++ {
			m.next[i][j] = float64(pairCounts[i][j]+1) / float64(rowTotal+26)
		}
	}
	return m
}

// StartProb returns the probability that a word starts with b.
func (m *Model) StartProb(b byte) float64 { return m.starts[b-'a'] }

// NextProb returns the probability that next follows prev inside a word.
func (m *Model) NextProb(prev, next byte) float64 { return m.next[prev-'a'][next-'a'] }
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/engine/ -run TestTrain -v`
Expected: PASS (all three tests).

- [ ] **Step 5: Commit**

```bash
git add internal/engine/model.go internal/engine/model_test.go
git commit -m "feat: train character bigram model from wordlist"
```

---

### Task 3: Engine — Per-Key Stats and Confidence

**Files:**
- Create: `internal/engine/stats.go`
- Test: `internal/engine/stats_test.go`

**Interfaces:**
- Consumes: nothing new.
- Produces:
  - `type KeyStats struct { Key string; Samples int; Errors int; Elapsed time.Duration; Speed float64 }`
  - `type KeyMap map[string]*KeyStats`
  - `func (km KeyMap) Get(key string) *KeyStats` — creates the entry if missing
  - `func CloneKeys(km KeyMap) KeyMap` — deep copy (runner uses this so lesson stats don't mutate persisted state until saved)
  - `func ComputeWPM(correct int, d time.Duration) float64`
  - `func ComputeAccuracy(correct, total int) float64`
  - `func Confidence(ks *KeyStats, targetWPM float64) float64` — 0..1 score; nil-safe
  - `func IsConfident(ks *KeyStats, targetWPM float64) bool` — nil-safe
  - Constants: `MinSamples = 50`, `MaxErrorRate = 0.04`, `TargetWPM = 35.0`, `DefaultLessonLen = 300`

Semantics: `Samples` = successful presses on this key; `Errors` = wrong presses made while this key was the target; `Elapsed` = total time the key spent as the current target; `Speed` = `(Samples / 5) / Elapsed-minutes`.

- [ ] **Step 1: Write the failing test**

`internal/engine/stats_test.go`:

```go
package engine

import (
	"testing"
	"time"
)

func TestComputeWPM(t *testing.T) {
	if got := ComputeWPM(50, time.Minute); got != 10 {
		t.Fatalf("ComputeWPM(50, 1m) = %v, want 10", got)
	}
	if got := ComputeWPM(100, 0); got != 0 {
		t.Fatalf("ComputeWPM with zero duration = %v, want 0", got)
	}
}

func TestComputeAccuracy(t *testing.T) {
	if got := ComputeAccuracy(90, 100); got != 0.9 {
		t.Fatalf("ComputeAccuracy(90,100) = %v, want 0.9", got)
	}
	if got := ComputeAccuracy(0, 0); got != 1 {
		t.Fatalf("ComputeAccuracy(0,0) = %v, want 1", got)
	}
}

func TestConfidence(t *testing.T) {
	weak := &KeyStats{Samples: 10, Errors: 0, Speed: 40, Elapsed: time.Minute}
	if got := Confidence(weak, 35); got >= 0.5 {
		t.Fatalf("under-sampled key confidence = %v, want < 0.5", got)
	}
	strong := &KeyStats{Samples: 100, Errors: 0, Speed: 40, Elapsed: time.Minute}
	if got := Confidence(strong, 35); got != 1 {
		t.Fatalf("strong key confidence = %v, want 1", got)
	}
	if got := Confidence(nil, 35); got != 0 {
		t.Fatalf("nil stats confidence = %v, want 0", got)
	}
}

func TestIsConfident(t *testing.T) {
	good := &KeyStats{Samples: 100, Errors: 1, Speed: 40}
	if !IsConfident(good, 35) {
		t.Fatal("expected confident")
	}
	slow := &KeyStats{Samples: 100, Errors: 1, Speed: 20}
	if IsConfident(slow, 35) {
		t.Fatal("expected not confident (slow)")
	}
	sloppy := &KeyStats{Samples: 100, Errors: 10, Speed: 40}
	if IsConfident(sloppy, 35) {
		t.Fatal("expected not confident (sloppy)")
	}
	few := &KeyStats{Samples: 10, Errors: 0, Speed: 40}
	if IsConfident(few, 35) {
		t.Fatal("expected not confident (few samples)")
	}
	if IsConfident(nil, 35) {
		t.Fatal("nil stats must not be confident")
	}
}

func TestKeyMapGetAndClone(t *testing.T) {
	km := KeyMap{}
	ks := km.Get("e")
	ks.Samples = 5
	if km.Get("e").Samples != 5 {
		t.Fatal("Get must return the same entry")
	}
	c := CloneKeys(km)
	c.Get("e").Samples = 9
	if km.Get("e").Samples != 5 {
		t.Fatal("Clone must not alias the original")
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/engine/ -run TestCompute -v`
Expected: FAIL — `ComputeWPM` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/engine/stats.go`:

```go
package engine

import "time"

// Tunable thresholds and defaults.
const (
	MinSamples       = 50
	MaxErrorRate     = 0.04
	TargetWPM        = 35.0
	DefaultLessonLen = 300
)

// KeyStats tracks per-key typing performance across all sessions.
type KeyStats struct {
	Key     string
	Samples int // successful presses with this key as target
	Errors  int // wrong presses made while this key was the target
	Elapsed time.Duration
	Speed   float64
}

// KeyMap maps a key string ("a"-"z", " ") to its stats.
type KeyMap map[string]*KeyStats

// Get returns the stats for key, creating the entry if missing.
func (km KeyMap) Get(key string) *KeyStats {
	if km[key] == nil {
		km[key] = &KeyStats{Key: key}
	}
	return km[key]
}

// CloneKeys deep-copies a KeyMap.
func CloneKeys(km KeyMap) KeyMap {
	out := make(KeyMap, len(km))
	for k, v := range km {
		c := *v
		out[k] = &c
	}
	return out
}

// ComputeWPM returns gross WPM: 5 characters count as one word.
func ComputeWPM(correct int, d time.Duration) float64 {
	if d <= 0 {
		return 0
	}
	return float64(correct) / 5.0 / d.Minutes()
}

// ComputeAccuracy returns the fraction of correct presses.
func ComputeAccuracy(correct, total int) float64 {
	if total == 0 {
		return 1
	}
	return float64(correct) / float64(total)
}

// Confidence scores a key 0..1. Under-sampled keys score low; otherwise it
// blends speed (relative to target) and accuracy. Nil stats score 0.
func Confidence(ks *KeyStats, targetWPM float64) float64 {
	if ks == nil {
		return 0
	}
	if ks.Samples < MinSamples {
		return float64(ks.Samples) / float64(MinSamples) * 0.5
	}
	speedRatio := ks.Speed / targetWPM
	if speedRatio > 1 {
		speedRatio = 1
	}
	acc := 1 - float64(ks.Errors)/float64(ks.Samples)
	return 0.5*speedRatio + 0.5*acc
}

// IsConfident reports whether a key meets the unlock bar: enough samples, low
// error rate, and speed at or above the target.
func IsConfident(ks *KeyStats, targetWPM float64) bool {
	if ks == nil {
		return false
	}
	return ks.Samples >= MinSamples &&
		float64(ks.Errors)/float64(ks.Samples) <= MaxErrorRate &&
		ks.Speed >= targetWPM
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/engine/ -v`
Expected: PASS (stats tests plus the earlier model tests).

- [ ] **Step 5: Commit**

```bash
git add internal/engine/stats.go internal/engine/stats_test.go
git commit -m "feat: per-key stats, WPM/accuracy math, confidence scoring"
```

---

### Task 4: Engine — Weighted Pseudo-Word Generator

**Files:**
- Create: `internal/engine/generator.go`
- Test: `internal/engine/generator_test.go`

**Interfaces:**
- Consumes: `Model` (Task 2).
- Produces:
  - `type Generator struct { ... }`
  - `func NewGenerator(m *Model, unlocked []byte, weights map[byte]float64, rnd *rand.Rand) *Generator` — nil weights defaults every letter to 1.0
  - `func (g *Generator) Word(minLen, maxLen int) string`
  - `func (g *Generator) Lesson(targetChars int) []string` — words until the joined text (spaces count) reaches `targetChars`; no trailing space

Sampling rule: letters are drawn with probability ∝ `modelProb × weight`, restricted to the unlocked set. This is how the model stays word-shaped while weak keys dominate.

- [ ] **Step 1: Write the failing test**

`internal/engine/generator_test.go`:

```go
package engine

import (
	"bytes"
	"math/rand"
	"reflect"
	"testing"
)

func TestGeneratorWordsUseOnlyUnlocked(t *testing.T) {
	m := Train([]string{"the", "hen", "ten", "net", "tea", "eat"})
	g := NewGenerator(m, []byte("ent"), nil, rand.New(rand.NewSource(1)))
	for i := 0; i < 1000; i++ {
		w := g.Word(2, 7)
		if len(w) < 2 || len(w) > 7 {
			t.Fatalf("word %q length %d outside [2,7]", w, len(w))
		}
		for _, c := range w {
			if !bytes.ContainsRune([]byte("ent"), c) {
				t.Fatalf("word %q contains %q outside unlocked set", w, c)
			}
		}
	}
}

func TestGeneratorWeightsShiftLetters(t *testing.T) {
	m := Train([]string{"zoo", "zip", "zap", "cat", "dog", "run"})
	unlocked := []byte("zcdropiangt")
	base := map[byte]float64{}
	for _, c := range unlocked {
		base[c] = 1
	}
	weak := map[byte]float64{'z': 100}
	counts := func(weights map[byte]float64) map[byte]int {
		g := NewGenerator(m, unlocked, weights, rand.New(rand.NewSource(42)))
		cnt := map[byte]int{}
		for i := 0; i < 5000; i++ {
			for _, c := range g.Word(2, 7) {
				cnt[byte(c)]++
			}
		}
		return cnt
	}
	plain := counts(base)
	boosted := counts(weak)
	if boosted['z'] <= plain['z'] {
		t.Fatalf("expected z to appear more when boosted: plain=%d boosted=%d", plain['z'], boosted['z'])
	}
}

func TestGeneratorDeterministicWithSeed(t *testing.T) {
	m := Train([]string{"the", "hen", "ten"})
	g1 := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(7)))
	g2 := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(7)))
	if !reflect.DeepEqual(g1.Lesson(100), g2.Lesson(100)) {
		t.Fatal("same seed must produce identical lessons")
	}
}

func TestLessonReachesTarget(t *testing.T) {
	m := Train([]string{"the", "hen", "ten", "net"})
	g := NewGenerator(m, []byte("enth"), nil, rand.New(rand.NewSource(3)))
	words := g.Lesson(30)
	total := 0
	for i, w := range words {
		total += len(w)
		if i < len(words)-1 {
			total++ // space
		}
	}
	if total < 30 {
		t.Fatalf("lesson has %d chars, want >= 30", total)
	}
	if total > 60 {
		t.Fatalf("lesson overshot target: %d chars", total)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/engine/ -run TestGenerator -v`
Expected: FAIL — `NewGenerator` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/engine/generator.go`:

```go
package engine

import "math/rand"

// Generator samples word-shaped strings over an unlocked letter set, with
// per-letter weights that bias which letters appear.
type Generator struct {
	model    *Model
	unlocked [26]bool
	weights  [26]float64
	rnd      *rand.Rand
}

// NewGenerator builds a generator for the given unlocked letters and weights.
// A nil weights map defaults every letter to weight 1.0.
func NewGenerator(m *Model, unlocked []byte, weights map[byte]float64, rnd *rand.Rand) *Generator {
	g := &Generator{model: m, rnd: rnd}
	for _, b := range unlocked {
		if b >= 'a' && b <= 'z' {
			g.unlocked[b-'a'] = true
		}
	}
	for i := 0; i < 26; i++ {
		g.weights[i] = 1.0
	}
	for b, w := range weights {
		if b >= 'a' && b <= 'z' {
			g.weights[b-'a'] = w
		}
	}
	return g
}

// pick draws a letter from probs, weighted by letter weights and restricted to
// the unlocked set. Returns ok=false only if no unlocked letter has weight.
func (g *Generator) pick(probs [26]float64) (byte, bool) {
	var total float64
	var weighted [26]float64
	for i := 0; i < 26; i++ {
		if g.unlocked[i] {
			weighted[i] = probs[i] * g.weights[i]
			total += weighted[i]
		}
	}
	if total <= 0 {
		return 0, false
	}
	r := g.rnd.Float64() * total
	for i := 0; i < 26; i++ {
		r -= weighted[i]
		if r <= 0 {
			return byte('a' + i), true
		}
	}
	return 'z', true
}

// Word samples one word with length in [minLen, maxLen].
func (g *Generator) Word(minLen, maxLen int) string {
	if maxLen < minLen {
		maxLen = minLen
	}
	n := minLen + g.rnd.Intn(maxLen-minLen+1)
	out := make([]byte, 0, n)
	for len(out) < n {
		first, ok := g.pick(g.model.starts)
		if !ok {
			return ""
		}
		out = append(out, first)
		for len(out) < n {
			next, ok := g.pick(g.model.next[first-'a'])
			if !ok {
				break
			}
			out = append(out, next)
			first = next
		}
	}
	return string(out)
}

// Lesson generates words until the joined text (spaces count toward the
// target) reaches targetChars. No trailing space after the final word.
func (g *Generator) Lesson(targetChars int) []string {
	var words []string
	total := 0
	for total < targetChars {
		w := g.Word(2, 7)
		words = append(words, w)
		total += len(w)
		if total < targetChars {
			total++ // space separator
		}
	}
	return words
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/engine/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/generator.go internal/engine/generator_test.go
git commit -m "feat: weighted pseudo-word generator over unlocked letters"
```

---

### Task 5: Engine — Letter Sets, Weights, and Unlocking

**Files:**
- Create: `internal/engine/lessons.go`
- Test: `internal/engine/lessons_test.go`

**Interfaces:**
- Consumes: `KeyStats`/`KeyMap`/`Confidence`/`IsConfident`/`TargetWPM` (Task 3).
- Produces:
  - `var LetterFreq = []byte("eniarltosudycghpmkbwfzvxqj")`
  - `var BaseFreq map[byte]float64` — English letter frequencies in percent
  - `func InitialLetters() []byte` — `eniarlt`
  - `func UnlockedSet(stored string) []byte` — validates `stored` is a prefix of `LetterFreq`, else returns `InitialLetters()`
  - `func NextLetter(unlocked []byte, stats KeyMap, targetWPM float64) (byte, bool)` — next frequency letter if all unlocked are confident
  - `func ComputeWeights(unlocked []byte, stats KeyMap, mode string) map[byte]float64` — exercise: `BaseFreq × (1 + 3×(1−conf))`, weakest key gets ×2 more; any other mode: `BaseFreq` unchanged

- [ ] **Step 1: Write the failing test**

`internal/engine/lessons_test.go`:

```go
package engine

import "testing"

func TestInitialLetters(t *testing.T) {
	if got := string(InitialLetters()); got != "eniarlt" {
		t.Fatalf("InitialLetters() = %q, want %q", got, "eniarlt")
	}
}

func TestUnlockedSetValidation(t *testing.T) {
	if got := string(UnlockedSet("")); got != "eniarlt" {
		t.Fatalf("empty stored = %q, want initial set", got)
	}
	if got := string(UnlockedSet("eniarltosu")); got != "eniarltosu" {
		t.Fatalf("valid prefix = %q, want unchanged", got)
	}
	if got := string(UnlockedSet("zqxj")); got != "eniarlt" {
		t.Fatalf("invalid stored = %q, want initial set", got)
	}
}

func TestNextLetter(t *testing.T) {
	confident := func() KeyMap {
		km := KeyMap{}
		for _, c := range "eniarlt" {
			km[string(c)] = &KeyStats{Samples: 100, Errors: 1, Speed: 40}
		}
		return km
	}
	unlocked := InitialLetters()
	next, ok := NextLetter(unlocked, confident(), 35)
	if !ok || next != 'o' {
		t.Fatalf("NextLetter = (%q, %v), want ('o', true)", next, ok)
	}
	km := confident()
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 40}
	if got, ok := NextLetter(unlocked, km, 35); ok {
		t.Fatalf("expected no unlock with a weak key, got %q", got)
	}
}

func TestComputeWeightsExercise(t *testing.T) {
	km := KeyMap{}
	km["e"] = &KeyStats{Samples: 100, Errors: 0, Speed: 40}  // strong
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20} // weak
	w := ComputeWeights(InitialLetters(), km, "exercise")
	if w['t'] <= w['e'] {
		t.Fatalf("weak key t should outweigh strong key e: t=%v e=%v", w['t'], w['e'])
	}
}

func TestComputeWeightsPractice(t *testing.T) {
	km := KeyMap{}
	km["t"] = &KeyStats{Samples: 100, Errors: 30, Speed: 20}
	w := ComputeWeights(InitialLetters(), km, "practice")
	if w['t'] != BaseFreq['t'] || w['e'] != BaseFreq['e'] {
		t.Fatalf("practice mode must not adapt: t=%v e=%v", w['t'], w['e'])
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/engine/ -run TestInitial -v`
Expected: FAIL — `InitialLetters` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/engine/lessons.go`:

```go
package engine

// LetterFreq orders the alphabet by English letter frequency (keybr's order).
var LetterFreq = []byte("eniarltosudycghpmkbwfzvxqj")

// BaseFreq holds approximate English letter frequencies in percent.
var BaseFreq = map[byte]float64{
	'e': 12.7, 't': 9.1, 'a': 8.2, 'o': 7.5, 'i': 7.0, 'n': 6.7, 's': 6.3,
	'h': 6.1, 'r': 6.0, 'd': 4.3, 'l': 4.0, 'c': 2.8, 'u': 2.8, 'm': 2.4,
	'w': 2.4, 'f': 2.2, 'g': 2.0, 'y': 2.0, 'p': 1.9, 'b': 1.5, 'v': 1.0,
	'k': 0.8, 'j': 0.15, 'x': 0.15, 'q': 0.10, 'z': 0.07,
}

// InitialLetters is the starting unlocked set: the 7 most frequent letters.
func InitialLetters() []byte {
	return append([]byte(nil), LetterFreq[:7]...)
}

// UnlockedSet validates stored unlock progress: it must be a prefix of
// LetterFreq, otherwise the initial set is used.
func UnlockedSet(stored string) []byte {
	if len(stored) > 0 && len(stored) <= len(LetterFreq) {
		valid := true
		for i := 0; i < len(stored); i++ {
			if stored[i] != LetterFreq[i] {
				valid = false
				break
			}
		}
		if valid {
			return []byte(stored)
		}
	}
	return InitialLetters()
}

// NextLetter returns the next letter to unlock (in frequency order) when every
// currently unlocked letter is confident.
func NextLetter(unlocked []byte, stats KeyMap, targetWPM float64) (byte, bool) {
	if len(unlocked) >= len(LetterFreq) {
		return 0, false
	}
	for _, b := range unlocked {
		if !IsConfident(stats[string(b)], targetWPM) {
			return 0, false
		}
	}
	return LetterFreq[len(unlocked)], true
}

// ComputeWeights returns per-letter weights for lesson generation. In exercise
// mode, weak keys get a boost proportional to their lack of confidence, and the
// weakest key gets an extra current-key boost. Any other mode returns base
// frequencies unchanged.
func ComputeWeights(unlocked []byte, stats KeyMap, mode string) map[byte]float64 {
	weights := make(map[byte]float64, len(unlocked))
	var weakest byte
	weakestConf := 2.0
	for _, b := range unlocked {
		w := BaseFreq[b]
		if mode == "exercise" {
			conf := Confidence(stats[b], TargetWPM)
			w *= 1 + (1-conf)*3
			if conf < weakestConf {
				weakestConf = conf
				weakest = b
			}
		}
		weights[b] = w
	}
	if mode == "exercise" && weakestConf < 1 {
		weights[weakest] *= 2
	}
	return weights
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/engine/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/lessons.go internal/engine/lessons_test.go
git commit -m "feat: unlocked letter sets, weak-key weighting, unlock logic"
```

---

### Task 6: Engine — Lesson Runner

**Files:**
- Create: `internal/engine/runner.go`
- Test: `internal/engine/runner_test.go`

**Interfaces:**
- Consumes: `KeyMap`/`CloneKeys`/`ComputeWPM`/`ComputeAccuracy` (Task 3).
- Produces:
  - `type SessionStats struct { StartedAt time.Time; Duration time.Duration; Chars int; Errors int; WPM float64; Accuracy float64 }`
  - `type Runner struct { ... }`
  - `func NewRunner(words []string, initial KeyMap) *Runner` — deep-copies `initial` so lesson stats accumulate without mutating persisted state
  - `func (r *Runner) Target() byte` — next char to type; `0` when done
  - `func (r *Runner) Press(b byte)` — correct press advances; wrong press records an error on the intended key and does NOT advance
  - `func (r *Runner) Done() bool`
  - `func (r *Runner) Stats() KeyMap`
  - `func (r *Runner) Pos() int` — absolute index of the current target in the joined text (for rendering)
  - `func (r *Runner) Result() SessionStats`

Typing model: the cursor advances only on the correct character. A space separates words; there is no trailing space after the final word (the lesson ends on its last character). Errors accrue to the key that SHOULD have been pressed.

- [ ] **Step 1: Write the failing test**

`internal/engine/runner_test.go`:

```go
package engine

import "testing"

func TestRunnerAdvancesOnCorrect(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	if r.Target() != 't' {
		t.Fatalf("Target() = %q, want t", r.Target())
	}
	r.Press('t')
	if r.Target() != 'h' {
		t.Fatalf("Target() = %q, want h", r.Target())
	}
	ks := r.Stats().Get("t")
	if ks.Samples != 1 || ks.Errors != 0 {
		t.Fatalf("t stats = %+v, want 1 sample 0 errors", ks)
	}
}

func TestRunnerErrorDoesNotAdvance(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	r.Press('x')
	if r.Target() != 't' {
		t.Fatalf("Target() = %q, want t (no advance on error)", r.Target())
	}
	ks := r.Stats().Get("t")
	if ks.Samples != 0 || ks.Errors != 1 {
		t.Fatalf("t stats = %+v, want 0 samples 1 error", ks)
	}
}

func TestRunnerSpaceBetweenWords(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if r.Target() != ' ' {
		t.Fatalf("Target() = %q, want space", r.Target())
	}
	r.Press(' ')
	if r.Target() != 'n' {
		t.Fatalf("Target() = %q, want n", r.Target())
	}
}

func TestRunnerCompletesWithoutTrailingSpace(t *testing.T) {
	r := NewRunner([]string{"the"}, KeyMap{})
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if !r.Done() {
		t.Fatal("runner should be done after last char of last word")
	}
}

func TestRunnerResult(t *testing.T) {
	r := NewRunner([]string{"ab"}, KeyMap{})
	r.Press('a')
	r.Press('x') // error
	r.Press('b')
	if !r.Done() {
		t.Fatal("expected done")
	}
	res := r.Result()
	if res.Chars != 2 || res.Errors != 1 {
		t.Fatalf("result = %+v, want 2 chars 1 error", res)
	}
	if res.Accuracy != 2.0/3.0 {
		t.Fatalf("accuracy = %v, want %v", res.Accuracy, 2.0/3.0)
	}
}

func TestRunnerAccumulatesOntoInitialStats(t *testing.T) {
	initial := KeyMap{}
	initial.Get("t").Samples = 10
	r := NewRunner([]string{"the"}, initial)
	r.Press('t')
	if r.Stats().Get("t").Samples != 11 {
		t.Fatalf("samples = %d, want 11 (accumulated)", r.Stats().Get("t").Samples)
	}
	if initial.Get("t").Samples != 10 {
		t.Fatal("NewRunner must not mutate the caller's map")
	}
}

func TestRunnerPos(t *testing.T) {
	r := NewRunner([]string{"the", "net"}, KeyMap{})
	// "the net": the space is index 3, 'n' is index 4.
	for _, c := range "the" {
		r.Press(byte(c))
	}
	if r.Pos() != 3 {
		t.Fatalf("Pos() = %d, want 3 (the space)", r.Pos())
	}
	r.Press(' ')
	if r.Pos() != 4 {
		t.Fatalf("Pos() = %d, want 4 (the n)", r.Pos())
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/engine/ -run TestRunner -v`
Expected: FAIL — `NewRunner` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/engine/runner.go`:

```go
package engine

import "time"

// SessionStats summarizes one finished lesson.
type SessionStats struct {
	StartedAt time.Time
	Duration  time.Duration
	Chars     int
	Errors    int
	WPM       float64
	Accuracy  float64
}

// Runner types through a lesson's words, tracking per-key and session stats.
type Runner struct {
	words       []string
	wordIdx     int
	charIdx     int
	stats       KeyMap
	errCount    int
	correct     int
	start       time.Time
	targetSetAt time.Time
	now         func() time.Time
	done        bool
}

// NewRunner starts typing through words, accumulating onto a copy of initial
// stats so the caller's map is never mutated mid-lesson.
func NewRunner(words []string, initial KeyMap) *Runner {
	start := time.Now()
	return &Runner{
		words:       words,
		stats:       CloneKeys(initial),
		start:       start,
		targetSetAt: start,
		now:         time.Now,
	}
}

// Target returns the next character to type, or 0 when the lesson is done.
func (r *Runner) Target() byte {
	if r.done || r.wordIdx >= len(r.words) {
		return 0
	}
	w := r.words[r.wordIdx]
	if r.charIdx >= len(w) {
		return ' '
	}
	return w[r.charIdx]
}

// Press records a keystroke. Correct presses advance and update the key's
// speed; wrong presses count as errors on the key that should have been
// pressed and do not advance.
func (r *Runner) Press(b byte) {
	if r.done {
		return
	}
	t := r.Target()
	if b != t {
		r.errCount++
		r.stats.Get(string(t)).Errors++
		return
	}
	ks := r.stats.Get(string(t))
	ks.Samples++
	ks.Elapsed += r.now().Sub(r.targetSetAt)
	ks.Speed = ComputeWPM(ks.Samples, ks.Elapsed)
	r.correct++
	if t == ' ' {
		r.wordIdx++
		r.charIdx = 0
	} else {
		r.charIdx++
	}
	r.targetSetAt = r.now()
	if r.wordIdx >= len(r.words) ||
		(r.wordIdx == len(r.words)-1 && r.charIdx >= len(r.words[r.wordIdx])) {
		r.done = true
	}
}

// Done reports whether the lesson text has been fully typed.
func (r *Runner) Done() bool { return r.done }

// Stats returns the accumulated per-key stats. Callers must not mutate.
func (r *Runner) Stats() KeyMap { return r.stats }

// Pos returns the absolute index of the current target within the joined text.
func (r *Runner) Pos() int {
	n := 0
	for i := 0; i < r.wordIdx && i < len(r.words); i++ {
		n += len(r.words[i]) + 1
	}
	n += r.charIdx
	if n > r.fullLen() {
		n = r.fullLen()
	}
	return n
}

func (r *Runner) fullLen() int {
	n := 0
	for i, w := range r.words {
		n += len(w)
		if i < len(r.words)-1 {
			n++
		}
	}
	return n
}

// Result computes session stats for the finished lesson.
func (r *Runner) Result() SessionStats {
	d := r.now().Sub(r.start)
	return SessionStats{
		StartedAt: r.start,
		Duration:  d,
		Chars:     r.correct,
		Errors:    r.errCount,
		WPM:       ComputeWPM(r.correct, d),
		Accuracy:  ComputeAccuracy(r.correct, r.correct+r.errCount),
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/engine/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/engine/runner.go internal/engine/runner_test.go
git commit -m "feat: lesson runner with per-key error tracking"
```

---

### Task 7: Store — Atomic JSON Persistence

**Files:**
- Create: `internal/store/store.go`
- Test: `internal/store/store_test.go`

**Interfaces:**
- Consumes: `engine.KeyStats`, `engine.SessionStats`, `engine.TargetWPM`, `engine.DefaultLessonLen` (Tasks 3, 6).
- Produces:
  - `const MaxHistory = 50`
  - `type Settings struct { TargetWPM float64; LessonLen int; Mode string; Unlocked string }` — json tags: `target_wpm`, `lesson_len`, `mode`, `unlocked`
  - `type Data struct { Version int; Keys map[string]engine.KeyStats; Settings Settings; History []engine.SessionStats }` — json tags: `version`, `keys`, `settings`, `history`
  - `func DefaultData() *Data`
  - `func DataDir() (string, error)` — `CLACK_DATA_DIR` override, else `$XDG_DATA_HOME/clack`, else `~/.local/share/clack`
  - `func Path() (string, error)` — `DataDir()/stats.json`
  - `func Load() (*Data, error)` — missing file → defaults; corrupt file → backed up to `stats.json.bak`, defaults returned
  - `func Save(d *Data) error` — atomic: temp file + `os.Rename`
  - `func MergeLesson(d *Data, ks engine.KeyMap, s engine.SessionStats)` — replaces `d.Keys` with the runner's accumulated map, appends to history, bounds history at `MaxHistory`

- [ ] **Step 1: Write the failing test**

`internal/store/store_test.go`:

```go
package store

import (
	"os"
	"path/filepath"
	"testing"

	"clack/internal/engine"
)

func TestSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d := DefaultData()
	d.Keys["e"] = engine.KeyStats{Key: "e", Samples: 10}
	if err := Save(d); err != nil {
		t.Fatal(err)
	}
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Keys["e"].Samples != 10 {
		t.Fatalf("loaded e samples = %d, want 10", got.Keys["e"].Samples)
	}
}

func TestLoadMissingReturnsDefault(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Keys) != 0 {
		t.Fatal("expected empty keys map")
	}
	if d.Settings.TargetWPM != engine.TargetWPM {
		t.Fatalf("target wpm = %v, want %v", d.Settings.TargetWPM, engine.TargetWPM)
	}
	if d.Settings.Mode != "exercise" {
		t.Fatalf("mode = %q, want exercise", d.Settings.Mode)
	}
}

func TestLoadCorruptBacksUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLACK_DATA_DIR", dir)
	p, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Keys) != 0 {
		t.Fatal("expected fresh data after corrupt file")
	}
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatalf("expected corrupt file backed up: %v", err)
	}
}

func TestMergeLessonBoundsHistory(t *testing.T) {
	d := DefaultData()
	ks := engine.KeyMap{}
	ks.Get("e").Samples = 3
	for i := 0; i < 60; i++ {
		MergeLesson(d, ks, engine.SessionStats{Chars: i})
	}
	if len(d.History) != MaxHistory {
		t.Fatalf("history length = %d, want %d", len(d.History), MaxHistory)
	}
	if d.Keys["e"].Samples != 3 {
		t.Fatalf("keys merged: e samples = %d, want 3", d.Keys["e"].Samples)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/store/ -v`
Expected: FAIL — `DefaultData` undefined.

- [ ] **Step 3: Write minimal implementation**

`internal/store/store.go`:

```go
// Package store persists trainer state as JSON in the XDG data dir.
package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"clack/internal/engine"
)

// MaxHistory bounds the persisted session history.
const MaxHistory = 50

// Settings are user-tunable trainer options, persisted with the stats.
type Settings struct {
	TargetWPM float64 `json:"target_wpm"`
	LessonLen int     `json:"lesson_len"`
	Mode      string  `json:"mode"`
	Unlocked  string  `json:"unlocked"`
}

// Data is the entire persisted state.
type Data struct {
	Version  int                        `json:"version"`
	Keys     map[string]engine.KeyStats `json:"keys"`
	Settings Settings                   `json:"settings"`
	History  []engine.SessionStats      `json:"history"`
}

// DefaultData returns fresh state with sane defaults.
func DefaultData() *Data {
	return &Data{
		Version: 1,
		Keys:    map[string]engine.KeyStats{},
		Settings: Settings{
			TargetWPM: engine.TargetWPM,
			LessonLen: engine.DefaultLessonLen,
			Mode:      "exercise",
		},
		History: []engine.SessionStats{},
	}
}

// DataDir returns the data directory, honoring CLACK_DATA_DIR (used by tests).
func DataDir() (string, error) {
	if d := os.Getenv("CLACK_DATA_DIR"); d != "" {
		return d, nil
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		base = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(base, "clack"), nil
}

// Path returns the stats file path.
func Path() (string, error) {
	dir, err := DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "stats.json"), nil
}

// Load reads the stats file. A missing file returns defaults; a corrupt file
// is backed up to stats.json.bak and defaults are returned.
func Load() (*Data, error) {
	p, err := Path()
	if err != nil {
		return DefaultData(), err
	}
	raw, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return DefaultData(), nil
	}
	if err != nil {
		return DefaultData(), err
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		_ = os.Rename(p, p+".bak")
		return DefaultData(), nil
	}
	if d.Keys == nil {
		d.Keys = map[string]engine.KeyStats{}
	}
	if d.History == nil {
		d.History = []engine.SessionStats{}
	}
	return &d, nil
}

// Save writes the stats file atomically (temp file + rename).
func Save(d *Data) error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// MergeLesson folds a finished lesson into persistent state: per-key stats are
// replaced by the runner's accumulated map (which already includes prior
// history), and the session is appended to the bounded history.
func MergeLesson(d *Data, ks engine.KeyMap, s engine.SessionStats) {
	for k, v := range ks {
		d.Keys[k] = *v
	}
	d.History = append(d.History, s)
	if len(d.History) > MaxHistory {
		d.History = append([]engine.SessionStats(nil), d.History[len(d.History)-MaxHistory:]...)
	}
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/store/ -v`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/store/store.go internal/store/store_test.go
git commit -m "feat: atomic JSON store with corrupt-file recovery"
```

---

### Task 8: UI — App Shell and Practice Rendering

**Files:**
- Create: `internal/ui/styles.go`
- Create: `internal/ui/app.go`
- Create: `internal/ui/practice.go` (view only — input comes in Task 9)
- Test: `internal/ui/smoke_test.go`

**Interfaces:**
- Consumes: `engine` (all of Tasks 2–6), `store` (Task 7), `wordlist` (Task 1).
- Produces:
  - `type Styles struct` with fields `header, done, current, error, rest, footer, title lipgloss.Style`
  - `func DefaultStyles() Styles`
  - `type screen int` with constants `screenPractice, screenResults, screenProgress`
  - `type Model struct` with fields `data *store.Data; screen screen; rnd *rand.Rand; runner *engine.Runner; words []string; result engine.SessionStats; unlocked byte; lastErr bool; styles Styles; width int; height int`
  - `func New() tea.Model`
  - `func (m *Model) Init() tea.Cmd`
  - `func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd)` — window size + ctrl+c only (typing handled in Task 9)
  - `func (m *Model) View() string`
  - unexported: `func (m *Model) startLesson()`, `func (m *Model) viewPractice() string`, `func (m *Model) renderText() string`

`startLesson` is the single place that builds a lesson: train the model once per lesson (fast — ~148k words, tens of ms), compute unlocked letters from persisted state, compute weights, generate words, and start a Runner seeded with a clone of persisted per-key stats.

- [ ] **Step 1: Fetch the test-only dependency**

```bash
cd /home/ben/github/clack
go get github.com/charmbracelet/x/exp/teatest@latest
```

Expected: added to `go.mod`/`go.sum`.

- [ ] **Step 2: Write the failing smoke test**

`internal/ui/smoke_test.go`:

```go
package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/exp/teatest"
)

func TestBootRendersPractice(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	tm := teatest.NewTestModel(t, New(), teatest.WithInitialTermSize(120, 30))
	teatest.WaitFor(t, tm.Output(), func(b []byte) bool {
		return bytes.Contains(b, []byte("exercise")) && bytes.Contains(b, []byte("target"))
	}, teatest.WithDuration(3*time.Second))
	tm.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	tm.WaitFinished(t, teatest.WithFinalTimeout(3*time.Second))
}
```

- [ ] **Step 3: Run test to verify it fails**

Run: `go test ./internal/ui/ -run TestBootRendersPractice -v`
Expected: FAIL — `New` undefined.

- [ ] **Step 4: Write the implementation**

`internal/ui/styles.go`:

```go
package ui

import "github.com/charmbracelet/lipgloss"

// Styles centralizes all lipgloss styling.
type Styles struct {
	header  lipgloss.Style
	done    lipgloss.Style
	current lipgloss.Style
	error   lipgloss.Style
	rest    lipgloss.Style
	footer  lipgloss.Style
	title   lipgloss.Style
}

// DefaultStyles returns the standard palette.
func DefaultStyles() Styles {
	return Styles{
		header:  lipgloss.NewStyle().Foreground(lipgloss.Color("250")),
		done:    lipgloss.NewStyle().Foreground(lipgloss.Color("15")),
		current: lipgloss.NewStyle().Bold(true).Background(lipgloss.Color("45")).Foreground(lipgloss.Color("0")),
		error:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("196")),
		rest:    lipgloss.NewStyle().Foreground(lipgloss.Color("240")),
		footer:  lipgloss.NewStyle().Foreground(lipgloss.Color("245")),
		title:   lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("45")),
	}
}
```

`internal/ui/app.go`:

```go
// Package ui implements the Bubble Tea front end over the engine.
package ui

import (
	"math/rand"
	"time"

	"clack/internal/engine"
	"clack/internal/store"
	"clack/internal/wordlist"

	"github.com/charmbracelet/bubbletea"
)

type screen int

const (
	screenPractice screen = iota
	screenResults
	screenProgress
)

// Model is the root Bubble Tea model.
type Model struct {
	data     *store.Data
	screen   screen
	rnd      *rand.Rand
	runner   *engine.Runner
	words    []string
	result   engine.SessionStats
	unlocked byte // 0 = none; set when a key unlocks at lesson end
	lastErr  bool // true while the current char is showing an error
	styles   Styles
	width    int
	height   int
}

// New loads persisted state and returns the app model.
func New() tea.Model {
	d, err := store.Load()
	if err != nil {
		d = store.DefaultData()
	}
	return &Model{
		data:   d,
		rnd:    rand.New(rand.NewSource(time.Now().UnixNano())),
		styles: DefaultStyles(),
	}
}

func (m *Model) Init() tea.Cmd {
	m.startLesson()
	return tea.HideCursor
}

// startLesson builds a fresh lesson from the current settings and stats.
func (m *Model) startLesson() {
	model := engine.Train(wordlist.Words())
	unlocked := engine.UnlockedSet(m.data.Settings.Unlocked)
	weights := engine.ComputeWeights(unlocked, m.data.Keys, m.data.Settings.Mode)
	gen := engine.NewGenerator(model, unlocked, weights, m.rnd)
	m.words = gen.Lesson(m.data.Settings.LessonLen)
	m.runner = engine.NewRunner(m.words, engine.CloneKeys(m.data.Keys))
	m.unlocked = 0
	m.lastErr = false
	m.screen = screenPractice
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		switch m.screen {
		case screenPractice:
			return m.updatePractice(msg)
		}
	}
	return m, nil
}

func (m *Model) View() string {
	switch m.screen {
	case screenPractice:
		return m.viewPractice()
	}
	return ""
}
```

`internal/ui/practice.go` (view only — `updatePractice` grows in Task 9):

```go
package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func (m *Model) updatePractice(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC {
		return m, tea.Quit
	}
	return m, nil
}

func (m *Model) viewPractice() string {
	r := m.runner.Result()
	var b strings.Builder
	b.WriteString(m.styles.header.Render(fmt.Sprintf(
		"%s · target %d · %d wpm · %.0f%% acc",
		m.data.Settings.Mode, m.data.Settings.LessonLen, int(r.WPM), r.Accuracy*100,
	)))
	b.WriteString("\n\n")
	b.WriteString(m.renderText())
	b.WriteString("\n\n" + m.styles.footer.Render("Tab mode · ctrl+p progress · ctrl+c quit"))
	return lipgloss.NewStyle().Width(m.width).Padding(0, 1).Render(b.String())
}

// renderText lays out the lesson words wrapped to the terminal width and
// colors completed text, the current character (red when lastErr), and the
// remaining text.
func (m *Model) renderText() string {
	width := m.width - 4
	if width < 20 {
		width = 20
	}
	var tokens []string
	for i, w := range m.words {
		if i > 0 {
			tokens = append(tokens, " ")
		}
		tokens = append(tokens, w)
	}
	var lines [][]string
	var line []string
	lineLen := 0
	for _, t := range tokens {
		if lineLen+len(t) > width && len(line) > 0 {
			lines = append(lines, line)
			line = nil
			lineLen = 0
		}
		line = append(line, t)
		lineLen += len(t)
	}
	if len(line) > 0 {
		lines = append(lines, line)
	}
	pos := m.runner.Pos()
	current := m.styles.current
	if m.lastErr {
		current = m.styles.error
	}
	idx := 0
	var out strings.Builder
	for _, toks := range lines {
		for _, t := range toks {
			switch {
			case idx+len(t) <= pos:
				out.WriteString(m.styles.done.Render(t))
			case idx >= pos:
				out.WriteString(m.styles.rest.Render(t))
			default:
				off := pos - idx
				if off > 0 {
					out.WriteString(m.styles.done.Render(t[:off]))
				}
				out.WriteString(current.Render(t[off : off+1]))
				if off+1 < len(t) {
					out.WriteString(m.styles.rest.Render(t[off+1:]))
				}
			}
			idx += len(t)
		}
		out.WriteString("\n")
	}
	return out.String()
}
```

- [ ] **Step 5: Run test to verify it passes**

Run: `go test ./internal/ui/ -v`
Expected: PASS (smoke test boots the app, renders "exercise ... target", exits on ctrl+c).

- [ ] **Step 6: Commit**

```bash
git add internal/ui
git commit -m "feat: UI shell with practice screen rendering"
```

---

### Task 9: UI — Typing Input and Lesson Completion

**Files:**
- Modify: `internal/ui/practice.go` (full `updatePractice`)
- Modify: `internal/ui/app.go` (add `finishLesson`; add `screenResults` to `Update`/`View`)
- Create: `internal/ui/results.go` (update + view for the results screen)
- Test: `internal/ui/app_test.go`

**Interfaces:**
- Consumes: `store.MergeLesson`, `store.Save` (Task 7), `runner` (Task 6).
- Produces:
  - `func (m *Model) updatePractice(msg tea.KeyMsg) (tea.Model, tea.Cmd)` — full: ctrl+c quit, Tab mode toggle (restarts lesson), a–z/space typing, sets `lastErr` on wrong press, calls `finishLesson` when the runner is done
  - unexported: `func (m *Model) finishLesson()`, `func (m *Model) updateResults(msg tea.KeyMsg) (tea.Model, tea.Cmd)`, `func (m *Model) viewResults() string`, `func (m *Model) worstKeys(n int) []string`

`finishLesson` computes the session result, merges into persisted state, saves (the only save point), and switches to the results screen. Unlock handling lands in Task 10.

- [ ] **Step 1: Write the failing tests**

`internal/ui/app_test.go`:

```go
package ui

import (
	"math/rand"
	"strings"
	"testing"

	"clack/internal/store"

	"github.com/charmbracelet/bubbletea"
)

func testModel(t *testing.T) *Model {
	t.Helper()
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	m := &Model{data: d, rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	return m
}

func pressRune(t *testing.T, m *Model, b byte) {
	t.Helper()
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{rune(b)}})
}

func TestTypingCompletesLesson(t *testing.T) {
	m := testModel(t)
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	if len(m.data.History) != 1 {
		t.Fatalf("history length = %d, want 1", len(m.data.History))
	}
	total := 0
	for _, ks := range m.data.Keys {
		total += ks.Samples
	}
	if total != 12 {
		t.Fatalf("total samples = %d, want 12 (all lesson chars typed)", total)
	}
	if !strings.Contains(m.View(), "Lesson complete") {
		t.Fatal("expected results view after lesson")
	}
}

func TestErrorKeepsPosition(t *testing.T) {
	m := testModel(t)
	target := m.runner.Target()
	wrong := byte('z')
	if wrong == target {
		wrong = 'y'
	}
	pressRune(t, m, wrong)
	if m.runner.Target() != target {
		t.Fatal("wrong key must not advance the cursor")
	}
	if m.runner.Stats().Get(string(target)).Errors != 1 {
		t.Fatal("expected one error recorded on the target key")
	}
	if !m.lastErr {
		t.Fatal("expected error state for red rendering")
	}
}

func TestModeToggle(t *testing.T) {
	m := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.data.Settings.Mode != "practice" {
		t.Fatalf("mode = %q, want practice", m.data.Settings.Mode)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.data.Settings.Mode != "exercise" {
		t.Fatalf("mode = %q, want exercise", m.data.Settings.Mode)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/ui/ -run TestTypingCompletesLesson -v`
Expected: FAIL — typing keys are ignored (`updatePractice` only quits).

- [ ] **Step 3: Implement typing and lesson completion**

Replace the body of `updatePractice` in `internal/ui/practice.go`:

```go
func (m *Model) updatePractice(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyTab:
		if m.data.Settings.Mode == "exercise" {
			m.data.Settings.Mode = "practice"
		} else {
			m.data.Settings.Mode = "exercise"
		}
		m.startLesson()
		return m, nil
	case tea.KeyRunes:
		if len(msg.Runes) == 1 {
			b := msg.Runes[0]
			if (b >= 'a' && b <= 'z') || b == ' ' {
				target := m.runner.Target()
				m.runner.Press(byte(b))
				m.lastErr = target != 0 && byte(b) != target
				if m.runner.Done() {
					m.finishLesson()
				}
			}
		}
	}
	return m, nil
}
```

Add to `internal/ui/app.go` (after `startLesson`):

```go
// finishLesson computes results, persists, and moves to the results screen.
func (m *Model) finishLesson() {
	m.result = m.runner.Result()
	store.MergeLesson(m.data, m.runner.Stats(), m.result)
	_ = store.Save(m.data)
	m.screen = screenResults
}
```

Extend `Update` in `internal/ui/app.go` — add `screenResults` to the screen switch:

```go
		case screenResults:
			return m.updateResults(msg)
```

Extend `View` in `internal/ui/app.go`:

```go
	case screenResults:
		return m.viewResults()
```

Create `internal/ui/results.go`:

```go
package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbletea"
)

func (m *Model) updateResults(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEnter:
		m.startLesson()
	case tea.KeyEsc:
		m.screen = screenPractice
	}
	return m, nil
}

func (m *Model) viewResults() string {
	r := m.result
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Lesson complete") + "\n\n")
	fmt.Fprintf(&b, "WPM:      %.0f\n", r.WPM)
	fmt.Fprintf(&b, "Accuracy: %.1f%%\n", r.Accuracy*100)
	fmt.Fprintf(&b, "Errors:   %d\n", r.Errors)
	b.WriteString("\nWorst keys:\n")
	for _, k := range m.worstKeys(3) {
		ks := m.data.Keys[k]
		fmt.Fprintf(&b, "  %s: %.0f%% errors\n", k, float64(ks.Errors)/float64(ks.Samples)*100)
	}
	b.WriteString("\n" + m.styles.footer.Render("enter next lesson · ctrl+p progress · ctrl+c quit"))
	return b.String()
}

// worstKeys returns the up-to-n keys with the highest error rate.
func (m *Model) worstKeys(n int) []string {
	type scored struct {
		key  string
		rate float64
	}
	var all []scored
	for k, ks := range m.data.Keys {
		if ks.Samples == 0 {
			continue
		}
		all = append(all, scored{k, float64(ks.Errors) / float64(ks.Samples)})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].rate > all[j].rate })
	out := make([]string, 0, n)
	for i := 0; i < n && i < len(all); i++ {
		out = append(out, all[i].key)
	}
	return out
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/ui/ -v`
Expected: PASS (typing, error, mode-toggle, and smoke tests).

- [ ] **Step 5: Commit**

```bash
git add internal/ui
git commit -m "feat: typing input, lesson completion, results screen"
```

---

### Task 10: UI — Progress Screen and Unlock Toast

**Files:**
- Modify: `internal/ui/app.go` (unlock check in `finishLesson`; `screenProgress` in `Update`/`View`)
- Modify: `internal/ui/practice.go` (ctrl+p opens progress)
- Modify: `internal/ui/results.go` (unlock toast in `viewResults`)
- Create: `internal/ui/progress.go`
- Test: modify `internal/ui/app_test.go` (add unlock + progress tests)

**Interfaces:**
- Consumes: `engine.NextLetter`, `engine.UnlockedSet`, `engine.LetterFreq`, `engine.Confidence` (Tasks 3, 5).
- Produces:
  - unexported: `func (m *Model) updateProgress(msg tea.KeyMsg) (tea.Model, tea.Cmd)`, `func (m *Model) viewProgress() string`

Unlock flow (in `finishLesson`, exercise mode only): after merging stats, if `NextLetter` returns a letter, append it to `Settings.Unlocked` (a prefix of `LetterFreq`, so `UnlockedSet` accepts it next session) and set `m.unlocked` for the toast.

- [ ] **Step 1: Write the failing tests**

Append to `internal/ui/app_test.go`:

```go
func TestUnlockOnConfidentStats(t *testing.T) {
	t.Setenv("CLACK_DATA_DIR", t.TempDir())
	d, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	d.Settings.LessonLen = 12
	for _, c := range engine.InitialLetters() {
		d.Keys[string(c)] = engine.KeyStats{
			Key:     string(c),
			Samples: 50,
			Elapsed: 15 * time.Second,
			Speed:   40,
		}
	}
	m := &Model{data: d, rnd: rand.New(rand.NewSource(1)), styles: DefaultStyles()}
	m.startLesson()
	guard := 0
	for m.screen != screenResults {
		pressRune(t, m, m.runner.Target())
		guard++
		if guard > 200 {
			t.Fatal("lesson did not finish")
		}
	}
	if m.unlocked != 'o' {
		t.Fatalf("unlocked = %q, want %q", m.unlocked, 'o')
	}
	if !strings.Contains(m.data.Settings.Unlocked, "o") {
		t.Fatal("expected 'o' persisted in unlocked settings")
	}
	if !strings.Contains(m.View(), "Unlocked") {
		t.Fatal("expected unlock toast on results view")
	}
}

func TestProgressView(t *testing.T) {
	m := testModel(t)
	m.Update(tea.KeyMsg{Type: tea.KeyCtrlP})
	if m.screen != screenProgress {
		t.Fatal("expected progress screen")
	}
	v := m.View()
	for _, s := range []string{"Key progress", "unlocked", "locked"} {
		if !strings.Contains(v, s) {
			t.Fatalf("progress view missing %q", s)
		}
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.screen != screenPractice {
		t.Fatal("expected back to practice")
	}
}
```

Add imports `"clack/internal/engine"` and `"time"` to `internal/ui/app_test.go`.

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/ui/ -run TestUnlock -v`
Expected: FAIL — `finishLesson` never unlocks and `viewProgress` is undefined.

- [ ] **Step 3: Implement unlock logic and progress screen**

In `internal/ui/app.go`, extend `finishLesson`:

```go
func (m *Model) finishLesson() {
	m.result = m.runner.Result()
	store.MergeLesson(m.data, m.runner.Stats(), m.result)
	if m.data.Settings.Mode == "exercise" {
		unlocked := engine.UnlockedSet(m.data.Settings.Unlocked)
		if next, ok := engine.NextLetter(unlocked, m.data.Keys, m.data.Settings.TargetWPM); ok {
			m.data.Settings.Unlocked = string(append(unlocked, next))
			m.unlocked = next
		}
	}
	_ = store.Save(m.data)
	m.screen = screenResults
}
```

Add `screenProgress` to the `Update` screen switch in `internal/ui/app.go`:

```go
		case screenProgress:
			return m.updateProgress(msg)
```

Add `screenProgress` to `View`:

```go
	case screenProgress:
		return m.viewProgress()
```

In `internal/ui/practice.go`, add a `tea.KeyCtrlP` case to `updatePractice`:

```go
	case tea.KeyCtrlP:
		m.screen = screenProgress
		return m, nil
```

In `internal/ui/results.go`, add a `tea.KeyCtrlP` case to `updateResults` (alongside `enter`/`esc`):

```go
	case tea.KeyCtrlP:
		m.screen = screenProgress
```

In `internal/ui/results.go`, add the toast to `viewResults` (before the footer line):

```go
	if m.unlocked != 0 {
		b.WriteString("\n" + m.styles.title.Render("Unlocked: "+string(m.unlocked)) + "\n")
	}
```

Create `internal/ui/progress.go`:

```go
package ui

import (
	"fmt"
	"strings"

	"clack/internal/engine"

	"github.com/charmbracelet/bubbletea"
)

func (m *Model) updateProgress(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyCtrlC:
		return m, tea.Quit
	case tea.KeyEsc, tea.KeyCtrlP:
		m.screen = screenPractice
	}
	return m, nil
}

func (m *Model) viewProgress() string {
	unlocked := engine.UnlockedSet(m.data.Settings.Unlocked)
	var b strings.Builder
	b.WriteString(m.styles.title.Render("Key progress") + "\n\n")
	b.WriteString("key  samples  errors  wpm  conf  state\n")
	for _, c := range engine.LetterFreq {
		ks := m.data.Keys[string(c)]
		state := "locked"
		for _, u := range unlocked {
			if u == c {
				state = "unlocked"
			}
		}
		fmt.Fprintf(&b, "%s   %6d  %5d  %4.0f  %3.0f%%  %s\n",
			string(c), ks.Samples, ks.Errors, ks.Speed,
			engine.Confidence(&ks, m.data.Settings.TargetWPM)*100, state)
	}
	b.WriteString("\n" + m.styles.footer.Render("esc back · ctrl+c quit"))
	return b.String()
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/ui/ -v`
Expected: PASS (all UI tests).

- [ ] **Step 5: Commit**

```bash
git add internal/ui
git commit -m "feat: progress screen and unlock toast"
```

---

### Task 11: Entry Point, README, and Full Verification

**Files:**
- Create: `cmd/clack/main.go`
- Create: `README.md`
- Verify: `go build ./...`, `go vet ./...`, `go test ./...`

**Interfaces:**
- Consumes: `ui.New()` (Task 8).
- Produces: the `clack` binary and user documentation.

- [ ] **Step 1: Write the entry point**

`cmd/clack/main.go`:

```go
package main

import (
	"fmt"
	"os"

	"clack/internal/ui"

	"github.com/charmbracelet/bubbletea"
)

func main() {
	p := tea.NewProgram(ui.New(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "clack:", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Write the README**

`README.md`:

```markdown
# clack

An offline, keybr-style touch-typing trainer for the terminal. Built with Go and Bubble Tea.

Clack adapts to you the way keybr.com does: it starts with the most frequent
letters, generates word-shaped lesson text from a phonetic model trained on
common English words, weights text toward the keys you're weakest on, and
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

1. Train a bigram model from the word list — how often each letter follows another.
2. Sample word-shaped strings from the model, restricted to unlocked letters,
   weighted by per-key weakness (exercise mode) or base frequencies (practice mode).
3. Track per-key samples, errors, and speed; persist after every lesson.
4. When every unlocked key clears the target speed with ≤4% errors and ≥50
   samples, the next most frequent letter unlocks.
```

- [ ] **Step 3: Full verification**

```bash
go build ./...
go vet ./...
go test ./... -count=1
```

Expected: all commands succeed; all tests PASS.

- [ ] **Step 4: Manual smoke run (optional but recommended)**

```bash
go run ./cmd/clack
```

Expected: the app boots to the practice screen in the alt screen, typing a–z/space advances the cursor, Tab toggles mode, ctrl+p shows the progress table, ctrl+c exits. Quit and confirm `~/.local/share/clack/stats.json` was created.

- [ ] **Step 5: Commit**

```bash
git add cmd/clack README.md
git commit -m "feat: clack binary entry point and documentation"
```

---

## Self-Review Notes

- Spec coverage: architecture (Tasks 1–11), engine/UI split (constraint enforced by imports), per-key stats (3, 6), phonetic model (2, 4), adaptive weighting (5), unlock (5, 10), modes (5, 9), screens (8, 9, 10), persistence (7), error handling (7 corrupt-file, 9 typing filter, seeded alphabet in `InitialLetters`), testing (every task; property-style generator tests in 4).
- Typing keys never collide with commands: mode/progress/quit live on Tab/ctrl+p/ctrl+c.
- `Settings.Unlocked` stays a prefix of `LetterFreq` by construction (`NextLetter` appends `LetterFreq[len(unlocked)]`), so `UnlockedSet` validation never resets progress.
