package engine

import "testing"

func confidentStats(keys []byte) KeyMap {
	stats := KeyMap{}
	for _, key := range keys {
		stats[string(key)] = &KeyStats{Key: string(key), Samples: 100, Errors: 1, Speed: 40}
	}
	return stats
}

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

func TestLayoutDoesNotUnlockWithWeakKey(t *testing.T) {
	p := DefaultLayout()
	stats := confidentStats(p.InitialKeys())
	stats["t"].Errors = 10
	if next, ok := p.NextUnlockGroup(p.InitialKeys(), stats, 35); ok {
		t.Fatalf("unexpected unlock: %q", next)
	}
}
