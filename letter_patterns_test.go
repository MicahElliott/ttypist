package main

import (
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
