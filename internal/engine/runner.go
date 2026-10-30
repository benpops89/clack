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
	errPos      map[int]bool // absolute positions where an error was made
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
		errPos:      map[int]bool{},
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
		r.errPos[r.Pos()] = true
		return
	}
	ks := r.stats.Get(string(t))
	ks.Samples++
	// Cap how much a single keystroke contributes so pauses and idle time do
	// not drag the key's lifetime speed down.
	elapsed := r.now().Sub(r.targetSetAt)
	if elapsed < 0 {
		elapsed = 0
	}
	if elapsed > MaxKeyElapsed {
		elapsed = MaxKeyElapsed
	}
	ks.Elapsed += elapsed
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

// HadError reports whether an error was ever made at the absolute position
// pos within the joined lesson text.
func (r *Runner) HadError(pos int) bool { return r.errPos[pos] }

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
