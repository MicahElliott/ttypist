package main

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/guptarohit/asciigraph"
)

const (
	defaultStatsLimit   = 10
	defaultHardestLimit = 10
	statsGraphWidth     = 50
)

type HardestWord struct {
	Target      string
	Misses      int
	Delays      int
	ExtraDelays int
}

type StatsReport struct {
	Sessions []SessionRecord
	Hardest  []HardestWord
}

func BuildStatsReport(records []SessionRecord, sessionLimit, hardestLimit int) StatsReport {
	return BuildStatsReportForActivity(records, sessionLimit, hardestLimit, "")
}

func BuildStatsReportForActivity(records []SessionRecord, sessionLimit, hardestLimit int, activity string) StatsReport {
	if sessionLimit < 1 {
		sessionLimit = defaultStatsLimit
	}
	if hardestLimit < 1 {
		hardestLimit = defaultHardestLimit
	}

	filtered := make([]SessionRecord, 0, len(records))
	for _, record := range records {
		if activity == "" || record.Selection.Activity == activity || activity == "type" && record.Selection.Activity == "" {
			filtered = append(filtered, record)
		}
	}

	recent := make([]SessionRecord, 0, min(sessionLimit, len(filtered)))
	for index := len(filtered) - 1; index >= 0 && len(recent) < sessionLimit; index-- {
		recent = append(recent, filtered[index])
	}

	misses := make(map[string]int)
	delays := make(map[string]int)
	extraDelays := make(map[string]int)
	for _, record := range filtered {
		for _, attempt := range record.Attempts {
			if !attempt.Correct {
				misses[attempt.Target]++
			}
			if attempt.Slow {
				delays[attempt.Target]++
			}
			if attempt.ExtraSlow {
				extraDelays[attempt.Target]++
			}
		}
	}
	words := make(map[string]bool, len(misses)+len(delays))
	for target := range misses {
		words[target] = true
	}
	for target := range delays {
		words[target] = true
	}
	hardest := make([]HardestWord, 0, len(words))
	for target := range words {
		hardest = append(hardest, HardestWord{
			Target:      target,
			Misses:      misses[target],
			Delays:      delays[target],
			ExtraDelays: extraDelays[target],
		})
	}
	sort.Slice(hardest, func(i, j int) bool {
		iScore := hardest[i].Misses + hardest[i].Delays
		jScore := hardest[j].Misses + hardest[j].Delays
		if iScore != jScore {
			return iScore > jScore
		}
		if hardest[i].Misses != hardest[j].Misses {
			return hardest[i].Misses > hardest[j].Misses
		}
		if hardest[i].Delays != hardest[j].Delays {
			return hardest[i].Delays > hardest[j].Delays
		}
		return hardest[i].Target < hardest[j].Target
	})
	if len(hardest) > hardestLimit {
		hardest = hardest[:hardestLimit]
	}

	return StatsReport{Sessions: recent, Hardest: hardest}
}

func printStats(out io.Writer, report StatsReport) {
	if len(report.Sessions) == 0 {
		fmt.Fprint(out, "No sessions recorded.\r\n")
		return
	}

	fmt.Fprintf(out, "Recent sessions (%d):\r\n", len(report.Sessions))
	fmt.Fprint(out, "When                 Status      Words  WPM   Acc\r\n")
	for _, session := range report.Sessions {
		metrics := session.Metrics
		fmt.Fprintf(out, "%-20s %-11s %5d %5.1f %3.0f%%\r\n",
			statsWhen(session), statsStatus(session), metrics.Attempted,
			metrics.PenalizedWPM, metrics.Accuracy)
	}

	fmt.Fprint(out, "\r\nAccuracy over recent sessions (oldest to newest):\r\n")
	fmt.Fprint(out, statsAccuracyGraph(report.Sessions))
	fmt.Fprint(out, "\r\nPenalized WPM over recent sessions (oldest to newest):\r\n")
	fmt.Fprint(out, statsWPMGraph(report.Sessions))

	if len(report.Hardest) == 0 {
		fmt.Fprint(out, "\r\nHardest words: none\r\n")
		return
	}
	fmt.Fprint(out, "\r\nHardest words:\r\n")
	for _, word := range report.Hardest {
		details := make([]string, 0, 2)
		if word.Misses > 0 {
			details = append(details, fmt.Sprintf("%d misses", word.Misses))
		}
		if word.Delays > 0 {
			details = append(details, fmt.Sprintf("%d delays", word.Delays))
		}
		if word.ExtraDelays > 0 {
			details = append(details, fmt.Sprintf("%d extra slow", word.ExtraDelays))
		}
		fmt.Fprintf(out, "%s  %-20s %s%s\r\n", hardestWordColor(word), word.Target, strings.Join(details, ", "), ansiReset)
	}
}

func hardestWordColor(word HardestWord) string {
	if word.Misses > 0 && word.Delays > 0 {
		return ansiPurple
	}
	if word.Misses > 0 {
		return ansiRed
	}
	if word.ExtraDelays > 0 {
		return ansiOrange
	}
	return ansiYellow
}

func statsAccuracySeries(sessions []SessionRecord) []float64 {
	series := make([]float64, len(sessions))
	for index, session := range sessions {
		series[len(sessions)-index-1] = session.Metrics.Accuracy
	}
	return series
}

func statsAccuracyGraph(sessions []SessionRecord) string {
	graph := asciigraph.Plot(
		statsAccuracySeries(sessions),
		asciigraph.Height(6),
		asciigraph.Width(statsGraphWidth),
		asciigraph.LowerBound(0),
		asciigraph.UpperBound(100),
		asciigraph.Precision(0),
	)
	return strings.ReplaceAll(graph, "\n", "\r\n") + "\r\n"
}

func statsWPMSeries(sessions []SessionRecord) []float64 {
	series := make([]float64, len(sessions))
	for index, session := range sessions {
		series[len(sessions)-index-1] = session.Metrics.PenalizedWPM
	}
	return series
}

func statsWPMGraph(sessions []SessionRecord) string {
	graph := asciigraph.Plot(
		statsWPMSeries(sessions),
		asciigraph.Height(6),
		asciigraph.Width(statsGraphWidth),
		asciigraph.LowerBound(0),
		asciigraph.Precision(0),
	)
	return strings.ReplaceAll(graph, "\n", "\r\n") + "\r\n"
}

func statsWhen(record SessionRecord) string {
	if record.StartedAt == "" {
		return "-"
	}
	started, err := time.Parse(time.RFC3339Nano, record.StartedAt)
	if err != nil {
		return record.StartedAt
	}
	return started.Local().Format("2006-01-02 15:04")
}

func statsStatus(record SessionRecord) string {
	if record.Status == "" {
		return "unknown"
	}
	return record.Status
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
