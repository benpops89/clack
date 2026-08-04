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
