package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildStatsReportShowsRecentSessionsAndHardestWords(t *testing.T) {
	records := []SessionRecord{
		{
			StartedAt: "2026-10-01T10:00:00Z",
			Status:    "completed",
			Attempts: []Attempt{
				{Target: "zebra", Correct: false},
				{Target: "apple", Correct: false},
			},
		},
		{
			StartedAt: "2026-10-02T10:00:00Z",
			Status:    "completed",
			Attempts: []Attempt{
				{Target: "zebra", Correct: false},
				{Target: "apple", Correct: true},
			},
		},
		{
			StartedAt: "2026-10-03T10:00:00Z",
			Status:    "aborted",
			Attempts: []Attempt{
				{Target: "apple", Correct: false},
			},
		},
	}

	report := BuildStatsReport(records, 2, 2)
	if len(report.Sessions) != 2 || report.Sessions[0].StartedAt != records[2].StartedAt || report.Sessions[1].StartedAt != records[1].StartedAt {
		t.Fatalf("recent sessions = %+v, want newest two first", report.Sessions)
	}
	if len(report.Hardest) != 2 || report.Hardest[0] != (HardestWord{Target: "apple", Misses: 2}) || report.Hardest[1] != (HardestWord{Target: "zebra", Misses: 2}) {
		t.Fatalf("hardest words = %+v, want alphabetical tie order", report.Hardest)
	}
}

func TestBuildStatsReportIncludesSlowWordDelays(t *testing.T) {
	report := BuildStatsReport([]SessionRecord{{Attempts: []Attempt{
		{Target: "slow", Correct: true, Slow: true},
		{Target: "wrong", Correct: false, Slow: true, ExtraSlow: true},
	}}}, 10, 10)
	want := []HardestWord{
		{Target: "wrong", Misses: 1, Delays: 1, ExtraDelays: 1},
		{Target: "slow", Delays: 1},
	}
	if len(report.Hardest) != len(want) {
		t.Fatalf("hardest words = %+v, want %+v", report.Hardest, want)
	}
	for index := range want {
		if report.Hardest[index] != want[index] {
			t.Fatalf("hardest words = %+v, want %+v", report.Hardest, want)
		}
	}
}

func TestBuildStatsReportCanFilterByActivity(t *testing.T) {
	records := []SessionRecord{
		{Selection: SessionSelection{Activity: "type"}, Attempts: []Attempt{{Target: "type", Correct: false}}},
		{Selection: SessionSelection{Activity: "patterns"}, Attempts: []Attempt{{Target: "magic", Correct: false}}},
	}
	report := BuildStatsReportForActivity(records, 10, 10, "patterns")
	if len(report.Sessions) != 1 || report.Sessions[0].Selection.Activity != "patterns" {
		t.Fatalf("filtered sessions = %+v, want only patterns", report.Sessions)
	}
	if len(report.Hardest) != 1 || report.Hardest[0].Target != "magic" {
		t.Fatalf("filtered hardest words = %+v, want magic", report.Hardest)
	}
}

func TestStatsAccuracySeriesRunsOldestToNewest(t *testing.T) {
	series := statsAccuracySeries([]SessionRecord{
		{Metrics: Metrics{Accuracy: 75}},
		{Metrics: Metrics{Accuracy: 90}},
		{Metrics: Metrics{Accuracy: 50}},
	})
	want := []float64{50, 90, 75}
	if len(series) != len(want) {
		t.Fatalf("accuracy series = %v, want %v", series, want)
	}
	for index := range want {
		if series[index] != want[index] {
			t.Fatalf("accuracy series = %v, want %v", series, want)
		}
	}
}

func TestStatsWPMSeriesRunsOldestToNewest(t *testing.T) {
	series := statsWPMSeries([]SessionRecord{
		{Metrics: Metrics{PenalizedWPM: 72}},
		{Metrics: Metrics{PenalizedWPM: 48}},
		{Metrics: Metrics{PenalizedWPM: 61}},
	})
	want := []float64{61, 48, 72}
	if len(series) != len(want) {
		t.Fatalf("WPM series = %v, want %v", series, want)
	}
	for index := range want {
		if series[index] != want[index] {
			t.Fatalf("WPM series = %v, want %v", series, want)
		}
	}
}

func TestPrintStatsIncludesAccuracyGraphAndEmptyHardestSection(t *testing.T) {
	var output bytes.Buffer
	printStats(&output, StatsReport{
		Sessions: []SessionRecord{{
			StartedAt: "2026-10-03T10:00:00Z",
			Status:    "completed",
			Metrics:   Metrics{Attempted: 2, PenalizedWPM: 42.5, Accuracy: 50},
		}},
	})
	text := output.String()
	for _, want := range []string{"Recent sessions (1):", "completed", "Accuracy over recent sessions", "Penalized WPM over recent sessions", "100 ┤", "Hardest words: none"} {
		if !strings.Contains(text, want) {
			t.Fatalf("stats output = %q, want %q", text, want)
		}
	}
	if strings.Contains(strings.ReplaceAll(text, "\r\n", ""), "\n") {
		t.Fatalf("stats output = %q, want CRLF line endings", text)
	}
}

func TestPrintStatsLabelsSlowWordsAsDelays(t *testing.T) {
	var output bytes.Buffer
	printStats(&output, StatsReport{
		Sessions: []SessionRecord{{Metrics: Metrics{Attempted: 1}}},
		Hardest:  []HardestWord{{Target: "slow", Delays: 2}},
	})
	if got, want := output.String(), ansiYellow+"  slow                 2 delays"+ansiReset+"\r\n"; !strings.Contains(got, want) {
		t.Fatalf("stats output = %q, want %q", got, want)
	}
	if got := hardestWordColor(HardestWord{Misses: 1, Delays: 1}); got != ansiPurple {
		t.Fatalf("wrong and slow stats color = %q, want purple", got)
	}
	if got := hardestWordColor(HardestWord{Delays: 1, ExtraDelays: 1}); got != ansiOrange {
		t.Fatalf("extra slow stats color = %q, want orange", got)
	}
}

func TestStatsCommandReportsMissingStore(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	var output bytes.Buffer
	command := newCLI(nil, &output, &output)
	if err := command.Run(t.Context(), []string{"ttypist", "stats"}); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "No sessions recorded.\r\n" {
		t.Fatalf("stats output = %q, want empty-store message", got)
	}
}

func TestStatsCommandReadsStoreAndAppliesLimits(t *testing.T) {
	dataHome := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dataHome)
	path := filepath.Join(dataHome, "ttypist", "sessions.jsonl")
	store := FileSessionStore{Path: path}
	for _, record := range []SessionRecord{
		{
			StartedAt: "2026-10-01T10:00:00Z",
			Status:    "completed",
			Metrics:   Metrics{Attempted: 2, PenalizedWPM: 30, Accuracy: 50},
			Attempts: []Attempt{
				{Target: "old", Correct: false},
				{Target: "old", Correct: false},
			},
		},
		{
			StartedAt: "2026-10-03T10:00:00Z",
			Status:    "completed",
			Metrics:   Metrics{Attempted: 1, PenalizedWPM: 60, Accuracy: 100},
			Attempts:  []Attempt{{Target: "new", Correct: true}},
		},
	} {
		if err := store.Save(record); err != nil {
			t.Fatal(err)
		}
	}

	var output bytes.Buffer
	command := newCLI(nil, &output, &output)
	if err := command.Run(t.Context(), []string{"ttypist", "stats", "--limit", "1", "--hardest", "1"}); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"Recent sessions (1):", "2026-10-03", "old                  2 misses"} {
		if !strings.Contains(text, want) {
			t.Fatalf("stats output = %q, want %q", text, want)
		}
	}
	if strings.Contains(text, "2026-10-01") {
		t.Fatalf("stats output = %q, want session limit to hide old session", text)
	}
}
