package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"os"
	"regexp"
	"sort"
	"time"
	"unicode/utf8"

	"github.com/urfave/cli/v3"
)

const (
	magicPattern        = `(print|word|tt|cc|con|tion|ment|able|ject|ould|ight|between|back|give|home|however|record|have)`
	patternsDefaultPool = "1-1000"
	longestPool         = "1-1000"
	workupDefaultEnd    = 1000
	workupDefaultBand   = 100
	keybrBaseLetters    = "eniarl"
	keybrProgression    = "tosudycghpmkbwfzvxqj"
	drillDefaultLetters = "et"
	drillDefaultStage   = 1
)

type targetResolver func(cliOptions, []string) ([]string, error)

type activityRunContextKey struct{}

func activityRunNumber(ctx context.Context) int {
	if run, ok := ctx.Value(activityRunContextKey{}).(int); ok {
		return run
	}
	return 0
}

func interactiveConfig(options cliOptions, activity string) InteractiveConfig {
	return InteractiveConfig{
		Selection: SessionSelection{
			Activity:   activity,
			Count:      options.nwords,
			Pool:       options.pool,
			Pattern:    options.patternText,
			Dictionary: options.dictionaryPath,
			Excluded:   append([]string(nil), options.excludedWords...),
			Input:      options.inputPath,
			Seed:       options.seed,
			Gibberish:  options.gibberish,
			Letters:    options.drillLetters,
			Stage:      options.drillStage,
		},
		Timing: TimingConfig{
			SlowPerRune: time.Duration(options.slowPerRuneMS) * time.Millisecond,
			TargetWPM:   options.targetWPM,
			Penalty:     time.Duration(options.penaltySeconds * float64(time.Second)),
		},
		MinWPM:              options.minWPM,
		MinAccuracy:         options.minAccuracy,
		PracticeChunks:      options.practiceChunks,
		OfferLetterPatterns: true,
	}
}

func patternsCommand(in *os.File, out io.Writer) *cli.Command {
	defaults := defaultCLIOptions()
	defaults.pool = patternsDefaultPool
	defaults.patternText = magicPattern
	return activityCommand(
		in, "patterns", []string{"magic"}, "practice keyboard patterns", defaults, "[words...]", nil,
		runCommandAction(in, out, "patterns", resolveTargets),
	)
}

func longestCommand(in *os.File, out io.Writer) *cli.Command {
	defaults := defaultCLIOptions()
	defaults.pool = longestPool
	return activityCommand(
		in, "longest", nil, "practice the longest frequent words", defaults, "", nil,
		runCommandAction(in, out, "longest", resolveLongestTargets),
	)
}

func workupCommand(in *os.File, out io.Writer) *cli.Command {
	defaults := defaultCLIOptions()
	extraFlags := []cli.Flag{
		&cli.IntFlag{Name: "start-level", Value: 1, Usage: "first dictionary rank band", Sources: cli.EnvVars("TTYP_START_LEVEL")},
		&cli.IntFlag{Name: "end-level", Value: workupDefaultEnd, Usage: "last dictionary rank band", Sources: cli.EnvVars("TTYP_END_LEVEL")},
		&cli.IntFlag{Name: "band-size", Value: workupDefaultBand, Usage: "number of dictionary ranks per band", Sources: cli.EnvVars("TTYP_BAND_SIZE")},
	}
	action := func(_ context.Context, command *cli.Command) error {
		options, err := cliOptionsFromCommand(command)
		if err != nil {
			return cli.Exit(err, 2)
		}
		start, end, size := command.Int("start-level"), command.Int("end-level"), command.Int("band-size")
		if start < 1 || end < start || size < 1 {
			return cli.Exit(errors.New("--start-level, --end-level, and --band-size must define positive ascending bands"), 2)
		}
		if options.inputPath != "" || len(command.Args().Slice()) > 0 {
			return cli.Exit(errors.New("workup accepts dictionary options but no --input or positional words"), 1)
		}

		summary := trainingSummary{Activity: "workup"}
		dictionarySize, err := dictionaryEntryCount(options)
		if err != nil {
			return cli.Exit(err, 1)
		}
		for bandStart := start; ; bandStart += size {
			bandEnd := bandStart + size - 1
			if bandEnd > end {
				bandEnd = end
			}
			bandOptions := options
			bandOptions.pool = fmt.Sprintf("%d-%d", bandStart, bandEnd)
			advanceAnyway := false
			var result TrainingRoundResult
			var meta roundMetadata
			var config InteractiveConfig
			for retry := 0; ; retry++ {
				bandOptions.seed = retrySeed(options.seed, retry)
				targets, err := resolveTargets(bandOptions, nil)
				if err != nil {
					return cli.Exit(err, 1)
				}
				config = interactiveConfig(bandOptions, "workup")
				config.OfferLetterPatterns = false
				meta = roundMetadata{
					Activity:       "workup",
					Attempt:        retry + 1,
					Detail:         "BAND " + bandOptions.pool,
					TargetWPM:      options.minWPM,
					MinAccuracy:    options.minAccuracy,
					DictionarySize: dictionarySize,
				}
				result, err = runTrainingRound(targets, config, meta, in, out)
				summary.add(result)
				if errors.Is(err, ErrSessionInterrupted) {
					return showTrainingEnd(in, out, summary)
				}
				if errors.Is(err, ErrThresholdNotMet) || errors.Is(err, ErrRoundAborted) {
					choice, promptErr := waitForNextRound(in, out, "band", "band", false, result, func() error {
						return runLetterPatternRound(in, out, result, config, meta)
					})
					if promptErr != nil {
						return promptErr
					}
					switch choice {
					case stopTraining:
						return showTrainingEnd(in, out, summary)
					case advanceRound:
						advanceAnyway = true
						break
					}
					if advanceAnyway {
						break
					}
					continue
				}
				if err != nil {
					return cli.Exit(err, 1)
				}
				break
			}
			if bandEnd == end {
				if patternErr := offerLetterPatternRound(in, out, result, config, meta); patternErr != nil {
					if errors.Is(patternErr, ErrSessionInterrupted) {
						return showTrainingEnd(in, out, summary)
					}
					return patternErr
				}
				summary.Completed = true
				return showTrainingEnd(in, out, summary)
			}
			if advanceAnyway {
				continue
			}
			choice, promptErr := waitForNextRound(in, out, "band", "band", true, result, func() error {
				return runLetterPatternRound(in, out, result, config, meta)
			})
			if promptErr != nil {
				return promptErr
			}
			if choice == stopTraining {
				return showTrainingEnd(in, out, summary)
			}
		}
	}
	return activityCommand(in, "workup", nil, "progress through dictionary rank bands", defaults, "", extraFlags, action)
}

func keybrCommand(in *os.File, out io.Writer) *cli.Command {
	defaults := defaultCLIOptions()
	defaults.pool = "1-10000"
	extraFlags := []cli.Flag{
		&cli.IntFlag{Name: "start-level", Value: 1, Usage: "first keybr level to run", Sources: cli.EnvVars("TTYP_START_LEVEL")},
	}
	action := func(_ context.Context, command *cli.Command) error {
		options, err := cliOptionsFromCommand(command)
		if err != nil {
			return cli.Exit(err, 2)
		}
		startLevel := command.Int("start-level")
		if startLevel < 1 || startLevel > len(keybrProgression) {
			return cli.Exit(fmt.Errorf("--start-level must be between 1 and %d", len(keybrProgression)), 2)
		}
		start := startLevel - 1
		if options.inputPath != "" || len(command.Args().Slice()) > 0 {
			return cli.Exit(errors.New("keybr accepts dictionary options but no --input or positional words"), 1)
		}

		summary := trainingSummary{Activity: "keybr"}
		dictionarySize, err := dictionaryEntryCount(options)
		if err != nil {
			return cli.Exit(err, 1)
		}
		letters := keybrBaseLetters + keybrProgression[:start]
		for index := start; index < len(keybrProgression); index++ {
			newLetter := rune(keybrProgression[index])
			letters += string(newLetter)
			patternText := keybrPattern(letters, newLetter)
			pattern, err := regexp.Compile(patternText)
			if err != nil {
				return cli.Exit(err, 1)
			}
			levelOptions := options
			levelOptions.pattern = pattern
			levelOptions.patternText = patternText
			availableWords, err := dictionaryMatchCount(levelOptions)
			if err != nil {
				return cli.Exit(err, 1)
			}
			levelWordCount := options.nwords
			if availableWords < levelWordCount {
				writeKeybrWordCountWarning(out, index+1, newLetter, letters, options.pool, levelWordCount, availableWords)
				levelWordCount = availableWords
			}
			if levelWordCount == 0 {
				continue
			}
			advanceAnyway := false
			var result TrainingRoundResult
			var meta roundMetadata
			var config InteractiveConfig
			for retry := 0; ; retry++ {
				levelOptions := options
				levelOptions.nwords = levelWordCount
				levelOptions.seed = retrySeed(options.seed, retry)
				levelOptions.pattern = pattern
				levelOptions.patternText = patternText
				targets, err := resolveTargets(levelOptions, nil)
				if err != nil {
					return cli.Exit(err, 1)
				}
				if options.gibberish {
					targets, err = mixKeybrTargets(targets, index, letters, newLetter, levelOptions.seed)
					if err != nil {
						return cli.Exit(err, 1)
					}
				}
				config = interactiveConfig(levelOptions, "keybr")
				config.OfferLetterPatterns = false
				meta = roundMetadata{
					Activity:       "keybr",
					Attempt:        retry + 1,
					Detail:         fmt.Sprintf("LEVEL %d · NEW %q", index+1, newLetter),
					TargetWPM:      options.minWPM,
					MinAccuracy:    options.minAccuracy,
					DictionarySize: dictionarySize,
				}
				result, err = runTrainingRound(targets, config, meta, in, out)
				summary.add(result)
				if errors.Is(err, ErrSessionInterrupted) {
					return showTrainingEnd(in, out, summary)
				}
				if errors.Is(err, ErrThresholdNotMet) || errors.Is(err, ErrRoundAborted) {
					choice, promptErr := waitForNextRound(in, out, "level", "level", false, result, func() error {
						return runLetterPatternRound(in, out, result, config, meta)
					})
					if promptErr != nil {
						return promptErr
					}
					switch choice {
					case stopTraining:
						return showTrainingEnd(in, out, summary)
					case advanceRound:
						advanceAnyway = true
						break
					}
					if advanceAnyway {
						break
					}
					continue
				}
				if err != nil {
					return cli.Exit(err, 1)
				}
				break
			}
			if index == len(keybrProgression)-1 {
				if patternErr := offerLetterPatternRound(in, out, result, config, meta); patternErr != nil {
					if errors.Is(patternErr, ErrSessionInterrupted) {
						return showTrainingEnd(in, out, summary)
					}
					return patternErr
				}
				summary.Completed = true
				return showTrainingEnd(in, out, summary)
			}
			if advanceAnyway {
				continue
			}
			choice, promptErr := waitForNextRound(in, out, "level", "level", true, result, func() error {
				return runLetterPatternRound(in, out, result, config, meta)
			})
			if promptErr != nil {
				return promptErr
			}
			if choice == stopTraining {
				return showTrainingEnd(in, out, summary)
			}
		}
		return showTrainingEnd(in, out, summary)
	}
	return activityCommand(in, "keybr", nil, "progress through keyboard letters", defaults, "", extraFlags, action)
}

func drillCommand(in *os.File, out io.Writer) *cli.Command {
	defaults := defaultCLIOptions()
	defaults.drillLetters = drillDefaultLetters
	defaults.drillStage = drillDefaultStage
	extraFlags := []cli.Flag{
		&cli.StringFlag{Name: "letters", Value: defaults.drillLetters, Usage: "lowercase letters to use for random drills", Sources: cli.EnvVars("TTYP_LETTERS")},
		&cli.IntFlag{Name: "stage", Value: defaults.drillStage, Usage: "drill stage: 1 for short groups, 2 for longer runs", Sources: cli.EnvVars("TTYP_STAGE")},
	}
	action := func(_ context.Context, command *cli.Command) error {
		options, err := cliOptionsFromCommand(command)
		if err != nil {
			return cli.Exit(err, 2)
		}
		if options.inputPath != "" || options.dictionaryPath != "" || len(command.Args().Slice()) > 0 {
			return cli.Exit(errors.New("drill accepts --letters and --stage but no input or dictionary options"), 1)
		}
		targets, err := randomDrillTargets(options.nwords, options.drillLetters, options.drillStage, options.seed)
		if err != nil {
			return cli.Exit(err, 2)
		}
		config := interactiveConfig(options, "drill")
		result, err := runTrainingRound(targets, config, roundMetadata{
			Activity:    "drill",
			Attempt:     1,
			Detail:      "LETTERS " + options.drillLetters,
			TargetWPM:   options.minWPM,
			MinAccuracy: options.minAccuracy,
		}, in, out)
		if config.OfferLetterPatterns && (err == nil || errors.Is(err, ErrThresholdNotMet) || errors.Is(err, ErrRoundAborted)) {
			if patternErr := offerLetterPatternRound(in, out, result, config, roundMetadata{
				Activity:    "drill",
				Attempt:     1,
				Detail:      "LETTERS " + options.drillLetters,
				TargetWPM:   options.minWPM,
				MinAccuracy: options.minAccuracy,
			}); patternErr != nil {
				err = patternErr
			}
		}
		summary := trainingSummary{Activity: "drill", Completed: result.Status == SessionCompleted && err == nil}
		summary.add(result)
		if err != nil {
			if errors.Is(err, ErrSessionInterrupted) {
				return showTrainingEnd(in, out, summary)
			}
			if errors.Is(err, ErrRoundAborted) {
				return showTrainingEnd(in, out, summary)
			}
			if errors.Is(err, ErrThresholdNotMet) {
				if endErr := showTrainingEnd(in, out, summary); endErr != nil {
					return endErr
				}
			}
			return cli.Exit(err, 1)
		}
		return showTrainingEnd(in, out, summary)
	}
	return activityCommand(in, "drill", nil, "practice random letter groups", defaults, "", extraFlags, action)
}

func retrySeed(seed int64, retry int) int64 {
	if retry == 0 {
		return seed
	}
	random := rand.New(rand.NewSource(seed))
	for index := 0; index < retry; index++ {
		seed = random.Int63()
	}
	return seed
}

func keybrPattern(letters string, newLetter rune) string {
	class := regexp.QuoteMeta(letters)
	return fmt.Sprintf("^[%s]*%c[%s]*$", class, newLetter, class)
}

func loadDictionary(options cliOptions) (Dictionary, error) {
	if options.dictionaryPath == "" {
		return DefaultDictionary(), nil
	}
	data, err := os.ReadFile(options.dictionaryPath)
	if err != nil {
		return Dictionary{}, fmt.Errorf("read dictionary file: %w", err)
	}
	dictionary, err := ParseDictionaryData(data)
	if err != nil {
		return Dictionary{}, fmt.Errorf("parse dictionary file: %w", err)
	}
	return dictionary, nil
}

func dictionaryEntryCount(options cliOptions) (int, error) {
	dictionary, err := loadDictionary(options)
	if err != nil {
		return 0, err
	}
	return len(dictionary.Entries()), nil
}

func dictionaryMatchCount(options cliOptions) (int, error) {
	dictionary, err := loadDictionary(options)
	if err != nil {
		return 0, err
	}
	poolStart, poolEnd, err := parsePool(options.pool)
	if err != nil {
		return 0, err
	}
	return dictionary.CountMatches(SelectionConfig{
		PoolStart:     poolStart,
		PoolEnd:       poolEnd,
		Pattern:       options.pattern,
		ExcludedWords: options.excludedWords,
	})
}

func writeKeybrWordCountWarning(out io.Writer, level int, newLetter rune, letters, pool string, requested, available int) {
	if available == 0 {
		fmt.Fprintf(out, "\r\n%sWARNING%s: keybr level %d adds %q and requested %d %s from pool %s using only active letters [%s], but no dictionary words match. Skipping this level.\r\n\r\n", ansiYellow, ansiReset, level, newLetter, requested, wordNoun(requested), pool, letters)
		return
	}
	fmt.Fprintf(out, "\r\n%sWARNING%s: keybr level %d adds %q and requested %d %s from pool %s using only active letters [%s], but only %d dictionary %s match. Continuing with %d %s for this level.\r\n\r\n", ansiYellow, ansiReset, level, newLetter, requested, wordNoun(requested), pool, letters, available, wordNoun(available), available, wordNoun(available))
}

func wordNoun(count int) string {
	if count == 1 {
		return "word"
	}
	return "words"
}

func writePatternWordCountWarning(out io.Writer, pattern, pool string, requested, available int) {
	if available == 0 {
		fmt.Fprintf(out, "\r\n%sWARNING%s: patterns requested %d %s from pool %s matching %q, but no dictionary words match.\r\n\r\n", ansiYellow, ansiReset, requested, wordNoun(requested), pool, pattern)
		return
	}
	fmt.Fprintf(out, "\r\n%sWARNING%s: patterns requested %d %s from pool %s matching %q, but only %d dictionary %s match. Continuing with %d %s.\r\n\r\n", ansiYellow, ansiReset, requested, wordNoun(requested), pool, pattern, available, wordNoun(available), available, wordNoun(available))
}

func resolveLongestTargets(options cliOptions, positional []string) ([]string, error) {
	if len(positional) > 0 || options.inputPath != "" {
		return nil, errors.New("longest accepts dictionary options but no --input or positional words")
	}
	dictionary, err := loadDictionary(options)
	if err != nil {
		return nil, err
	}
	start, end, err := parsePool(options.pool)
	if err != nil {
		return nil, err
	}
	candidates := make([]DictionaryEntry, 0)
	excluded := excludedWordSet(options.excludedWords)
	for _, entry := range dictionary.Entries() {
		if entry.Rank < start || entry.Rank > end || !usableDictionaryWord(entry.Word) || !options.pattern.MatchString(entry.Word) {
			continue
		}
		if _, ok := excluded[entry.Word]; ok {
			continue
		}
		candidates = append(candidates, entry)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		iLength := utf8.RuneCountInString(candidates[i].Word)
		jLength := utf8.RuneCountInString(candidates[j].Word)
		if iLength != jLength {
			return iLength > jLength
		}
		return candidates[i].Rank < candidates[j].Rank
	})
	if len(candidates) > 200 {
		candidates = candidates[:200]
	}
	if options.nwords > len(candidates) {
		return nil, fmt.Errorf("dictionary does not contain enough long words: requested %d, found %d", options.nwords, len(candidates))
	}
	rand.New(rand.NewSource(options.seed)).Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})
	targets := make([]string, options.nwords)
	for index := range targets {
		targets[index] = candidates[index].Word
	}
	return targets, nil
}
