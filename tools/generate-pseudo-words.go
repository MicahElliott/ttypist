//go:build ignore

// Generate the checked-in keybr pseudo-word corpus from the default dictionary.
// Run from the repository root with:
//
//	go run ./tools/generate-pseudo-words.go
package main

import (
	"bufio"
	"fmt"
	"math"
	"math/rand"
	"os"
	"strconv"
	"strings"
)

const (
	defaultDictionaryPath = "data/10k-3.num"
	pseudoWordsPath       = "data/keybr-pseudo-words.txt"
	baseLetters           = "eniarl"
	progression           = "tosudycghpmkbwfzvxqj"
	wordsPerLevel         = 80
	minWordLength         = 3
	maxWordLength         = 10
)

type dictionaryEntry struct {
	word      string
	frequency int
}

type transition struct {
	next   byte
	weight float64
}

func main() {
	entries, dictionary := readDictionary(defaultDictionaryPath)
	model := buildModel(entries)
	random := rand.New(rand.NewSource(20261006))

	file, err := os.Create(pseudoWordsPath)
	if err != nil {
		panic(err)
	}
	defer file.Close()
	writer := bufio.NewWriter(file)
	defer writer.Flush()

	seen := make(map[string]bool)
	for level := 0; level < len(progression); level++ {
		allowed := baseLetters + progression[:level+1]
		focus := progression[level]
		count := 0
		for attempts := 0; count < wordsPerLevel && attempts < wordsPerLevel*1000; attempts++ {
			word := generateWord(model, allowed, focus, random)
			if word == "" || dictionary[word] || seen[word] {
				continue
			}
			seen[word] = true
			if _, err := fmt.Fprintf(writer, "%d\t%s\n", level, word); err != nil {
				panic(err)
			}
			count++
		}
		if count != wordsPerLevel {
			panic(fmt.Sprintf("generated %d/%d words for level %d", count, wordsPerLevel, level))
		}
	}
}

func readDictionary(path string) ([]dictionaryEntry, map[string]bool) {
	file, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer file.Close()

	entries := make([]dictionaryEntry, 0)
	dictionary := make(map[string]bool)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.SplitN(scanner.Text(), "\t", 3)
		if len(fields) != 3 || fields[2] == "" || !isLowerASCIIWord(fields[2]) {
			continue
		}
		frequency, err := strconv.Atoi(fields[1])
		if err != nil || frequency < 1 {
			continue
		}
		entries = append(entries, dictionaryEntry{word: fields[2], frequency: frequency})
		dictionary[fields[2]] = true
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
	return entries, dictionary
}

func buildModel(entries []dictionaryEntry) map[string][]transition {
	model := make(map[string]map[byte]float64)
	for _, entry := range entries {
		// Log weighting keeps common words influential without letting "the"
		// dominate every generated word.
		weight := math.Log1p(float64(entry.frequency))
		padded := "   " + entry.word + " "
		for index := 3; index < len(padded); index++ {
			context := padded[index-3 : index]
			if model[context] == nil {
				model[context] = make(map[byte]float64)
			}
			model[context][padded[index]] += weight
		}
	}

	result := make(map[string][]transition, len(model))
	for context, choices := range model {
		transitions := make([]transition, 0, len(choices))
		for next, weight := range choices {
			transitions = append(transitions, transition{next: next, weight: weight})
		}
		result[context] = transitions
	}
	return result
}

func generateWord(model map[string][]transition, allowed string, focus byte, random *rand.Rand) string {
	for attempt := 0; attempt < 100; attempt++ {
		word := make([]byte, 0, maxWordLength)
		context := "   "
		for len(word) < maxWordLength {
			choices := make([]transition, 0)
			for _, choice := range model[context] {
				if choice.next == ' ' {
					if len(word) >= minWordLength {
						choices = append(choices, choice)
					}
				} else if strings.ContainsRune(allowed, rune(choice.next)) {
					choices = append(choices, choice)
				}
			}
			if len(choices) == 0 {
				break
			}
			next := weightedChoice(choices, random)
			if next == ' ' {
				if strings.ContainsRune(string(word), rune(focus)) {
					return string(word)
				}
				break
			}
			word = append(word, next)
			context = context[1:] + string(next)
		}
	}
	return ""
}

func weightedChoice(choices []transition, random *rand.Rand) byte {
	total := 0.0
	for _, choice := range choices {
		total += choice.weight
	}
	value := random.Float64() * total
	for _, choice := range choices {
		value -= choice.weight
		if value < 0 {
			return choice.next
		}
	}
	return choices[len(choices)-1].next
}

func isLowerASCIIWord(word string) bool {
	if len(word) < minWordLength {
		return false
	}
	for _, char := range []byte(word) {
		if char < 'a' || char > 'z' {
			return false
		}
	}
	return true
}
