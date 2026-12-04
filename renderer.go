package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

const (
	ansiRed          = "\x1b[31m"
	ansiGreen        = "\x1b[32m"
	ansiYellow       = "\x1b[33m"
	ansiOrange       = "\x1b[38;5;208m"
	ansiPurple       = "\x1b[35m"
	ansiWhite        = "\x1b[37m"
	ansiBold         = "\x1b[1m"
	ansiUnderline    = "\x1b[4m"
	ansiUnderlineOff = "\x1b[24m"
	ansiItalic       = "\x1b[3m"
	ansiReset        = "\x1b[0m"
	ansiClear        = "\x1b[2K"
	ansiBarBG        = "\x1b[48;5;236m"
	ansiCyan         = "\x1b[36m"
	ansiBlue         = "\x1b[34m"
)

var errInputClosed = errors.New("input closed")
var ErrThresholdNotMet = errors.New("completion threshold not met")
var ErrSessionInterrupted = errors.New("session interrupted")
var ErrRoundAborted = errors.New("round aborted")
var ErrReturnToTraining = errors.New("return to training")

const (
	practiceSlowWeight       = 1
	practiceExtraSlowWeight  = 2
	practiceMissedWeight     = 3
	practiceMissedSlowWeight = 4
)

type InteractiveConfig struct {
	Timing              TimingConfig
	MinWPM              float64
	MinAccuracy         float64
	PracticeChunks      bool
	OfferLetterPatterns bool
	Selection           SessionSelection
	Store               SessionStore
	RoundResult         *TrainingRoundResult
}

func DefaultInteractiveConfig() InteractiveConfig {
	return InteractiveConfig{Timing: DefaultTimingConfig(), OfferLetterPatterns: true}
}

func captureRoundResult(config InteractiveConfig, session *Session) {
	if config.RoundResult == nil {
		return
	}
	config.RoundResult.Targets = session.Targets()
	config.RoundResult.Attempts = session.Attempts()
	config.RoundResult.Metrics = session.Metrics(time.Now())
	config.RoundResult.Status = session.Status()
}

// runInteractive renders a static target paragraph followed by append-only
// input lines that use the same word breaks.
func runInteractive(targets []string, in *os.File, out io.Writer) error {
	return runInteractiveWithConfig(targets, DefaultInteractiveConfig(), in, out)
}

func runInteractiveWithConfig(targets []string, config InteractiveConfig, in *os.File, out io.Writer) error {
	if len(targets) == 0 {
		return errors.New("input must contain at least one word")
	}
	width := terminalPromptWidth(out)
	paragraph, err := BuildParagraph(targets, width)
	if err != nil {
		return err
	}
	store, err := sessionStore(config.Store)
	if err != nil {
		return err
	}

	session := NewSession(targets, config.Timing)
	oldState, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return fmt.Errorf("could not switch terminal to raw mode: %w", err)
	}
	defer term.Restore(int(in.Fd()), oldState)

	fmt.Fprint(out, "Start typing to begin timed speed/accuracy test; <ENTER> aborts this round.\r\n\r\n")
	printTargetParagraph(out, targets, paragraph)
	fmt.Fprint(out, "\r\n> ")
	lineIndex := 0

	reader := bufio.NewReader(in)
	for session.Status() == SessionActive {
		input, ok, err := readInput(reader)
		if err != nil {
			if errors.Is(err, errInputClosed) {
				session.abort(time.Now())
				captureRoundResult(config, session)
				if err := persistSession(store, session, config); err != nil {
					return err
				}
				return ErrSessionInterrupted
			}
			return err
		}
		if !ok {
			continue
		}

		if err := session.Apply(input, time.Now()); err != nil {
			return err
		}
		if input.Kind == InputCtrlC {
			fmt.Fprint(out, "\r\n")
			printSessionSummaryWithThresholds(out, session, config.MinWPM, config.MinAccuracy)
			captureRoundResult(config, session)
			if err := persistSession(store, session, config); err != nil {
				return err
			}
			return ErrSessionInterrupted
		}
		if input.Kind == InputReturn {
			session.abort(time.Now())
			return finishAbortedRound(out, reader, width, session, config, store)
		}

		line := paragraph.Lines[lineIndex]
		printInputLine(out, session, line)
		if session.Status() == SessionCompleted {
			fmt.Fprint(out, "\r\n")
			printSessionSummaryWithThresholds(out, session, config.MinWPM, config.MinAccuracy)
			thresholdErr := checkCompletionThresholds(session.Metrics(time.Now()), config)
			printRoundStatus(out, thresholdErr == nil)
			if err := persistSession(store, session, config); err != nil {
				return err
			}
			captureRoundResult(config, session)
			practice := practiceAttempts(session)
			if len(practice) > 0 {
				if err := runMissedWordPracticeWithOptions(out, reader, width, practice, config.PracticeChunks, len(session.Targets()), nil); err != nil {
					return err
				}
			}
			if thresholdErr != nil {
				return thresholdErr
			}
			return nil
		}

		if session.FocusIndex() >= line.End {
			fmt.Fprint(out, "\r\n")
			lineIndex++
			fmt.Fprint(out, "> ")
		}
	}
	return nil
}

func finishAbortedRound(out io.Writer, reader *bufio.Reader, width int, session *Session, config InteractiveConfig, store SessionStore) error {
	fmt.Fprint(out, "\r\n")
	printSessionSummaryWithThresholds(out, session, config.MinWPM, config.MinAccuracy)
	printRoundStatus(out, false)
	if err := persistSession(store, session, config); err != nil {
		return err
	}
	captureRoundResult(config, session)
	practice := practiceAttempts(session)
	if len(practice) > 0 {
		if err := runMissedWordPracticeWithOptions(out, reader, width, practice, config.PracticeChunks, len(session.Targets()), nil); err != nil {
			return err
		}
	}
	return ErrRoundAborted
}

func sessionStore(store SessionStore) (SessionStore, error) {
	if store != nil {
		return store, nil
	}
	path, err := DefaultSessionStorePath()
	if err != nil {
		return nil, err
	}
	return FileSessionStore{Path: path}, nil
}

func persistSession(store SessionStore, session *Session, config InteractiveConfig) error {
	if session.Status() != SessionCompleted && len(session.Attempts()) == 0 {
		return nil
	}
	return store.Save(session.Record(config, time.Now()))
}

func checkCompletionThresholds(metrics Metrics, config InteractiveConfig) error {
	failures := make([]string, 0, 2)
	if config.MinWPM > 0 && metrics.PenalizedWPM < config.MinWPM {
		failures = append(failures, fmt.Sprintf("WPM %.1f is below %.1f", metrics.PenalizedWPM, config.MinWPM))
	}
	if config.MinAccuracy > 0 && metrics.Accuracy < config.MinAccuracy {
		failures = append(failures, fmt.Sprintf("accuracy %.1f%% is below %.1f%%", metrics.Accuracy, config.MinAccuracy))
	}
	if len(failures) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrThresholdNotMet, strings.Join(failures, "; "))
}

func terminalPromptWidth(out io.Writer) int {
	return promptWidth(terminalColumns(out))
}

func terminalColumns(out io.Writer) int {
	if file, ok := out.(*os.File); ok {
		if columns, _, err := term.GetSize(int(file.Fd())); err == nil {
			return columns
		}
	}
	return 80
}

func promptWidth(columns int) int {
	if columns > 4 {
		return columns - 3 // reserve the two-character prompt prefix and wrap column
	}
	return 77
}

func printTargetParagraph(out io.Writer, targets []string, paragraph Paragraph) {
	for _, line := range paragraph.Lines {
		fmt.Fprintf(out, "  %s%s%s\r\n", ansiBold, strings.Join(targets[line.Start:line.End], " "), ansiReset)
	}
}

func printInputLine(out io.Writer, session *Session, line ParagraphLine) {
	fmt.Fprintf(out, "\r%s> ", ansiClear)
	for _, attempt := range session.Attempts() {
		if attempt.TargetIdx < line.Start || attempt.TargetIdx >= line.End {
			continue
		}
		color := attemptColor(attempt)
		fmt.Fprintf(out, "%s%s%s ", color, attempt.Target, ansiReset)
	}
	fmt.Fprint(out, session.CurrentText())
}

func readInput(reader *bufio.Reader) (Input, bool, error) {
	r, _, err := reader.ReadRune()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return Input{}, false, errInputClosed
		}
		return Input{}, false, err
	}

	switch r {
	case 3:
		return Input{Kind: InputCtrlC}, true, nil
	case 23:
		return Input{Kind: InputDeleteWord}, true, nil
	case '\b', 127:
		return Input{Kind: InputBackspace}, true, nil
	case ' ':
		return Input{Kind: InputSpace}, true, nil
	case '\t', '\r', '\n':
		return Input{Kind: InputReturn}, true, nil
	case 27:
		return Input{}, false, discardEscapeSequence(reader)
	default:
		return RuneInput(r), true, nil
	}
}

func practiceAttempts(session *Session) []Attempt {
	var practice []Attempt
	for _, attempt := range session.Attempts() {
		if !attempt.Correct || attempt.Slow {
			practice = append(practice, attempt)
		}
	}
	return practice
}

func practiceWeight(attempt Attempt) int {
	switch {
	case !attempt.Correct && attempt.Slow:
		return practiceMissedSlowWeight
	case !attempt.Correct:
		return practiceMissedWeight
	case attempt.ExtraSlow:
		return practiceExtraSlowWeight
	default:
		return practiceSlowWeight
	}
}

func practiceWords(attempts []Attempt, includeChunks bool, maxWords int, random *rand.Rand) []string {
	if random == nil {
		random = rand.New(rand.NewSource(time.Now().UnixNano()))
	}
	uniqueTargets := make([]string, 0, len(attempts))
	targetWeights := make(map[string]int, len(attempts))
	words := make([]string, 0, len(attempts)*12)
	for _, attempt := range attempts {
		weight := practiceWeight(attempt)
		if previous, ok := targetWeights[attempt.Target]; ok {
			if weight > previous {
				targetWeights[attempt.Target] = weight
			}
			continue
		}
		targetWeights[attempt.Target] = weight
		uniqueTargets = append(uniqueTargets, attempt.Target)
	}
	for _, target := range uniqueTargets {
		for repeat := 0; repeat < targetWeights[target]; repeat++ {
			words = append(words, target)
		}
		if includeChunks {
			runes := []rune(target)
			if len(runes) >= 4 {
				for repeat := 0; repeat < targetWeights[target]*2; repeat++ {
					start := random.Intn(len(runes) - 3)
					words = append(words, string(runes[start:start+4]))
				}
			}
		}
	}
	random.Shuffle(len(words), func(i, j int) { words[i], words[j] = words[j], words[i] })
	if maxWords <= 0 || len(words) <= maxWords {
		return words
	}
	targetSet := make(map[string]bool, len(uniqueTargets))
	for _, target := range uniqueTargets {
		targetSet[target] = true
	}
	if len(uniqueTargets) > maxWords {
		selected := make([]string, 0, maxWords)
		selectedSet := make(map[string]bool, maxWords)
		for _, word := range words {
			if !targetSet[word] || selectedSet[word] {
				continue
			}
			selected = append(selected, word)
			selectedSet[word] = true
			if len(selected) == maxWords {
				break
			}
		}
		random.Shuffle(len(selected), func(i, j int) { selected[i], selected[j] = selected[j], selected[i] })
		return selected
	}
	random.Shuffle(len(uniqueTargets), func(i, j int) { uniqueTargets[i], uniqueTargets[j] = uniqueTargets[j], uniqueTargets[i] })
	selected := append([]string(nil), uniqueTargets...)
	selectedCounts := make(map[string]int, len(selected))
	for _, target := range selected {
		selectedCounts[target]++
	}
	for _, word := range words {
		if len(selected) == maxWords {
			break
		}
		if selectedCounts[word] > 0 {
			selectedCounts[word]--
			if selectedCounts[word] == 0 {
				delete(selectedCounts, word)
			}
			continue
		}
		selected = append(selected, word)
	}
	random.Shuffle(len(selected), func(i, j int) { selected[i], selected[j] = selected[j], selected[i] })
	return selected
}

func runMissedWordPractice(out io.Writer, reader *bufio.Reader, width int, attempts []Attempt) error {
	return runMissedWordPracticeWithOptions(out, reader, width, attempts, false, 0, nil)
}

func runMissedWordPracticeWithOptions(out io.Writer, reader *bufio.Reader, width int, attempts []Attempt, includeChunks bool, maxWords int, random *rand.Rand) error {
	words := practiceWords(attempts, includeChunks, maxWords, random)
	paragraph, err := BuildParagraph(words, width)
	if err != nil {
		return err
	}
	valid := make(map[string]bool, len(words))
	for _, word := range words {
		valid[word] = true
	}

	fmt.Fprint(out, "\r\nType these review words (untimed freestyle; <ENTER> or <CTRL-C> to finish):\r\n\r\n")
	printTargetParagraph(out, words, paragraph)
	fmt.Fprint(out, "\r\n> ")

	var current []rune
	entered := make([]string, 0)
	inputRenderer := practiceInputRenderer{width: width, rows: 1}
	for {
		input, ok, err := readInput(reader)
		if err != nil {
			if errors.Is(err, errInputClosed) {
				return nil
			}
			return err
		}
		if !ok {
			continue
		}
		switch input.Kind {
		case InputCtrlC, InputReturn:
			// Practice is outside the timed Session; Ctrl-C only ends this round.
			if len(current) > 0 {
				entered = append(entered, string(current))
			}
			fmt.Fprintf(out, "\r\nPractice: %d words, %d correct.\r\n", len(entered), countPracticeCorrect(entered, valid))
			return waitForPracticeContinue(out, reader)
		case InputRune:
			current = append(current, input.Rune)
		case InputSpace:
			if len(current) > 0 {
				entered = append(entered, string(current))
				current = nil
			}
		case InputBackspace:
			if len(current) > 0 {
				current = current[:len(current)-1]
			}
		case InputDeleteWord:
			current = nil
		}
		inputRenderer.render(out, entered, current)
	}
}

func waitForPracticeContinue(out io.Writer, reader *bufio.Reader) error {
	fmt.Fprint(out, "Press <ENTER> to continue to the round summary.\r\n")
	for {
		input, ok, err := readInput(reader)
		if err != nil {
			if errors.Is(err, errInputClosed) {
				return nil
			}
			return err
		}
		if !ok {
			continue
		}
		if input.Kind == InputCtrlC || input.Kind == InputReturn {
			return nil
		}
	}
}

type practiceInputRenderer struct {
	width int
	rows  int
}

func (r *practiceInputRenderer) render(out io.Writer, entered []string, current []rune) {
	text := strings.Join(entered, " ")
	if len(current) > 0 {
		if text != "" {
			text += " "
		}
		text += string(current)
	} else if text != "" {
		text += " "
	}

	r.clear(out)
	lines := wrapPracticeInput(text, r.width)
	for index, line := range lines {
		if index == 0 {
			fmt.Fprintf(out, "> %s", line)
			continue
		}
		fmt.Fprintf(out, "\r\n  %s", line)
	}
	r.rows = len(lines)
}

func (r *practiceInputRenderer) clear(out io.Writer) {
	if r.rows < 1 {
		r.rows = 1
	}
	if r.rows > 1 {
		fmt.Fprintf(out, "\x1b[%dA\r", r.rows-1)
	} else {
		fmt.Fprint(out, "\r")
	}
	for row := 0; row < r.rows; row++ {
		fmt.Fprint(out, ansiClear)
		if row+1 < r.rows {
			fmt.Fprint(out, "\x1b[1B\r")
		}
	}
	if r.rows > 1 {
		fmt.Fprintf(out, "\x1b[%dA\r", r.rows-1)
	}
}

func wrapPracticeInput(text string, width int) []string {
	// Leave one terminal column unused so the cursor never enters the
	// terminal's automatic-wrap pending state between redraws.
	width--
	if width < 1 {
		width = 1
	}
	if text == "" {
		return []string{""}
	}

	runes := []rune(text)
	lines := make([]string, 0, (len(runes)/width)+1)
	for len(runes) > width {
		breakAt := width
		for index := width; index > 0; index-- {
			if runes[index] == ' ' {
				breakAt = index
				break
			}
		}
		lines = append(lines, string(runes[:breakAt]))
		runes = runes[breakAt:]
		for len(runes) > 0 && runes[0] == ' ' {
			runes = runes[1:]
		}
	}
	lines = append(lines, string(runes))
	return lines
}

func countPracticeCorrect(entered []string, valid map[string]bool) int {
	correct := 0
	for _, word := range entered {
		if valid[word] {
			correct++
		}
	}
	return correct
}

func discardEscapeSequence(reader *bufio.Reader) error {
	r, _, err := reader.ReadRune()
	if err != nil {
		return err
	}
	if r != '[' {
		return nil
	}
	for {
		r, _, err = reader.ReadRune()
		if err != nil {
			return err
		}
		if r >= '@' && r <= '~' {
			return nil
		}
	}
}

func printSessionSummary(out io.Writer, session *Session) {
	printSessionSummaryWithThresholds(out, session, 0, 0)
}

func printSessionSummaryWithThresholds(out io.Writer, session *Session, minWPM, minAccuracy float64) {
	fmt.Fprint(out, "\r\n")
	attempts := session.Attempts()
	wrongSlow := make([]Attempt, 0)
	for _, attempt := range attempts {
		if !attempt.Correct || attempt.Slow {
			wrongSlow = append(wrongSlow, attempt)
		}
	}
	if len(wrongSlow) > 0 {
		fmt.Fprint(out, "Wrong / slow:\r\n")
		for _, line := range reviewLines(wrongSlow, terminalColumns(out)) {
			fmt.Fprintf(out, "%s\r\n", line)
		}
	}
	fmt.Fprint(out, "\r\n")
	metrics := session.Metrics(time.Now())
	status := "Test"
	if session.Status() == SessionAborted {
		status = "Interrupted test"
	}
	fmt.Fprintf(out, "%s of %d words took %d seconds", status, metrics.Attempted, int(metrics.Elapsed.Round(time.Second).Seconds()))
	if letters := missedTargetLetters(attempts); len(letters) > 0 {
		fmt.Fprintf(out, "; problem letters: %s%s%s", ansiRed, strings.ToUpper(string(letters)), ansiReset)
		fmt.Fprint(out, "\r\n")
	} else {
		fmt.Fprint(out, ".\r\n")
	}
	wpm := formatThresholdMetric(metrics.PenalizedWPM, minWPM, "%.1f")
	accuracy := formatThresholdMetric(metrics.Accuracy, minAccuracy, "%.0f%%")
	fmt.Fprintf(out, "WPM: %s (raw: %.1f)\r\n", wpm, metrics.RawWPM)
	fmt.Fprintf(out, "Acc: %s (%d/%d)\r\n", accuracy, metrics.Correct, metrics.Attempted)
}

func printRoundStatus(out io.Writer, passed bool) {
	if passed {
		fmt.Fprintf(out, "Status: %sCONGRATS%s, advancement recommended!\r\n", ansiGreen, ansiReset)
		return
	}
	fmt.Fprintf(out, "Status: %sSORRY%s, repeat recommended.\r\n", ansiRed, ansiReset)
}

func reviewLines(attempts []Attempt, columns int) []string {
	if columns < 1 {
		columns = 80
	}
	lines := make([]string, 0, len(attempts))
	current := ""
	currentWidth := 0
	for _, attempt := range attempts {
		entry := formatReviewAttempt(attempt)
		entryWidth := reviewAttemptWidth(attempt)
		if current != "" && currentWidth+3+entryWidth > columns {
			lines = append(lines, current)
			current = ""
			currentWidth = 0
		}
		if current == "" {
			current = entry
			currentWidth = entryWidth
			continue
		}
		current += "   " + entry
		currentWidth += 3 + entryWidth
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

func reviewAttemptWidth(attempt Attempt) int {
	width := 1 // separator between the marker and the word
	if !attempt.Correct {
		width++ // ✗
	}
	if attempt.Slow {
		if attempt.ExtraSlow {
			width += 2 // ~~
		} else {
			width++ // ~
		}
	}
	width += utf8.RuneCountInString(attempt.Target)
	if !attempt.Correct {
		width++ // /
		width += utf8.RuneCountInString(attempt.Entered)
	}
	if attempt.Slow {
		width += utf8.RuneCountInString("(" + formatSeconds(attempt.Duration) + ")")
	}
	return width
}

func attemptColor(attempt Attempt) string {
	if !attempt.Correct {
		return ansiRed
	}
	if attempt.Slow {
		if attempt.ExtraSlow {
			return ansiOrange
		}
		return ansiYellow
	}
	return ansiGreen
}

func formatReviewAttempt(attempt Attempt) string {
	marker := reviewMarker(attempt)
	word := formatReviewWord(attempt)
	if !attempt.Slow {
		return marker + " " + word
	}
	return marker + " " + word + "(" + formatSeconds(attempt.Duration) + ")"
}

func reviewMarker(attempt Attempt) string {
	marker := ""
	if !attempt.Correct {
		marker += ansiRed + "✗" + ansiReset
	}
	if attempt.Slow {
		slowColor := ansiYellow
		slowMarker := "~"
		if attempt.ExtraSlow {
			slowColor = ansiOrange
			slowMarker = "~~"
		}
		marker += slowColor + slowMarker + ansiReset
	}
	return marker
}

func formatReviewWord(attempt Attempt) string {
	color := attemptColor(attempt)
	mismatches := singleLetterMismatches(attempt)
	targetPositions := make(map[int]bool, len(mismatches))
	enteredPositions := make(map[int]bool, len(mismatches))
	for _, mismatch := range mismatches {
		targetPositions[mismatch.Position] = true
		enteredPositions[mismatch.Position] = true
	}
	target := underlinePositions(attempt.Target, targetPositions, color)
	if attempt.Correct {
		return target
	}
	entered := underlinePositions(attempt.Entered, enteredPositions, color)
	return target + "/" + entered
}

func underlinePositions(word string, positions map[int]bool, color string) string {
	var output strings.Builder
	output.WriteString(color)
	for position, runeValue := range []rune(word) {
		if positions[position] {
			output.WriteString(ansiUnderline)
		}
		output.WriteRune(runeValue)
		if positions[position] {
			output.WriteString(ansiUnderlineOff)
			output.WriteString(color)
		}
	}
	output.WriteString(ansiReset)
	return output.String()
}

func formatThresholdMetric(value, threshold float64, format string) string {
	text := fmt.Sprintf(format, value)
	if threshold <= 0 {
		return text
	}
	color := ansiGreen
	if value < threshold {
		color = ansiRed
	}
	return color + text + ansiReset
}

func formatSeconds(duration time.Duration) string {
	value := strconv.FormatFloat(duration.Seconds(), 'f', 2, 64)
	value = strings.TrimRight(strings.TrimRight(value, "0"), ".")
	if strings.HasPrefix(value, "0.") {
		value = value[1:]
	}
	if value == "-0" || value == "" {
		return "0"
	}
	return value
}

func padRight(value string, width int) string {
	padding := width - utf8.RuneCountInString(value)
	if padding <= 0 {
		return value
	}
	return value + strings.Repeat(" ", padding)
}
