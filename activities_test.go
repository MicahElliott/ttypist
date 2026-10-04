package main

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestResolveLongestTargetsUsesLongestWordsDeterministically(t *testing.T) {
	words := make([]string, 0, 205)
	for index := 0; index < 200; index++ {
		words = append(words, fmt.Sprintf("longword%03d", index))
	}
	words = append(words, "a", "bb", "ccc", "dd", "eee")
	path := t.TempDir() + "/words.txt"
	if err := os.WriteFile(path, []byte(strings.Join(words, "\n")), 0600); err != nil {
		t.Fatal(err)
	}
	options := defaultCLIOptions()
	options.dictionaryPath = path
	options.pool = "1-205"
	options.nwords = 3
	options.pattern = regexp.MustCompile(".")
	first, err := resolveLongestTargets(options, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolveLongestTargets(options, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(first, " ") != strings.Join(second, " ") {
		t.Fatalf("same seed produced %v and %v", first, second)
	}
	for _, target := range first {
		if !strings.HasPrefix(target, "longword") {
			t.Fatalf("longest target = %q, want one of the 200 longest words", target)
		}
	}
}

func TestKeybrPatternUsesOnlyActiveLettersAndNewLetter(t *testing.T) {
	pattern := regexp.MustCompile(keybrPattern("eniarlt", 't'))
	for _, word := range []string{"tall", "retain", "t"} {
		if !pattern.MatchString(word) {
			t.Fatalf("keybr pattern %q rejected %q", pattern, word)
		}
	}
	for _, word := range []string{"line", "toast", "ttx"} {
		if pattern.MatchString(word) {
			t.Fatalf("keybr pattern %q accepted %q", pattern, word)
		}
	}
}

func TestActivityCommandsAreRegisteredWithAliases(t *testing.T) {
	var output bytes.Buffer
	command := newCLI(nil, &output, &output)
	if err := command.Run(t.Context(), []string{"ttypist", "--help"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"type", "patterns", "magic", "longest", "workup", "keybr", "stats"} {
		if !strings.Contains(output.String(), name) {
			t.Fatalf("help output = %q, want command %q", output.String(), name)
		}
	}
}
