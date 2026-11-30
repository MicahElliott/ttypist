package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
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
	Activity    string
	Attempt     int
	Detail      string
	TargetWPM   float64
	MinAccuracy float64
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
	fmt.Fprint(out, "Press <ENTER> to begin test, Ctrl-C to exit.\r\n")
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
	parts := []barPart{
		{ansiCyan, " TTYPIST "},
		{ansiBlue, "· " + strings.ToUpper(meta.Activity) + " "},
		{ansiGreen, fmt.Sprintf("· TRY %d ", meta.Attempt)},
	}
	if meta.Detail != "" {
		parts = append(parts, barPart{ansiYellow, "· " + meta.Detail + " "})
	}
	parts = append(parts,
		barPart{ansiOrange, fmt.Sprintf("· WPM ≥%.0f ", meta.TargetWPM)},
		barPart{ansiPurple, fmt.Sprintf("· ACC ≥%.0f ", meta.MinAccuracy)},
		barPart{ansiCyan, fmt.Sprintf("· WORDS %d ", words)},
	)
	columns := terminalColumns(out)
	if columns < 1 {
		columns = 80
	}
	if visibleBarWidth(parts) > columns && meta.Detail != "" {
		parts[3].text = "· " + truncateBarText(meta.Detail, 12) + " "
	}
	if visibleBarWidth(parts) > columns && len(parts) > 3 {
		parts[3].text = " "
	}
	if visibleBarWidth(parts) > columns {
		parts = fitBarParts(parts, columns)
	}
	visible := visibleBarWidth(parts)
	var bar strings.Builder
	bar.WriteString(ansiBarBG)
	for _, part := range parts {
		bar.WriteString(coloredBarPart(part.color, part.text))
	}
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
	if config.OfferLetterPatterns && (err == nil || errors.Is(err, ErrThresholdNotMet)) {
		if patternErr := offerLetterPatternRound(in, out, result, config, meta); patternErr != nil {
			return result, patternErr
		}
	}
	return result, err
}

func waitForNextRound(in *os.File, out io.Writer, next string, passed bool) (bool, error) {
	if passed {
		fmt.Fprintf(out, "\r\n%sCONGRATS!%s\r\n", ansiGreen, ansiReset)
	} else {
		fmt.Fprintf(out, "\r\n%sSORRY.%s\r\n", ansiRed, ansiReset)
	}
	fmt.Fprintf(out, "Press <ENTER> to proceed to %s. Ctrl-C to finish training.\r\n", next)
	oldState, err := term.MakeRaw(int(in.Fd()))
	if err != nil {
		return false, fmt.Errorf("could not switch terminal to raw mode: %w", err)
	}
	defer term.Restore(int(in.Fd()), oldState)
	reader := bufio.NewReader(in)
	for {
		input, ok, err := readInput(reader)
		if err != nil {
			return false, err
		}
		if !ok {
			continue
		}
		switch input.Kind {
		case InputCtrlC:
			return false, nil
		case InputReturn:
			return true, nil
		}
	}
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
		fmt.Fprint(out, "\r\nPress <ENTER> to leave, S for stats, Ctrl-C to exit.\r\n")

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
			if input.Kind == InputRune && (input.Rune == 's' || input.Rune == 'S') {
				choice = input.Rune
				break
			}
		}
		term.Restore(int(in.Fd()), oldState)
		if choice == '\r' {
			return nil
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
	fmt.Fprint(out, "\r\nPress <ENTER> to return, Ctrl-C to exit.\r\n")
	return waitForEnter(in)
}
