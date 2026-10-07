package main

import (
	"strings"
	"testing"
)

func TestKeybrPseudoWordsRespectLevelLettersAndFocus(t *testing.T) {
	words := keybrPseudoWordsFor(0, "eniarlt", 't')
	if len(words) < 50 {
		t.Fatalf("level-zero pseudo-words = %d, want at least 50", len(words))
	}
	for _, word := range words {
		if !strings.ContainsRune(word, 't') || !wordUsesOnly(word, "eniarlt") {
			t.Fatalf("pseudo-word %q does not match level-zero filter", word)
		}
	}
}

func TestMixKeybrTargetsIsDeterministicAndKeepsCount(t *testing.T) {
	natural := []string{"retain", "later", "train", "linear", "entail", "alert"}
	first, err := mixKeybrTargets(natural, 0, "eniarlt", 't', 1234)
	if err != nil {
		t.Fatal(err)
	}
	second, err := mixKeybrTargets(natural, 0, "eniarlt", 't', 1234)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(first, " ") != strings.Join(second, " ") {
		t.Fatalf("same seed produced %v and %v", first, second)
	}
	if len(first) != len(natural) {
		t.Fatalf("mixed target count = %d, want %d", len(first), len(natural))
	}
	pseudo := 0
	for _, word := range first {
		if !containsWord(natural, word) {
			pseudo++
		}
	}
	if pseudo != 2 {
		t.Fatalf("mixed pseudo-word count = %d, want two of six", pseudo)
	}
}
