package main

import (
	"os"
	"regexp"
	"testing"
)

func TestMissedLettersPatternMatchesWordsContainingTargetLetters(t *testing.T) {
	patternText, err := missedLettersPattern([]rune{'m', 'n', 'm'})
	if err != nil {
		t.Fatal(err)
	}
	pattern := regexp.MustCompile(patternText)
	for _, word := range []string{"man", "none", "time"} {
		if !pattern.MatchString(word) {
			t.Fatalf("pattern %q does not match %q", patternText, word)
		}
	}
	if pattern.MatchString("echo") {
		t.Fatalf("pattern %q matches word without missed letters", patternText)
	}
}

func TestMissedLettersPatternRejectsUnsupportedLetters(t *testing.T) {
	if _, err := missedLettersPattern([]rune{'M', '?'}); err == nil {
		t.Fatal("missed letters pattern accepted unsupported letters")
	}
}

func TestSelectLetterPatternTargetsUsesAvailableMatches(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	if err := os.WriteFile(dictionary, []byte("1\t1\tman\n2\t1\tmap\n3\t1\techo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	targets, err := selectLetterPatternTargets(SessionSelection{
		Count:      5,
		Pool:       "1-3",
		Dictionary: dictionary,
		Seed:       1,
	}, "^[a-z]*[m][a-z]*$")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("pattern targets = %v, want both available matches", targets)
	}
}
