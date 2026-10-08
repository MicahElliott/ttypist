package main

import (
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"unicode"
)

var errInvalidDrillLetters = errors.New("drill letters must contain only unique lowercase ASCII letters")

func randomDrillTargets(count int, letters string, stage int, seed int64) ([]string, error) {
	letters, err := normalizeDrillLetters(letters)
	if err != nil {
		return nil, err
	}
	if stage < 1 || stage > 2 {
		return nil, fmt.Errorf("--stage must be 1 or 2")
	}
	random := rand.New(rand.NewSource(seed))
	targets := make([]string, count)
	for index := range targets {
		length := drillWordLength(random, stage)
		targets[index] = randomDrillWord(random, letters, length)
	}
	return targets, nil
}

func normalizeDrillLetters(letters string) (string, error) {
	if letters == "" {
		return "", errInvalidDrillLetters
	}
	seen := make(map[rune]bool, len(letters))
	var normalized strings.Builder
	for _, letter := range letters {
		if letter < 'a' || letter > 'z' || unicode.ToLower(letter) != letter || seen[letter] {
			return "", errInvalidDrillLetters
		}
		seen[letter] = true
		normalized.WriteRune(letter)
	}
	return normalized.String(), nil
}

func drillWordLength(random *rand.Rand, stage int) int {
	if stage == 1 {
		// Short groups spend most of their time on one or two letters, with
		// occasional three-letter transitions like the remembered tutor drills.
		return 1 + random.Intn(3)
	}
	return 3 + random.Intn(10)
}

func randomDrillWord(random *rand.Rand, letters string, length int) string {
	word := make([]byte, length)
	for index := range word {
		word[index] = letters[random.Intn(len(letters))]
	}
	return string(word)
}
