package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// TrainingRoundResult is the small amount of completed-round data needed by
// the flow screens. The full record still goes through the session store.
type TrainingRoundResult struct {
	Targets  []string
	Attempts []Attempt
	Metrics  Metrics
	Status   SessionStatus
}

type roundMetadata struct {
	Activity       string
	Attempt        int
	Detail         string
	TargetWPM      float64
	MinAccuracy    float64
	DictionarySize int
}

type trainingSummary struct {
	Activity  string
	Rounds    int
	Words     int
	Correct   int
	Attempted int
	Elapsed   time.Duration
	BestWPM   float64
	Completed bool
}

func (summary *trainingSummary) add(result TrainingRoundResult) {
	summary.Rounds++
	summary.Words += len(result.Targets)
	summary.Correct += result.Metrics.Correct
	summary.Attempted += result.Metrics.Attempted
	summary.Elapsed += result.Metrics.Elapsed
	if result.Metrics.PenalizedWPM > summary.BestWPM {
		summary.BestWPM = result.Metrics.PenalizedWPM
	}
}

func clearScreen(out io.Writer) {
	fmt.Fprint(out, "\x1b[2J\x1b[H")
}

func showActivityStartup(in *os.File, out io.Writer, name string) error {
	if in == nil {
		return nil
	}
	clearScreen(out)
	banner := activityBanners[name]
	fmt.Fprint(out, "\r\n\r\n")
	fmt.Fprintf(out, "%s\r\n", formatActivityLogo(banner.logo))
	fmt.Fprint(out, "\r\n")
	fmt.Fprintf(out, "%s%s%s\r\n", ansiItalic, banner.description, ansiReset)
	fmt.Fprint(out, "Press <ENTER> to begin test, <CTRL-C> to exit.\r\n")
	return waitForEnter(in)
}

func waitForEnter(in *os.File) error {
	oldState, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return fmt.Errorf("could not switch terminal to raw mode: %w", err)
	}
	defer term.Restore(int(in.Fd()), oldState)

	reader := bufio.NewReader(in)
	for {
		input, ok, err := readInput(reader)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		switch input.Kind {
		case InputCtrlC:
			return ErrSessionInterrupted
		case InputReturn:
			return nil
		}
	}
}

func writeRoundBar(out io.Writer, meta roundMetadata, words int) {
	columns := terminalColumns(out)
	if columns < 1 {
		columns = 80
	}
	layout := chooseBarLayout(meta, words, columns)
	var bar strings.Builder
	bar.WriteString(ansiBarBG)
	writeBarGroup(&bar, layout.left)
	bar.WriteString(strings.Repeat(" ", layout.centerStart-layout.leftWidth))
	writeBarGroup(&bar, layout.center)
	bar.WriteString(strings.Repeat(" ", layout.rightStart-layout.centerStart-layout.centerWidth))
	writeBarGroup(&bar, layout.right)
	visible := layout.rightStart + layout.rightWidth
	if visible < columns {
		bar.WriteString(strings.Repeat(" ", columns-visible))
	}
	bar.WriteString(ansiReset)
	bar.WriteString("\r\n")
	fmt.Fprint(out, bar.String())
}

type barPart struct {
	color string
	text  string
}

type barLayout struct {
	left, center, right     []barPart
	leftWidth, centerWidth  int
	centerStart, rightStart int
	rightWidth              int
}

func chooseBarLayout(meta roundMetadata, words, columns int) barLayout {
	leftVariants := [][]barPart{
		identityBarParts(strings.ToUpper(meta.Activity)),
		barParts(ansiBlue, strings.ToUpper(meta.Activity)),
		barParts(ansiCyan, "TTYPIST"),
		nil,
	}
	centerVariants := [][]barPart{
		centerBarParts(meta, false),
		centerBarParts(meta, true),
	}
	rightVariants := [][]barPart{
		rightBarParts(meta, words, false),
		rightBarParts(meta, words, true),
		barParts(ansiOrange, fmt.Sprintf("W≥%.0f", meta.TargetWPM), ansiPurple, fmt.Sprintf("A≥%.0f", meta.MinAccuracy)),
		nil,
	}

	for _, center := range centerVariants {
		for _, left := range leftVariants {
			for _, right := range rightVariants {
				layout := makeBarLayout(left, center, right, columns)
				if layoutFits(layout, columns) {
					return layout
				}
			}
		}
	}

	center := fitBarParts(centerVariants[len(centerVariants)-1], columns)
	return makeBarLayout(nil, center, nil, columns)
}

func centerBarParts(meta roundMetadata, compact bool) []barPart {
	try := fmt.Sprintf("TRY %d", meta.Attempt)
	separator := " · "
	if compact {
		try = fmt.Sprintf("TRY%d", meta.Attempt)
		separator = "·"
	}
	parts := barParts(ansiGreen, try)
	if meta.Detail == "" {
		return parts
	}
	parts = append(parts, barPart{ansiWhite, separator})
	detailParts := strings.Split(meta.Detail, " · ")
	for index, detail := range detailParts {
		if index > 0 {
			parts = append(parts, barPart{ansiWhite, separator})
		}
		if compact {
			detail = strings.ReplaceAll(detail, " ", "")
		}
		parts = append(parts, barPart{ansiYellow, detail})
	}
	return parts
}

func rightBarParts(meta roundMetadata, words int, compact bool) []barPart {
	if compact {
		parts := barParts(
			ansiOrange, fmt.Sprintf("W≥%.0f", meta.TargetWPM),
			ansiPurple, fmt.Sprintf("A≥%.0f", meta.MinAccuracy),
			ansiCyan, fmt.Sprintf("N%d", words),
		)
		if meta.DictionarySize > 0 {
			parts = append(parts, barPart{ansiWhite, " · "}, barPart{ansiBlue, "D" + formatDictionarySize(meta.DictionarySize)})
		}
		return parts
	}
	parts := barParts(
		ansiOrange, fmt.Sprintf("WPM ≥%.0f", meta.TargetWPM),
		ansiPurple, fmt.Sprintf("ACC ≥%.0f", meta.MinAccuracy),
		ansiCyan, fmt.Sprintf("WORDS %d", words),
	)
	if meta.DictionarySize > 0 {
		parts = append(parts, barPart{ansiWhite, " · "}, barPart{ansiBlue, "DICT " + formatDictionarySize(meta.DictionarySize)})
	}
	return parts
}

func formatDictionarySize(size int) string {
	if size < 1000 {
		return strconv.Itoa(size)
	}
	if size%1000 == 0 {
		return fmt.Sprintf("%dk", size/1000)
	}
	return fmt.Sprintf("%.1fk", float64(size)/1000)
}

func barParts(colorsAndText ...string) []barPart {
	parts := make([]barPart, 0, len(colorsAndText)/2)
	for index := 0; index+1 < len(colorsAndText); index += 2 {
		if index > 0 {
			parts = append(parts, barPart{ansiWhite, " · "})
		}
		parts = append(parts, barPart{colorsAndText[index], colorsAndText[index+1]})
	}
	return parts
}

func identityBarParts(activity string) []barPart {
	parts := []barPart{{ansiCyan, "TTYPIST"}}
	if activity != "" {
		parts = append(parts, barPart{ansiWhite, " "}, barPart{ansiBlue, activity})
	}
	return parts
}

func makeBarLayout(left, center, right []barPart, columns int) barLayout {
	layout := barLayout{
		left:        left,
		center:      center,
		right:       right,
		leftWidth:   visibleBarWidth(left),
		centerWidth: visibleBarWidth(center),
		rightWidth:  visibleBarWidth(right),
	}
	layout.centerStart = layout.leftWidth
	if layout.leftWidth > 0 {
		layout.centerStart += 2
	}
	layout.rightStart = columns - layout.rightWidth
	if layout.rightWidth > 0 {
		layout.rightStart -= 2
	}
	available := layout.rightStart - layout.centerStart
	if available > layout.centerWidth {
		layout.centerStart += (available - layout.centerWidth) / 2
	}
	return layout
}

func layoutFits(layout barLayout, columns int) bool {
	return layout.centerStart >= layout.leftWidth &&
		layout.rightStart >= layout.centerStart+layout.centerWidth &&
		layout.rightStart+layout.rightWidth <= columns
}

func writeBarGroup(output *strings.Builder, parts []barPart) {
	for _, part := range parts {
		output.WriteString(coloredBarPart(part.color, part.text))
	}
}

func visibleBarWidth(parts []barPart) int {
	width := 0
	for _, part := range parts {
		width += utf8.RuneCountInString(part.text)
	}
	return width
}

func truncateBarText(text string, width int) string {
	runes := []rune(text)
	if len(runes) <= width {
		return text
	}
	return string(runes[:width])
}

func fitBarParts(parts []barPart, columns int) []barPart {
	fit := make([]barPart, 0, len(parts))
	remaining := columns
	for _, part := range parts {
		if remaining <= 0 {
			break
		}
		text := truncateBarText(part.text, remaining)
		fit = append(fit, barPart{color: part.color, text: text})
		remaining -= utf8.RuneCountInString(text)
	}
	return fit
}

func coloredBarPart(color, text string) string {
	return color + text + "\x1b[39m" + ansiBarBG
}

func runTrainingRound(targets []string, config InteractiveConfig, meta roundMetadata, in *os.File, out io.Writer) (TrainingRoundResult, error) {
	clearScreen(out)
	writeRoundBar(out, meta, len(targets))
	fmt.Fprint(out, "\r\n")
	result := TrainingRoundResult{}
	config.RoundResult = &result
	err := runInteractiveWithConfig(targets, config, in, out)
	return result, err
}

type roundChoice uint8

const (
	stopTraining roundChoice = iota
	repeatRound
	advanceRound
)

func waitForNextRound(in *os.File, out io.Writer, repeatNext, advanceNext string, passed bool, result TrainingRoundResult, pattern func() error) (roundChoice, error) {
	patternAvailable := len(missedTargetLetters(result.Attempts)) > 0
	oldState, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return stopTraining, fmt.Errorf("could not switch terminal to raw mode: %w", err)
	}
	defer term.Restore(int(in.Fd()), oldState)
	reader := bufio.NewReader(in)
	for {
		fmt.Fprint(out, "\r\n")
		writeRoundChoicePrompt(out, repeatNext, advanceNext, passed, patternAvailable)
		input, ok, err := readInput(reader)
		if err != nil {
			return stopTraining, err
		}
		if !ok {
			continue
		}
		switch input.Kind {
		case InputCtrlC:
			return stopTraining, nil
		case InputRune:
			switch input.Rune {
			case 'p', 'P':
				if patternAvailable && pattern != nil {
					if patternErr := pattern(); patternErr != nil {
						if errors.Is(patternErr, ErrSessionInterrupted) {
							return stopTraining, nil
						}
						return stopTraining, patternErr
					}
					patternAvailable = false
				}
			case 'n', 'N':
				return advanceRound, nil
			case 'r', 'R':
				return repeatRound, nil
			case 'q', 'Q':
				return stopTraining, nil
			}
		}
	}
}

func writeRoundChoicePrompt(out io.Writer, repeatNext, advanceNext string, passed, patternAvailable bool) {
	fmt.Fprint(out, "Press a letter for ")
	if patternAvailable {
		fmt.Fprintf(out, "%s<P>%sattern drill, ", ansiPurple, ansiReset)
	}
	fmt.Fprintf(out, "%s<R>%sepeat %s, ", ansiYellow, ansiReset, repeatNext)
	fmt.Fprintf(out, "%s<N>%sext %s", ansiGreen, ansiReset, advanceNext)
	if !passed {
		fmt.Fprint(out, " anyway")
	}
	fmt.Fprintf(out, ", or %s<Q>%suit.\r\n", ansiRed, ansiReset)
}

func renderTrainingSummary(out io.Writer, summary trainingSummary) {
	status := "COMPLETE"
	if !summary.Completed {
		status = "STOPPED"
	}
	fmt.Fprintf(out, "%s%s%s · %s%s%s\r\n\r\n", ansiBold, ansiCyan, strings.ToUpper(summary.Activity), ansiYellow, status, ansiReset)
	fmt.Fprintf(out, "Rounds: %d\r\n", summary.Rounds)
	fmt.Fprintf(out, "Words: %d (%d/%d correct)\r\n", summary.Words, summary.Correct, summary.Attempted)
	if summary.Elapsed > 0 {
		fmt.Fprintf(out, "Time: %d seconds\r\n", int(summary.Elapsed.Round(time.Second).Seconds()))
	}
	if summary.BestWPM > 0 {
		fmt.Fprintf(out, "Best penalized WPM: %.1f\r\n", summary.BestWPM)
	}
}

func showTrainingEnd(in *os.File, out io.Writer, summary trainingSummary) error {
	for {
		clearScreen(out)
		fmt.Fprintf(out, "%s%s%s\r\n\r\n", ansiBold, ansiCyan, "TRAINING SUMMARY"+ansiReset)
		renderTrainingSummary(out, summary)
		fmt.Fprint(out, "\r\nPress <T> to return to training, <S> for stats, <ENTER> to leave.\r\n")

		oldState, err := term.MakeRaw(int(in.Fd()))
		if err != nil {
			return fmt.Errorf("could not switch terminal to raw mode: %w", err)
		}
		reader := bufio.NewReader(in)
		var choice rune
		for {
			input, ok, err := readInput(reader)
			if err != nil {
				term.Restore(int(in.Fd()), oldState)
				return err
			}
			if !ok {
				continue
			}
			if input.Kind == InputCtrlC {
				term.Restore(int(in.Fd()), oldState)
				return nil
			}
			if input.Kind == InputReturn {
				choice = '\r'
				break
			}
			if input.Kind == InputRune {
				switch input.Rune {
				case 't', 'T', 's', 'S':
					choice = input.Rune
				}
				if choice != 0 {
					break
				}
			}
		}
		term.Restore(int(in.Fd()), oldState)
		if choice == '\r' {
			return nil
		}
		if choice == 't' || choice == 'T' {
			return ErrReturnToTraining
		}
		if err := showStatsScreen(in, out); err != nil {
			if errors.Is(err, ErrSessionInterrupted) {
				return nil
			}
			return err
		}
	}
}

func showStatsScreen(in *os.File, out io.Writer) error {
	clearScreen(out)
	fmt.Fprintf(out, "%s%sSTATS%s\r\n\r\n", ansiBold, ansiCyan, ansiReset)
	path, err := DefaultSessionStorePath()
	if err != nil {
		return err
	}
	records, err := ReadSessionRecords(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read session store: %w", err)
	}
	if errors.Is(err, os.ErrNotExist) {
		printStats(out, StatsReport{})
	} else {
		printStats(out, BuildStatsReport(records, defaultStatsLimit, defaultHardestLimit))
	}
	fmt.Fprint(out, "\r\nPress <ENTER> to return, <CTRL-C> to exit.\r\n")
	return waitForEnter(in)
}
