package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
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

func TestResolveLongestTargetsExcludesWordsBeforeSelecting(t *testing.T) {
	path := t.TempDir() + "/words.txt"
	if err := os.WriteFile(path, []byte("1\t1\tlongest\n2\t1\tmedium\n3\t1\tshort\n"), 0600); err != nil {
		t.Fatal(err)
	}
	options := defaultCLIOptions()
	options.dictionaryPath = path
	options.pool = "1-3"
	options.nwords = 2
	options.pattern = regexp.MustCompile(".")
	options.excludedWords = []string{"longest"}

	targets, err := resolveLongestTargets(options, nil)
	if err != nil {
		t.Fatal(err)
	}
	if containsWord(targets, "longest") || len(targets) != 2 {
		t.Fatalf("targets = %v, want two targets without longest", targets)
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

func TestRetrySeedChangesRepeatably(t *testing.T) {
	first := retrySeed(1234, 0)
	second := retrySeed(1234, 1)
	third := retrySeed(1234, 2)
	if first == second || second == third {
		t.Fatalf("retry seeds = %d, %d, %d, want different seeds", first, second, third)
	}
	if second != retrySeed(1234, 1) || third != retrySeed(1234, 2) {
		t.Fatal("retry seeds are not repeatable")
	}
}

func TestWorkupRetrySeedsProduceDifferentTargetSets(t *testing.T) {
	path := t.TempDir() + "/words.txt"
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}
	if err := os.WriteFile(path, []byte(strings.Join(words, "\n")), 0600); err != nil {
		t.Fatal(err)
	}

	options := defaultCLIOptions()
	options.dictionaryPath = path
	options.pool = "1-8"
	options.nwords = 4
	options.seed = 1234
	options.pattern = regexp.MustCompile("^[a-z]+$")
	firstOptions := options
	firstOptions.seed = retrySeed(options.seed, 0)
	secondOptions := options
	secondOptions.seed = retrySeed(options.seed, 1)
	first, err := resolveTargets(firstOptions, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolveTargets(secondOptions, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(first, " ") == strings.Join(second, " ") {
		t.Fatalf("workup retry targets = %v and %v, want different target sets", first, second)
	}

	repeated, err := resolveTargets(secondOptions, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(second, " ") != strings.Join(repeated, " ") {
		t.Fatalf("retry target selection changed between runs: %v and %v", second, repeated)
	}
}

func TestActivityCommandsAreRegisteredWithAliases(t *testing.T) {
	var output bytes.Buffer
	command := newCLI(nil, &output, &output)
	if err := command.Run(t.Context(), []string{"ttypist", "--help"}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"type", "patterns", "magic", "longest", "workup", "keybr", "drill", "stats"} {
		if !strings.Contains(output.String(), name) {
			t.Fatalf("help output = %q, want command %q", output.String(), name)
		}
	}
}

func TestActivityBannersUseCRLFAndMatchEachActivity(t *testing.T) {
	for _, name := range []string{"type", "patterns", "longest", "workup", "keybr", "drill"} {
		t.Run(name, func(t *testing.T) {
			var output bytes.Buffer
			command := activityCommand(name, nil, "", defaultCLIOptions(), "", nil, func(context.Context, *cli.Command) error {
				return nil
			})
			command.Writer = &output
			if err := command.Action(t.Context(), command); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(strings.ReplaceAll(output.String(), "\r\n", ""), "\n") {
				t.Fatalf("banner contains a bare line feed: %q", output.String())
			}
			if !strings.Contains(output.String(), ansiItalic+activityBanners[name].description+ansiReset+"\r\n") {
				t.Fatalf("banner = %q, want description %q", output.String(), activityBanners[name].description)
			}
			for _, line := range strings.Split(strings.TrimSuffix(output.String(), "\r\n"), "\r\n")[:3] {
				if !strings.HasPrefix(line, "   ") {
					t.Fatalf("logo line = %q, want three-space prefix", line)
				}
			}
		})
	}
}

func TestFormatActivityLogoRemovesExistingCommonIndent(t *testing.T) {
	got := formatActivityLogo("   top\n   bottom")
	if want := "   top\r\n   bottom"; got != want {
		t.Fatalf("formatted logo = %q, want %q", got, want)
	}
}
