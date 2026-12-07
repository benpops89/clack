package engine

import "testing"

func confidentStats(keys []byte) KeyMap {
	stats := KeyMap{}
	for _, key := range keys {
		stats[string(key)] = &KeyStats{Key: string(key), Samples: 100, Errors: 1, Speed: 40}
	}
	return stats
}

func testProfile() LayoutProfile {
	return LayoutProfile{
		ID: "colemak-dhm-corne", Name: "Colemak-DHm · Corne",
		Rows:         []LayoutRow{{Left: "qwfpb", Right: "jluy"}, {Left: "arstg", Right: "mneio"}, {Left: "zxcdv", Right: "kh"}},
		Initial:      "arstgmneio",
		UnlockGroups: []string{"arstgmneio", "qwfpbjluy", "zxcdvkh"},
	}
}

func TestFixtureProfile(t *testing.T) {
	p := testProfile()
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
	p := testProfile()
	if got := string(p.UnlockedKeys("")); got != "arstgmneio" {
		t.Fatalf("empty unlock = %q", got)
	}
	stats := confidentStats(p.InitialKeys())
	next, ok := p.NextUnlockGroup(p.InitialKeys(), stats, 35)
	if !ok || string(next) != "qwfpbjluy" {
		t.Fatalf("next = %q, ok=%v", next, ok)
	}
}

func TestLayoutRejectsMalformedUnlocks(t *testing.T) {
	p := testProfile()
	if got := string(p.UnlockedKeys("eniarlt")); got != "arstgmneio" {
		t.Fatalf("old frequency unlock = %q", got)
	}
	if p.Validate() != nil {
		t.Fatal("fixture profile must validate")
	}
}

func TestLayoutDoesNotUnlockWhenTooManyKeysAreWeak(t *testing.T) {
	p := testProfile()
	stats := confidentStats(p.InitialKeys())
	// The fast path needs 8 of 10 home-row keys; three weak keys block it.
	stats["t"].Speed = 5
	stats["r"].Speed = 5
	stats["s"].Speed = 5
	if next, ok := p.NextUnlockGroup(p.InitialKeys(), stats, 35); ok {
		t.Fatalf("unexpected unlock: %q", next)
	}
}

// statsFor builds stats for keys at the given speed and error rate.
func statsFor(keys string, speed float64, samples int, errors int) KeyMap {
	km := KeyMap{}
	for _, c := range keys {
		km[string(c)] = &KeyStats{Key: string(c), Samples: samples, Errors: errors, Speed: speed}
	}
	return km
}

func TestGateFastPathAllowsOneStraggler(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1] // home + top (19 keys)
	km := statsFor(unlocked, 40, 100, 0)
	// One top-row key is slow: still 8 of 9 confident.
	km["q"] = &KeyStats{Key: "q", Samples: 100, Errors: 0, Speed: 10}
	st := p.EvaluateGate([]byte(unlocked), km, 35, 0)
	if !st.CanUnlock {
		t.Fatalf("expected unlock with one straggler: %+v", st)
	}
	if string(st.NextGroup) != "zxcdvkh" {
		t.Fatalf("next group = %q", st.NextGroup)
	}
}

func TestGateFastPathBlocksWithTwoWeakGroupKeys(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1]
	km := statsFor(unlocked, 40, 100, 0)
	km["q"] = &KeyStats{Key: "q", Samples: 100, Speed: 10}
	km["w"] = &KeyStats{Key: "w", Samples: 100, Speed: 10}
	if st := p.EvaluateGate([]byte(unlocked), km, 35, 0); st.CanUnlock {
		t.Fatalf("expected no unlock with two weak keys: %+v", st)
	}
}

func TestGateFastPathBlocksOnOlderRegression(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1]
	km := statsFor(unlocked, 40, 100, 0)
	km["a"] = &KeyStats{Key: "a", Samples: 100, Errors: 0, Speed: 12} // older key regressed
	if st := p.EvaluateGate([]byte(unlocked), km, 35, 0); st.CanUnlock {
		t.Fatalf("expected no unlock while an older key regressed: %+v", st)
	}
}

func TestGateBackstopUnlocksAfterLessons(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1]
	// Newest group is merely functional (below target speed, above loose floor).
	km := statsFor(unlocked, 40, 100, 0)
	for _, c := range p.UnlockGroups[1] {
		km[string(c)] = &KeyStats{Key: string(c), Samples: 100, Errors: 0, Speed: 25}
	}
	if st := p.EvaluateGate([]byte(unlocked), km, 35, BackstopLessons-1); st.CanUnlock {
		t.Fatalf("backstop fired too early: %+v", st)
	}
	if st := p.EvaluateGate([]byte(unlocked), km, 35, BackstopLessons); !st.CanUnlock {
		t.Fatalf("expected backstop unlock: %+v", st)
	}
}

func TestGateBackstopRespectsLooseFloor(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1]
	km := statsFor(unlocked, 40, 100, 0)
	// Two keys below the loose floor: the fast path fails (7 of 9 confident)
	// and the backstop must not paper over genuinely broken keys.
	km["q"] = &KeyStats{Key: "q", Samples: 100, Errors: 0, Speed: 5}
	km["w"] = &KeyStats{Key: "w", Samples: 100, Errors: 0, Speed: 5}
	if st := p.EvaluateGate([]byte(unlocked), km, 35, BackstopLessons+5); st.CanUnlock {
		t.Fatalf("backstop must not unlock broken keys: %+v", st)
	}
}

func TestGateFastPathToleratesOneBrokenKey(t *testing.T) {
	p := testProfile()
	unlocked := string(p.UnlockGroups[0]) + p.UnlockGroups[1]
	km := statsFor(unlocked, 40, 100, 0)
	km["q"] = &KeyStats{Key: "q", Samples: 100, Errors: 0, Speed: 5}
	st := p.EvaluateGate([]byte(unlocked), km, 35, 0)
	if !st.CanUnlock || !st.FastPath {
		t.Fatalf("one broken key must still allow the fast path: %+v", st)
	}
}

func TestGateReportsCounts(t *testing.T) {
	p := testProfile()
	unlocked := p.UnlockGroups[0]
	km := statsFor(string(unlocked), 40, 100, 0)
	st := p.EvaluateGate([]byte(unlocked), km, 35, 3)
	if st.GroupSize != 10 || st.Confident != 10 || st.Required != 8 {
		t.Fatalf("unexpected counts: %+v", st)
	}
	if st.LessonsSince != 3 || st.Backstop != BackstopLessons {
		t.Fatalf("unexpected lesson info: %+v", st)
	}
}

func TestRowsUnlocked(t *testing.T) {
	p := testProfile()
	if got := p.RowsUnlocked([]byte("arstgmneio")); got != 1 {
		t.Fatalf("home row rows = %d, want 1", got)
	}
	if got := p.RowsUnlocked([]byte("arstgmneioqwfpbjluy")); got != 2 {
		t.Fatalf("home+top rows = %d, want 2", got)
	}
	if got := p.RowsUnlocked([]byte("arstgmneioqwfpbjluyzxcdvkh")); got != 3 {
		t.Fatalf("all rows = %d, want 3", got)
	}
	if got := p.RowsUnlocked(nil); got != 1 {
		t.Fatalf("empty unlocked rows = %d, want 1", got)
	}
}

func TestGateUnlocksSevenKeyRow(t *testing.T) {
	p := LayoutProfile{
		ID: "dvorak", Name: "Dvorak",
		Rows:         []LayoutRow{{Left: "pyfgc", Right: "rl"}, {Left: "aoeui", Right: "dhtns"}, {Left: "qjkxb", Right: "mwvz"}},
		Initial:      "aoeuidhtns",
		UnlockGroups: []string{"aoeuidhtns", "pyfgcrl", "qjkxbmwvz"},
	}
	unlocked := []byte("aoeuidhtnspyfgcrl")
	stats := confidentStats([]byte("aoeuidhtnspyfgcr"))
	got := p.EvaluateGate(unlocked, stats, 35, 0)
	if got.Required != 6 || got.Confident != 6 {
		t.Fatalf("required/confident = %d/%d, want 6/6", got.Required, got.Confident)
	}
	if !got.CanUnlock {
		t.Fatal("7-key row should unlock at 6/7 confident")
	}
}
