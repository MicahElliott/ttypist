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
