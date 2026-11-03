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
	screenLanding screen = iota
	screenPractice
	screenResults
	screenProgress
)

// Model is the root Bubble Tea model.
type Model struct {
	data          *store.Data
	profile       engine.LayoutProfile
	screen        screen
	prevScreen    screen
	rnd           *rand.Rand
	runner        *engine.Runner
	words         []string
	result        engine.SessionStats
	unlockedGroup string // newest unlocked group, set when a group unlocks
	landing       landingState
	styles        Styles
	width         int
	height        int
}

// New loads persisted state and returns the app model.
func New() tea.Model {
	d, err := store.Load()
	if err != nil {
		d = store.DefaultData()
	}
	return &Model{
		data:    d,
		profile: engine.DefaultLayout(),
		rnd:     rand.New(rand.NewSource(time.Now().UnixNano())),
		styles:  DefaultStyles(),
	}
}

func (m *Model) Init() tea.Cmd {
	m.screen = screenLanding
	return tea.HideCursor
}

func (m *Model) keyMap() engine.KeyMap {
	km := make(engine.KeyMap, len(m.data.Keys))
	for k, v := range m.data.Keys {
		c := v
		km[k] = &c
	}
	return km
}

// startLesson builds a fresh lesson from the current settings and stats.
func (m *Model) startLesson() {
	if m.profile.ID == "" {
		m.profile = engine.DefaultLayout()
	}
	unlocked := m.profile.UnlockedKeys(m.data.Settings.Unlocked)
	weights := engine.ComputeWeights(unlocked, m.keyMap(), m.data.Settings.Mode)
	gen := engine.NewGenerator(wordlist.Words(), unlocked, weights, engine.TokenMode(m.data.Settings.TokenMode), m.rnd)
	m.words = gen.Lesson(m.data.Settings.LessonLen)
	m.runner = engine.NewRunner(m.words, m.keyMap())
	m.unlockedGroup = ""
	m.screen = screenPractice
}

// finishLesson computes results, persists, checks for unlocks, and moves to
// the results screen.
func (m *Model) finishLesson() {
	m.result = m.runner.Result()
	store.MergeLesson(m.data, m.runner.Stats(), m.result)
	if m.data.Settings.Mode == "exercise" {
		unlocked := m.profile.UnlockedKeys(m.data.Settings.Unlocked)
		gate := m.profile.EvaluateGate(unlocked, m.keyMap(), m.data.Settings.TargetWPM, m.data.Settings.LessonsSinceUnlock)
		if gate.CanUnlock {
			m.data.Settings.Unlocked = string(unlocked) + string(gate.NextGroup)
			m.data.Settings.LessonsSinceUnlock = 0
			m.unlockedGroup = string(gate.NextGroup)
		} else {
			m.data.Settings.LessonsSinceUnlock++
		}
	}
	_ = store.Save(m.data)
	m.screen = screenResults
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		return m, nil
	case tea.KeyMsg:
		switch m.screen {
		case screenLanding:
			return m.updateLanding(msg)
		case screenPractice:
			return m.updatePractice(msg)
		case screenResults:
			return m.updateResults(msg)
		case screenProgress:
			return m.updateProgress(msg)
		}
	}
	return m, nil
}

func (m *Model) View() string {
	switch m.screen {
	case screenLanding:
		return m.viewLanding()
	case screenPractice:
		return m.viewPractice()
	case screenResults:
		return m.viewResults()
	case screenProgress:
		return m.viewProgress()
	}
	return ""
}
