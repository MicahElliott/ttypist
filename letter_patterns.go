package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"golang.org/x/term"
)

func offerLetterPatternRound(in *os.File, out io.Writer, result TrainingRoundResult, config InteractiveConfig, meta roundMetadata) error {
	letters := missedTargetLetters(result.Attempts)
	if len(letters) == 0 || in == nil {
		return nil
	}

	fmt.Fprintf(out, "\r\nMissed target letters: %s\r\n", strings.ToUpper(string(letters)))
	fmt.Fprint(out, "Press <P> for a letter-pattern drill, or <ENTER> to continue.\r\n")
	choice, err := readLetterPatternChoice(in)
	if err != nil || choice != 'p' {
		return err
	}
	return runLetterPatternRound(in, out, result, config, meta)
}

func runLetterPatternRound(in *os.File, out io.Writer, result TrainingRoundResult, config InteractiveConfig, meta roundMetadata) error {
	letters := missedTargetLetters(result.Attempts)
	patternText, err := missedLettersPattern(letters)
	if err != nil {
		return nil
	}

	targets, err := selectLetterPatternTargets(config.Selection, patternText)
	if err != nil {
		if errors.Is(err, ErrNotEnoughWords) {
			fmt.Fprint(out, "No matching dictionary words were found.\r\n")
			return nil
		}
		return err
	}

	patternConfig := config
	patternConfig.OfferLetterPatterns = false
	patternConfig.Selection.Activity = "patterns"
	patternConfig.Selection.Pattern = patternText
	patternConfig.Selection.Seed = retrySeed(config.Selection.Seed, 1)
	patternMeta := roundMetadata{
		Activity:    "patterns",
		Attempt:     1,
		Detail:      "LETTERS " + strings.ToUpper(string(letters)),
		TargetWPM:   meta.TargetWPM,
		MinAccuracy: meta.MinAccuracy,
	}
	_, patternErr := runTrainingRound(targets, patternConfig, patternMeta, in, out)
	if errors.Is(patternErr, ErrThresholdNotMet) || errors.Is(patternErr, ErrRoundAborted) {
		return nil
	}
	return patternErr
}

func readLetterPatternChoice(in *os.File) (rune, error) {
	oldState, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return 0, fmt.Errorf("could not switch terminal to raw mode: %w", err)
	}
	defer term.Restore(int(in.Fd()), oldState)

	reader := bufio.NewReader(in)
	for {
		input, ok, err := readInput(reader)
		if err != nil {
			return 0, err
		}
		if !ok {
			continue
		}
		switch input.Kind {
		case InputCtrlC:
			return 0, ErrSessionInterrupted
		case InputReturn:
			return '\r', nil
		case InputRune:
			if input.Rune == 'p' || input.Rune == 'P' {
				return 'p', nil
			}
		}
	}
}

func missedLettersPattern(letters []rune) (string, error) {
	class := make([]rune, 0, len(letters))
	seen := make(map[rune]bool, len(letters))
	for _, letter := range letters {
		if letter < 'a' || letter > 'z' || seen[letter] {
			continue
		}
		seen[letter] = true
		class = append(class, letter)
	}
	if len(class) == 0 {
		return "", errors.New("missed letters contain no lowercase letters")
	}
	return "^[a-z]*[" + regexp.QuoteMeta(string(class)) + "][a-z]*$", nil
}

func selectLetterPatternTargets(selection SessionSelection, patternText string) ([]string, error) {
	dictionary := DefaultDictionary()
	if selection.Dictionary != "" {
		data, err := os.ReadFile(selection.Dictionary)
		if err != nil {
			return nil, fmt.Errorf("read dictionary file: %w", err)
		}
		dictionary, err = ParseDictionaryData(data)
		if err != nil {
			return nil, fmt.Errorf("parse dictionary file: %w", err)
		}
	}
	poolStart, poolEnd := 1, 200
	if selection.Pool != "" {
		var err error
		poolStart, poolEnd, err = parsePool(selection.Pool)
		if err != nil {
			return nil, err
		}
	}
	pattern, err := regexp.Compile(patternText)
	if err != nil {
		return nil, err
	}
	candidateCount := 0
	excluded := excludedWordSet(selection.Excluded)
	for _, entry := range dictionary.Entries() {
		if entry.Rank < poolStart || entry.Rank > poolEnd || !usableDictionaryWord(entry.Word) {
			continue
		}
		if _, ok := excluded[entry.Word]; ok || !pattern.MatchString(entry.Word) {
			continue
		}
		candidateCount++
	}
	if candidateCount == 0 {
		return nil, ErrNotEnoughWords
	}
	count := selection.Count
	if count > candidateCount {
		count = candidateCount
	}
	return dictionary.Select(SelectionConfig{
		Count:         count,
		PoolStart:     poolStart,
		PoolEnd:       poolEnd,
		Pattern:       pattern,
		ExcludedWords: selection.Excluded,
		Seed:          retrySeed(selection.Seed, 1),
	})
}
