package main

import (
	"bufio"
	"bytes"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestPrintTargetParagraphUsesTerminalSafeLineBreaks(t *testing.T) {
	var output bytes.Buffer
	printTargetParagraph(&output, []string{"two", "three", "four"}, Paragraph{Lines: []ParagraphLine{{Start: 0, End: 2}, {Start: 2, End: 3}}})
	if got, want := output.String(), "  \x1b[1mtwo three\x1b[0m\r\n  \x1b[1mfour\x1b[0m\r\n"; got != want {
		t.Fatalf("prompt output = %q, want %q", got, want)
	}
}

func TestPromptWidthUsesTerminalColumns(t *testing.T) {
	if got, want := promptWidth(120), 117; got != want {
		t.Fatalf("prompt width = %d, want %d", got, want)
	}
	if got, want := promptWidth(3), 77; got != want {
		t.Fatalf("narrow-terminal fallback width = %d, want %d", got, want)
	}
}

func TestReadInputMapsEditingKeysAndUTF8(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("é\b\x17 \r\x03"))

	input, ok, err := readInput(reader)
	if err != nil || !ok || input.Kind != InputRune || input.Rune != 'é' {
		t.Fatalf("first input = %+v, %v, %v", input, ok, err)
	}
	input, ok, err = readInput(reader)
	if err != nil || !ok || input.Kind != InputBackspace {
		t.Fatalf("backspace input = %+v, %v, %v", input, ok, err)
	}
	input, ok, err = readInput(reader)
	if err != nil || !ok || input.Kind != InputDeleteWord {
		t.Fatalf("delete-word input = %+v, %v, %v", input, ok, err)
	}
	input, ok, err = readInput(reader)
	if err != nil || !ok || input.Kind != InputSpace {
		t.Fatalf("space input = %+v, %v, %v", input, ok, err)
	}
	input, ok, err = readInput(reader)
	if err != nil || !ok || input.Kind != InputReturn {
		t.Fatalf("return input = %+v, %v, %v, want return event", input, ok, err)
	}
	input, ok, err = readInput(reader)
	if err != nil || !ok || input.Kind != InputCtrlC {
		t.Fatalf("ctrl-c input = %+v, %v, %v", input, ok, err)
	}
}

func TestReadInputDiscardsCSIArrowSequence(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("\x1b[Ax"))
	_, ok, err := readInput(reader)
	if err != nil || ok {
		t.Fatalf("escape input = %v, %v, want ignored", ok, err)
	}
	input, ok, err := readInput(reader)
	if err != nil || !ok || input.Kind != InputRune || input.Rune != 'x' {
		t.Fatalf("post-escape input = %+v, %v, %v", input, ok, err)
	}
}

func TestPracticeUsesUniqueMissedWordsRepeatedly(t *testing.T) {
	attempts := []Attempt{
		{Target: "when"},
		{Target: "when"},
		{Target: "from"},
	}
	words := practiceWords(attempts, false, 0, rand.New(rand.NewSource(1)))
	if len(words) != 6 {
		t.Fatalf("practice words = %v, want six words", words)
	}
	counts := map[string]int{}
	for _, word := range words {
		counts[word]++
	}
	if counts["when"] != 3 || counts["from"] != 3 {
		t.Fatalf("practice words = %v, want three repetitions of each target", words)
	}
	if strings.Join(words, " ") == "when when when when from from from from" {
		t.Fatalf("practice words = %v, want randomized order", words)
	}
}

func TestPracticeAddsRandomFourRuneChunks(t *testing.T) {
	words := practiceWords([]Attempt{{Target: "practice"}}, true, 0, rand.New(rand.NewSource(1)))
	if len(words) != 9 {
		t.Fatalf("practice words = %v, want three words and six chunks", words)
	}
	fullWords := 0
	chunks := 0
	for _, word := range words {
		switch {
		case word == "practice":
			fullWords++
		case len([]rune(word)) == 4:
			chunks++
		default:
			t.Fatalf("practice word = %q, want full target or four-rune chunk", word)
		}
	}
	if fullWords != 3 || chunks != 6 {
		t.Fatalf("practice words = %v, want three full words and six chunks", words)
	}
}

func TestPracticeWeightsWordsBySeverity(t *testing.T) {
	attempts := []Attempt{
		{Target: "missed-slow", Slow: true},
		{Target: "missed"},
		{Target: "really-slow", Correct: true, Slow: true, ExtraSlow: true},
		{Target: "slow", Correct: true, Slow: true},
	}
	words := practiceWords(attempts, false, 0, rand.New(rand.NewSource(1)))
	counts := map[string]int{}
	for _, word := range words {
		counts[word]++
	}
	for target, want := range map[string]int{
		"missed-slow": 4,
		"missed":      3,
		"really-slow": 2,
		"slow":        1,
	} {
		if counts[target] != want {
			t.Fatalf("%s count = %d, want %d in %v", target, counts[target], want, words)
		}
	}
}

func TestPracticeUsesHighestSeverityForRepeatedTarget(t *testing.T) {
	attempts := []Attempt{
		{Target: "same"},
		{Target: "same", Slow: true},
	}
	words := practiceWords(attempts, false, 0, rand.New(rand.NewSource(1)))
	if len(words) != practiceMissedSlowWeight || strings.Count(strings.Join(words, " "), "same") != practiceMissedSlowWeight {
		t.Fatalf("practice words = %v, want %d high-severity repetitions", words, practiceMissedSlowWeight)
	}
}

func TestPracticeIncludesSlowCorrectWords(t *testing.T) {
	session := &Session{attempts: []Attempt{
		{Target: "fast", Correct: true},
		{Target: "slow", Correct: true, Slow: true},
		{Target: "miss", Correct: false},
	}}
	practice := practiceAttempts(session)
	if len(practice) != 2 || practice[0].Target != "slow" || practice[1].Target != "miss" {
		t.Fatalf("practice attempts = %+v, want slow and missed attempts", practice)
	}
}

func TestSingleLetterMismatchesOnlyClassifiesOneSubstitution(t *testing.T) {
	got := singleLetterMismatches(Attempt{Target: "man", Entered: "han"})
	if want := []LetterMismatch{{Position: 0, Target: 'm', Entered: 'h'}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("single substitution = %+v, want %+v", got, want)
	}
	if got := singleLetterMismatches(Attempt{Target: "four", Entered: "foru"}); got != nil {
		t.Fatalf("transposition = %+v, want no classification", got)
	}
	if got := singleLetterMismatches(Attempt{Target: "man", Entered: "bad"}); got != nil {
		t.Fatalf("multiple substitutions = %+v, want no classification", got)
	}
}

func TestMissedTargetLettersAreUniqueAndOrdered(t *testing.T) {
	attempts := []Attempt{
		{Target: "man", Entered: "han"},
		{Target: "men", Entered: "met"},
		{Target: "four", Entered: "foru"},
		{Target: "map", Entered: "nap"},
	}
	if got, want := missedTargetLetters(attempts), []rune{'m', 'n'}; !reflect.DeepEqual(got, want) {
		t.Fatalf("missed target letters = %q, want %q", string(got), string(want))
	}
}

func TestWrongWordsDoNotShowTimingAndSubstitutionsAreUnderlined(t *testing.T) {
	var output bytes.Buffer
	printSessionSummary(&output, &Session{attempts: []Attempt{
		{Target: "man", Entered: "han", Correct: false, Duration: time.Second},
	}})
	text := output.String()
	if strings.Contains(text, "(1)") {
		t.Fatalf("wrong but not slow word has timing: %q", text)
	}
	if !strings.Contains(text, ansiUnderline+"m"+ansiUnderlineOff) || !strings.Contains(text, ansiUnderline+"h"+ansiUnderlineOff) {
		t.Fatalf("substitution letters are not underlined: %q", text)
	}
}

func TestMissedWordPracticeIsUntimedAndEndsOnReturn(t *testing.T) {
	attempts := []Attempt{{Target: "when"}, {Target: "from"}}
	var output bytes.Buffer
	reader := bufio.NewReader(strings.NewReader("when nope\r"))
	if err := runMissedWordPractice(&output, reader, 40, attempts); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "Practice: 2 words, 1 correct.\r\n"; !strings.Contains(got, want) {
		t.Fatalf("practice output = %q, want substring %q", got, want)
	}
}

func TestMissedWordPracticeCtrlCOnlyEndsPractice(t *testing.T) {
	var output bytes.Buffer
	reader := bufio.NewReader(strings.NewReader("\x03"))
	if err := runMissedWordPracticeWithOptions(&output, reader, 40, []Attempt{{Target: "when"}}, false, 0, rand.New(rand.NewSource(1))); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Practice: 0 words, 0 correct.") || strings.Contains(output.String(), "Interrupted test") {
		t.Fatalf("practice Ctrl-C output = %q, want practice completion only", output.String())
	}
}

func TestPracticeShowsCommittedSpace(t *testing.T) {
	var output bytes.Buffer
	renderer := practiceInputRenderer{width: 20, rows: 1}
	renderer.render(&output, []string{"one"}, nil)
	if got, want := output.String(), "\r\x1b[2K> one "; got != want {
		t.Fatalf("practice committed space = %q, want %q", got, want)
	}
}

func TestPracticeContinuesPastDisplayedWordCountUntilReturn(t *testing.T) {
	var output bytes.Buffer
	reader := bufio.NewReader(strings.NewReader("one one one one one \r"))
	if err := runMissedWordPracticeWithOptions(&output, reader, 40, []Attempt{{Target: "one"}}, false, 4, rand.New(rand.NewSource(1))); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if !strings.Contains(text, "Practice: 5 words, 5 correct.") {
		t.Fatalf("practice count = %q, want five words after explicit Return", text)
	}
}

func TestPracticeInputRedrawClearsWrappedRows(t *testing.T) {
	var output bytes.Buffer
	renderer := practiceInputRenderer{width: 10, rows: 1}
	renderer.render(&output, []string{"one", "two"}, []rune("three"))
	if got, want := output.String(), "\r\x1b[2K> one two\r\n  three"; got != want {
		t.Fatalf("first practice render = %q, want %q", got, want)
	}

	output.Reset()
	renderer.render(&output, []string{"one", "two"}, []rune("three!"))
	if got, want := output.String(), "\x1b[1A\r\x1b[2K\x1b[1B\r\x1b[2K\x1b[1A\r> one two\r\n  three!"; got != want {
		t.Fatalf("wrapped practice redraw = %q, want %q", got, want)
	}
}

func TestPrintSessionSummaryUsesCompactWrongMarkers(t *testing.T) {
	base := time.Unix(0, 0)
	config := DefaultTimingConfig()
	config.SlowPerRune = 10 * time.Second
	session := NewSession([]string{"one", "two"}, config)
	for _, word := range []string{"nrhe", "twheh"} {
		for _, r := range word {
			if err := session.Apply(RuneInput(r), base.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		if err := session.Apply(Input{Kind: InputSpace}, base.Add(2*time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	var output bytes.Buffer
	printSessionSummary(&output, session)
	if got, want := output.String(), "\r\nWrong / slow:\r\n\x1b[31m✗\x1b[0m \x1b[31mone\x1b[0m/\x1b[31mnrhe\x1b[0m   \x1b[31m✗\x1b[0m \x1b[31mtwo\x1b[0m/\x1b[31mtwheh\x1b[0m\r\n\r\n"; !strings.HasPrefix(got, want) {
		t.Fatalf("summary misses = %q, want prefix %q", got, want)
	}
}

func TestReviewLinesKeepMarkedWordsTogether(t *testing.T) {
	attempts := []Attempt{
		{Target: "man", Entered: "han"},
		{Target: "which", Entered: "who", Slow: true, ExtraSlow: true, Duration: 520 * time.Millisecond},
		{Target: "same", Correct: true, Slow: true, Duration: 260 * time.Millisecond},
	}
	lines := reviewLines(attempts, 25)
	if len(lines) != 3 {
		t.Fatalf("review lines = %d, want one line per marked word: %q", len(lines), lines)
	}
	for index, line := range lines {
		if strings.Count(line, "\r\n") != 0 {
			t.Fatalf("review line %d contains a line break: %q", index, line)
		}
	}
	if !strings.Contains(lines[0], "man") || strings.Contains(lines[0], "which") {
		t.Fatalf("first review line = %q, want only first word unit", lines[0])
	}
	if !strings.Contains(lines[1], "which") || strings.Contains(lines[1], "same") {
		t.Fatalf("second review line = %q, want only second word unit", lines[1])
	}
}

func TestPrintSessionSummaryShowsSlowWordsInMilliseconds(t *testing.T) {
	base := time.Unix(0, 0)
	config := DefaultTimingConfig()
	config.SlowPerRune = 50 * time.Millisecond
	session := NewSession([]string{"same", "which"}, config)
	for _, r := range "same" {
		if err := session.Apply(RuneInput(r), base.Add(100*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.Apply(Input{Kind: InputSpace}, base.Add(355*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	for _, r := range "who" {
		if err := session.Apply(RuneInput(r), base.Add(400*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	}
	if err := session.Apply(Input{Kind: InputSpace}, base.Add(920*time.Millisecond)); err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer
	printSessionSummary(&output, session)
	if got, want := output.String(), "Wrong / slow:\r\n\x1b[33m~\x1b[0m \x1b[33msame\x1b[0m(.26)   \x1b[31m✗\x1b[0m\x1b[38;5;208m~~\x1b[0m \x1b[31mwhich\x1b[0m/\x1b[31mwho\x1b[0m(.52)\r\n"; !strings.Contains(got, want) {
		t.Fatalf("summary slow words = %q, want substring %q", got, want)
	}
	if strings.Contains(output.String(), "Missed:") || strings.Contains(output.String(), "Slow:") {
		t.Fatalf("summary has obsolete sections = %q", output.String())
	}
	if strings.Contains(output.String(), "who(.22)\r\n\r\n\r\nTest") {
		t.Fatalf("summary has too many blank lines before test: %q", output.String())
	}
}

func TestPracticeWordsRespectOriginalSessionLimit(t *testing.T) {
	attempts := []Attempt{{Target: "one"}, {Target: "two"}, {Target: "three"}}
	words := practiceWords(attempts, true, 2, rand.New(rand.NewSource(1)))
	if len(words) != 2 {
		t.Fatalf("practice words = %v, want original-session limit of two", words)
	}
	if words[0] == words[1] {
		t.Fatalf("practice words = %v, want distinct review targets when the limit is tight", words)
	}
}

func TestAttemptColorsDistinguishSlowAndWrong(t *testing.T) {
	if got := attemptColor(Attempt{Correct: true, Slow: true}); got != ansiYellow {
		t.Fatalf("slow color = %q, want ANSI yellow/orange", got)
	}
	if got := attemptColor(Attempt{Correct: false}); got != ansiRed {
		t.Fatalf("wrong color = %q, want red", got)
	}
	if got := attemptColor(Attempt{Correct: false, Slow: true}); got != ansiRed {
		t.Fatalf("wrong and slow color = %q, want red", got)
	}
	if got := attemptColor(Attempt{Correct: true, Slow: true, ExtraSlow: true}); got != ansiOrange {
		t.Fatalf("extra slow color = %q, want orange", got)
	}
}

func TestSummaryMetricColorsUseConfiguredThresholds(t *testing.T) {
	if got, want := formatThresholdMetric(61.8, 60, "%.1f"), ansiGreen+"61.8"+ansiReset; got != want {
		t.Fatalf("passing WPM color = %q, want %q", got, want)
	}
	if got, want := formatThresholdMetric(88, 90, "%.0f%%"), ansiRed+"88%"+ansiReset; got != want {
		t.Fatalf("failing accuracy color = %q, want %q", got, want)
	}
	if got, want := formatThresholdMetric(61.8, 61.8, "%.1f"), ansiGreen+"61.8"+ansiReset; got != want {
		t.Fatalf("threshold equality color = %q, want %q", got, want)
	}
	if got, want := formatThresholdMetric(61.8, 0, "%.1f"), "61.8"; got != want {
		t.Fatalf("unconfigured threshold color = %q, want %q", got, want)
	}
}

func TestSessionSummaryColorsWPMAndAccuracyLines(t *testing.T) {
	base := time.Unix(0, 0)
	config := DefaultTimingConfig()
	config.SlowPerRune = 10 * time.Second
	session := NewSession([]string{"one", "two"}, config)
	for _, event := range []struct {
		word   string
		finish time.Duration
	}{
		{word: "one", finish: 2 * time.Second},
		{word: "twa", finish: 4 * time.Second},
	} {
		for _, r := range event.word {
			if err := session.Apply(RuneInput(r), base.Add(event.finish-time.Second)); err != nil {
				t.Fatal(err)
			}
		}
		if err := session.Apply(Input{Kind: InputSpace}, base.Add(event.finish)); err != nil {
			t.Fatal(err)
		}
	}

	var output bytes.Buffer
	printSessionSummaryWithThresholds(&output, session, 1, 75)
	text := output.String()
	if !strings.Contains(text, "WPM: "+ansiGreen) || !strings.Contains(text, ansiGreen+"21.0"+ansiReset) {
		t.Fatalf("summary WPM = %q, want green metric", text)
	}
	if !strings.Contains(text, "Acc: "+ansiRed+"50%"+ansiReset) {
		t.Fatalf("summary accuracy = %q, want red metric", text)
	}
	if !strings.Contains(text, "problem letters: "+ansiRed+"O"+ansiReset) {
		t.Fatalf("summary problem letters = %q, want red letter", text)
	}
}

func TestRoundStatusColorsOutcome(t *testing.T) {
	var output bytes.Buffer
	printRoundStatus(&output, true)
	printRoundStatus(&output, false)
	text := output.String()
	if !strings.Contains(text, "Status: "+ansiGreen+"CONGRATS"+ansiReset+", advancement recommended!") {
		t.Fatalf("passing status = %q, want green success status", text)
	}
	if !strings.Contains(text, "Status: "+ansiRed+"SORRY"+ansiReset+", repeat recommended.") {
		t.Fatalf("failing status = %q, want red failure status", text)
	}
}

func TestFormatSecondsUsesCompactDecimalSeconds(t *testing.T) {
	for duration, want := range map[time.Duration]string{
		1300 * time.Millisecond: "1.3",
		790 * time.Millisecond:  ".79",
		2 * time.Second:         "2",
	} {
		if got := formatSeconds(duration); got != want {
			t.Fatalf("formatSeconds(%s) = %q, want %q", duration, got, want)
		}
	}
}
