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
