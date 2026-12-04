package main

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestDefaultDictionaryIsEmbedded(t *testing.T) {
	dictionary := DefaultDictionary()
	entries := dictionary.Entries()
	if len(entries) != 10000 {
		t.Fatalf("default dictionary entries = %d, want 10000", len(entries))
	}
	if got := entries[0]; got.Rank != 1 || got.Word != "!!WHOLE_CORPUS" {
		t.Fatalf("first dictionary entry = %+v, want rank 1 corpus marker", got)
	}
	if got := entries[1]; got.Rank != 2 || got.Word != "the" {
		t.Fatalf("second dictionary entry = %+v, want rank 2 the", got)
	}
}

func TestDictionarySelectionIsDeterministicAndFiltered(t *testing.T) {
	dictionary, err := ParseDictionary(strings.NewReader(strings.Join([]string{
		"1\t100\tone",
		"2\t90\ttwo",
		"3\t80\ttoo",
		"4\t70\ta_b",
		"5\t60\tno",
		"6\t50\tthree",
		"7\t40\tother",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	config := SelectionConfig{
		Count:     3,
		PoolStart: 1,
		PoolEnd:   6,
		Pattern:   regexp.MustCompile(`^t`),
		Seed:      42,
	}
	first, err := dictionary.Select(config)
	if err != nil {
		t.Fatal(err)
	}
	second, err := dictionary.Select(config)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("same selection config produced %v and %v", first, second)
	}
	wantSet := map[string]bool{"one": true, "two": true, "too": true, "three": true}
	for _, word := range first {
		if !wantSet[word] || !strings.HasPrefix(word, "t") {
			t.Fatalf("selected word %q does not satisfy pool and pattern", word)
		}
	}
}

func TestDictionarySelectionRejectsInsufficientMatches(t *testing.T) {
	dictionary, err := ParseDictionary(strings.NewReader("1\t1\tone\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = dictionary.Select(SelectionConfig{Count: 2, PoolStart: 1, PoolEnd: 1})
	if err == nil || !strings.Contains(err.Error(), ErrNotEnoughWords.Error()) {
		t.Fatalf("error = %v, want insufficient-word error", err)
	}
}

func TestDictionaryCountMatchesUsesSelectionFilters(t *testing.T) {
	dictionary, err := ParseDictionary(strings.NewReader("1\t1\tone\n2\t1\ttwo\n3\t1\tthree\n"))
	if err != nil {
		t.Fatal(err)
	}
	count, err := dictionary.CountMatches(SelectionConfig{
		PoolStart: 1,
		PoolEnd:   3,
		Pattern:   regexp.MustCompile(`^t`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("matching count = %d, want 2", count)
	}
}

func TestDictionarySelectionExcludesWordsBeforeCountingMatches(t *testing.T) {
	dictionary, err := ParseDictionary(strings.NewReader("1\t1\tone\n2\t1\ttwo\n3\t1\tthree\n"))
	if err != nil {
		t.Fatal(err)
	}
	targets, err := dictionary.Select(SelectionConfig{
		Count:         2,
		PoolStart:     1,
		PoolEnd:       3,
		ExcludedWords: []string{"two"},
		Seed:          7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || containsWord(targets, "two") {
		t.Fatalf("targets = %v, want two non-excluded words", targets)
	}
	_, err = dictionary.Select(SelectionConfig{
		Count:         3,
		PoolStart:     1,
		PoolEnd:       3,
		ExcludedWords: []string{"two"},
		Seed:          7,
	})
	if err == nil || !strings.Contains(err.Error(), ErrNotEnoughWords.Error()) {
		t.Fatalf("error = %v, want exclusion-aware insufficient-word error", err)
	}
}

func containsWord(words []string, wanted string) bool {
	for _, word := range words {
		if word == wanted {
			return true
		}
	}
	return false
}
