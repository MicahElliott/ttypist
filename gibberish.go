package main

import (
	"bufio"
	_ "embed"
	"errors"
	"fmt"
	"math/rand"
	"strconv"
	"strings"
)

var ErrNotEnoughPseudoWords = errors.New("not enough pseudo-words")

//go:embed data/keybr-pseudo-words.txt
var embeddedKeybrPseudoWords []byte

type keybrPseudoWord struct {
	Level int
	Word  string
}

var keybrPseudoWordCorpus = mustParseKeybrPseudoWords()

func mustParseKeybrPseudoWords() []keybrPseudoWord {
	scanner := bufio.NewScanner(strings.NewReader(string(embeddedKeybrPseudoWords)))
	words := make([]keybrPseudoWord, 0)
	for line := 1; scanner.Scan(); line++ {
		fields := strings.Fields(scanner.Text())
		if len(fields) != 2 {
			panic(fmt.Sprintf("invalid pseudo-word at line %d", line))
		}
		level, err := strconv.Atoi(fields[0])
		if err != nil || level < 0 {
			panic(fmt.Sprintf("invalid pseudo-word level at line %d", line))
		}
		words = append(words, keybrPseudoWord{Level: level, Word: fields[1]})
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
	return words
}

func keybrPseudoWordsFor(level int, letters string, focus rune) []string {
	words := make([]string, 0)
	for _, candidate := range keybrPseudoWordCorpus {
		if candidate.Level != level || !strings.ContainsRune(candidate.Word, focus) || !wordUsesOnly(candidate.Word, letters) {
			continue
		}
		words = append(words, candidate.Word)
	}
	return words
}

func mixKeybrTargets(targets []string, level int, letters string, focus rune, seed int64) ([]string, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	pseudoWords := keybrPseudoWordsFor(level, letters, focus)
	naturalWords := make(map[string]struct{}, len(targets))
	for _, word := range targets {
		naturalWords[word] = struct{}{}
	}
	filtered := pseudoWords[:0]
	for _, word := range pseudoWords {
		if _, exists := naturalWords[word]; !exists {
			filtered = append(filtered, word)
		}
	}
	if len(filtered) < 1 {
		return nil, fmt.Errorf("%w for keybr level %d", ErrNotEnoughPseudoWords, level+1)
	}

	pseudoCount := (len(targets) + 2) / 3
	if pseudoCount > len(filtered) {
		pseudoCount = len(filtered)
	}
	random := rand.New(rand.NewSource(seed ^ int64(level+1)*0x9e3779b9))
	random.Shuffle(len(filtered), func(i, j int) {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	})
	result := append([]string(nil), targets...)
	random.Shuffle(len(result), func(i, j int) {
		result[i], result[j] = result[j], result[i]
	})
	copy(result[:pseudoCount], filtered[:pseudoCount])
	random.Shuffle(len(result), func(i, j int) {
		result[i], result[j] = result[j], result[i]
	})
	return result, nil
}

func wordUsesOnly(word, letters string) bool {
	for _, char := range word {
		if !strings.ContainsRune(letters, char) {
			return false
		}
	}
	return true
}
