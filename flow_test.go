package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRoundBarPrioritizesCenterProgressDetails(t *testing.T) {
	layout := chooseBarLayout(roundMetadata{
		Activity:    "workup",
		Attempt:     3,
		Detail:      "BAND 201-300",
		TargetWPM:   55,
		MinAccuracy: 92,
	}, 30, 30)
	center := barGroupText(layout.center)
	if !strings.Contains(center, "TRY 3") || !strings.Contains(center, "BAND 201-300") {
		t.Fatalf("center bar = %q, want complete dynamic details", center)
	}
	if layout.centerWidth > 30 {
		t.Fatalf("center width = %d, exceeds terminal width", layout.centerWidth)
	}
}

func TestRoundBarUsesWhiteSeparators(t *testing.T) {
	layout := chooseBarLayout(roundMetadata{
		Activity:    "workup",
		Attempt:     1,
		Detail:      "BAND 1-100",
		TargetWPM:   50,
		MinAccuracy: 92,
	}, 50, 80)
	for _, part := range append(append(layout.left, layout.center...), layout.right...) {
		if strings.Contains(part.text, "·") && part.color != ansiWhite {
			t.Fatalf("separator part = %+v, want white", part)
		}
	}
}

func TestRoundBarShowsDictionarySize(t *testing.T) {
	meta := roundMetadata{TargetWPM: 55, MinAccuracy: 92, DictionarySize: 5000}
	parts := rightBarParts(meta, 30, false)
	if got := barGroupText(parts); !strings.Contains(got, "DICT 5k") {
		t.Fatalf("right bar = %q, want dictionary size", got)
	}
	for _, part := range parts {
		if strings.Contains(part.text, "DICT") && part.color != ansiBlue {
			t.Fatalf("dictionary part = %+v, want blue", part)
		}
	}
}

func TestFormatDictionarySize(t *testing.T) {
	for size, want := range map[int]string{999: "999", 5000: "5k", 10000: "10k", 12500: "12.5k"} {
		if got := formatDictionarySize(size); got != want {
			t.Fatalf("formatDictionarySize(%d) = %q, want %q", size, got, want)
		}
	}
}

func TestRoundChoicePromptColorsLetterActions(t *testing.T) {
	var output bytes.Buffer
	writeRoundChoicePrompt(&output, "level", "level", false, true)

	text := output.String()
	for _, want := range []string{
		ansiPurple + "<P>" + ansiReset + "attern drill",
		ansiYellow + "<R>" + ansiReset + "epeat level",
		ansiGreen + "<N>" + ansiReset + "ext level anyway",
		ansiRed + "<Q>" + ansiReset + "uit",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("choice prompt = %q, want %q", text, want)
		}
	}
}

func barGroupText(parts []barPart) string {
	var text strings.Builder
	for _, part := range parts {
		text.WriteString(part.text)
	}
	return text.String()
}
