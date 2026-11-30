package main

// LetterMismatch describes one position where an entered word differs from
// its target. The recognizer intentionally only reports a single substitution
// so transpositions and other ambiguous edits remain unclassified.
type LetterMismatch struct {
	Position int
	Target   rune
	Entered  rune
}

func singleLetterMismatches(attempt Attempt) []LetterMismatch {
	target := []rune(attempt.Target)
	entered := []rune(attempt.Entered)
	if len(target) != len(entered) {
		return nil
	}

	mismatches := make([]LetterMismatch, 0, 1)
	for position := range target {
		if target[position] == entered[position] {
			continue
		}
		mismatches = append(mismatches, LetterMismatch{
			Position: position,
			Target:   target[position],
			Entered:  entered[position],
		})
		if len(mismatches) > 1 {
			return nil
		}
	}
	return mismatches
}

func missedTargetLetters(attempts []Attempt) []rune {
	seen := make(map[rune]bool)
	letters := make([]rune, 0)
	for _, attempt := range attempts {
		for _, mismatch := range singleLetterMismatches(attempt) {
			if seen[mismatch.Target] {
				continue
			}
			seen[mismatch.Target] = true
			letters = append(letters, mismatch.Target)
		}
	}
	return letters
}
