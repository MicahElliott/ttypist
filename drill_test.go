package main

import (
	"errors"
	"math/rand"
	"testing"
)

func TestRandomDrillTargetsAreDeterministicAndUseSelectedLetters(t *testing.T) {
	first, err := randomDrillTargets(40, "eta", 1, 1234)
	if err != nil {
		t.Fatal(err)
	}
	second, err := randomDrillTargets(40, "eta", 1, 1234)
	if err != nil {
		t.Fatal(err)
	}
	for index, word := range first {
		if word != second[index] {
			t.Fatalf("target %d = %q and %q, want deterministic output", index, word, second[index])
		}
		if len(word) < 1 || len(word) > 3 {
			t.Fatalf("stage 1 target %q has length %d, want 1-3", word, len(word))
		}
		for _, letter := range word {
			if letter != 'e' && letter != 't' && letter != 'a' {
				t.Fatalf("target %q contains letter %q outside eta", word, letter)
			}
		}
	}
}

func TestRandomDrillStageTwoUsesLongerRuns(t *testing.T) {
	targets, err := randomDrillTargets(40, "et", 2, rand.Int63())
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range targets {
		if len(target) < 3 || len(target) > 12 {
			t.Fatalf("stage 2 target %q has length %d, want 3-12", target, len(target))
		}
	}
}

func TestRandomDrillRejectsInvalidLettersAndStages(t *testing.T) {
	if _, err := randomDrillTargets(1, "eE", 1, 1); !errors.Is(err, errInvalidDrillLetters) {
		t.Fatalf("uppercase letters error = %v, want invalid letters", err)
	}
	if _, err := randomDrillTargets(1, "ee", 1, 1); !errors.Is(err, errInvalidDrillLetters) {
		t.Fatalf("duplicate letters error = %v, want invalid letters", err)
	}
	if _, err := randomDrillTargets(1, "et", 3, 1); err == nil {
		t.Fatal("stage 3 succeeded, want stage validation error")
	}
}
