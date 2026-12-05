# Ttypist MVP

Status: complete

Ttypist is a local, single-user terminal typing tutor. Its first release should
replace the main `zyping/bin/ttypist` workflow while adding reliable per-word
timing and a paragraph-aligned, line-oriented display.

## Product boundary

The MVP includes:

- one interactive typing session over a selected sequence of words;
- terminal-width rendering with a static target paragraph and aligned input;
- printable input, Backspace, `Ctrl-W`, `Ctrl-C`, and clean terminal restore;
- per-word elapsed time, correctness, slow-word coloring, and session timing;
- WPM, raw WPM, accuracy, a combined wrong/slow review, and a post-session
  practice round;
- dictionary selection by rank range, regular expression, exclusions, custom
  dictionary, and supplied text;
- local persistence of sessions and attempts;
- a stats command for recent sessions and hardest words;
- command-line configuration and useful exit status for shell loops.

The MVP does not include a menu-driven course system, adaptive strength
calculation, per-letter statistics, mouse support, or multiple user profiles.

## Interaction contract

The exercise is a single logical sequence of target words. The renderer wraps
the complete target paragraph before typing begins and uses those same word
breaks for the input lines:

```text
  when this made while from however
  some between now world

> when this made while from however
  some between now world
```

The target paragraph remains unchanged. The current input line is redrawn as
the user types; after the final word on a line is committed, the renderer
appends exactly one new input line. A word is never split across lines, and the
engine remains independent of terminal escape sequences.

Space commits the current word. A committed word advances the focus and
records its result. A word is correct when its entered text exactly matches the
target. The target is shown in the result color after commitment, then the
next word becomes active.

The timer starts with the first printable character of a word and stops when
the word is committed. Backspace and `Ctrl-W` edit the current word and do not
reset its timer; time spent correcting an entry is part of typing performance.
The session timer starts with the first printable character and ends when the
session completes or the user quits.

Return aborts the active typing round after its committed words and restores
the terminal. `Ctrl-C` exits the entire training run immediately. The program
shows a separate startup screen before each activity, then a one-line status
bar for each round. Each completed or aborted round shows its result before
optional review practice. After review practice, `P`
starts a letter-pattern drill when missed letters are available, `R` repeats
the band or level, `N` advances to the next one, and `Q` finishes training.
`Ctrl-C` remains an immediate quit path. The final summary offers the recorded
stats screen. A completed session
is the configured number of words, or the words supplied by a finite custom
source. An early quit is saved as an interrupted session when it contains
attempts.

## Timing and metrics

The slow-word threshold is configurable. The default is 150 milliseconds per
target rune. The CLI
should also support a target-WPM setting that derives the threshold from the
target word length. The selected threshold and timing mode belong in the saved
session metadata.

A word at least twice over its slow-word threshold is extra slow and is shown
in orange. Other slow words are yellow; incorrect words are red.

Session metrics are:

- elapsed session time;
- raw WPM based on target characters, including spaces between words, divided
  by five;
- accuracy as correct committed words divided by committed target words;
- penalized WPM, using a configurable penalty per incorrect word;
- correct, incorrect, and unattempted counts.

Incorrect words are reported as `entered -> target`. Slow correct words receive
their own color so correctness and speed remain distinguishable.

## Configuration

The initial CLI should support equivalent capabilities to `zyping`:

```text
ttypist run
  --nwords 30
  --pool 1-200
  --pattern .
  --exclude erm,government
  --dict path/to/words
  --input path/to/text
  --seed 1234
  --slow-ms-per-rune 150
  --target-wpm 50
  --penalty-seconds 1
  --min-wpm 50
  --min-accuracy 92
  --practice-chunks
```

The CLI generates a random seed when `--seed` is omitted. Pass a fixed value,
such as `--seed 1234`, when a repeatable word sequence is useful for debugging
or practice.

The command uses GNU-style long options with short aliases for common flags.
Generate shell completion and a man page with:

```sh
make completion-zsh
source ttypist.zsh
make man
man ./ttypist.1
```

The same settings can come from `TTYP_*` environment variables, including
`TTYP_NWORDS`, `TTYP_POOL`, `TTYP_EXCLUDE`, `TTYP_SEED`, and `TTYP_TARGET_WPM`.
`--exclude` accepts repeated or comma-separated dictionary words. An optional
configuration file can be selected with `--config path/to/config.toml` or
`TTYP_CONFIG`; JSON, YAML, and TOML files use keys matching the flag names.
Configuration precedence is explicit CLI flags, environment variables, the
selected config file, and built-in defaults.

Post-session practice can include randomized four-rune fragments for review
words when `--practice-chunks` or `TTYP_PRACTICE_CHUNKS` is enabled. It is off
by default.

The default completion targets are 50 WPM and 92% accuracy, matching the
original zyping workflow; `--min-wpm` and `--min-accuracy` can override them.

The default word list is the existing `10k-3.num` data file embedded in the
binary. A custom dictionary or input source can override it. Editing the
default word list is outside this MVP.

## Persistence and stats

The MVP uses an append-only JSONL data store at
`$XDG_DATA_HOME/ttypist/sessions.jsonl`, falling back to
`~/.local/share/ttypist/sessions.jsonl`. It records session configuration and
outcome, plus each attempted word, entered text, correctness, timing, and
activity metadata. The schema should leave room for later courses and
activities without requiring those features now.

`ttypist stats` should show recent session results and the most frequently
missed target words. It renders compact accuracy and penalized-WPM graphs with
`github.com/guptarohit/asciigraph`; no external plotting service is required.
The Hardest words section includes both miss counts and delay counts for words
that crossed the configured slow-word threshold.

After a completed session, the summary shows wrong and slow words together,
with wrong words shown as target/entered, for example:

```text
Wrong / slow:
✗ did/didi   ✗~ will/ewill(.8)   ~ year(.4)

Test of 50 words took 40 seconds; problem letters: PLM
WPM: 73.7 (raw: 79.2)
Acc: 94% (47/50)
Status: SORRY, repeat recommended.
```

Problem letters are shown on the timed summary line in red when a single
letter substitution can be identified. The status line follows the accuracy
line and is green for a passing round or red when repetition is recommended.

When timing crosses the configured slow-word threshold, the `Wrong / slow`
section includes each affected word and its elapsed seconds. Extra slow words
are orange, ordinary slow words are yellow, and incorrect slow words are
red. Slow correct words remain visibly distinct from incorrect words while
typing.
The review markers are `✗` for wrong, `~` for slow, and `~~` for extra slow;
wrong-only entries do not show elapsed time. When an incorrect entry differs
from its target by exactly one substituted rune, both differing runes are
underlined. Ambiguous edits such as transpositions remain unclassified.

The review practice round presents unique wrong or slow target words repeatedly
in a randomized free-form input. It is untimed, accepts the same editing keys,
and ends only when the user presses Return or `Ctrl-C`. It reports how many
entered words matched a review word. Its repetition weighting favors wrong and
slow words, then wrong words, then really slow words, then slow words.
Four-rune fragments are optional and can be enabled with
`--practice-chunks`.

When a wrong word has exactly one substituted target letter, the review
underlines the target and entered letters and offers a `P` prompt for an
optional timed `patterns` round using dictionary words containing those missed
letters. The supplemental round is recorded as a `patterns` session and does
not affect the enclosing course band or level.

## Executable acceptance scenarios

These scenarios describe tests of the session engine. They should use a fake
clock and synthetic key events so timing tests do not sleep.

### Basic completion

Given targets `one two`, when the events are `o n e Space t w o Space`, the
engine records two correct attempts and completes the session.

### Per-word timing

Given a clock and targets `one two`, advancing the clock separately between
the first printable character and each Space records two independent durations
and a correct session duration.

### Editing

Given target `same`, the events `s a m x Ctrl-W s a m e Space` record entered
text `same`, include the whole correction interval in the duration, and mark
the attempt correct.

### Incorrect word

Given target `which`, the events `w h o Space` record entered text `who`, mark
the attempt incorrect, and advance to the next target.

### Paragraph layout

Given a terminal width, the renderer wraps all target words once, prints the
target paragraph before input begins, and uses the same word ranges for the
input lines without duplicating attempts.

### Quit safety

Given an active session, `Ctrl-C` returns an interrupted result and the terminal
adapter restores the original terminal mode.

### Return handling

Given an active session, Return aborts the current round without committing an
unfinished word, reports only completed attempts, and transitions to review
practice and the training choice prompt.

### Deterministic selection

Given the same dictionary, selection configuration, and seed, two sessions
produce the same target sequence.

### Missed and slow-word practice

Given a completed session with missed or slow targets, the renderer presents
those targets and optional four-rune fragments in randomized order, accepts
free-form input without affecting session timing, and ends on Return or `Ctrl-C`
with a practice result.

Given a wrong word with one substituted letter, the review identifies the
missed target letter and offers a letter-pattern round. The selected pattern
round uses matching dictionary words and is persisted independently.

## Implementation sequence

Complete these as small vertical slices. Each slice should leave the program
buildable and should add or update its acceptance tests.

- [x] Establish the Go module, timing/session engine, paragraph planner,
  and append-only terminal renderer.
- [x] Add the embedded default dictionary and deterministic word selection.
- [x] Add CLI configuration for word count, pool, pattern, custom input, seed,
  timing, penalties, and completion thresholds.
- [x] Add session and per-word persistence under the XDG data directory.
- [x] Add the post-session missed and slow-word practice round.
- [x] Add `stats` with recent sessions and hardest words.
- [x] Add PTY coverage for completion, `Ctrl-C`, terminal restoration, and
  prompt advancement.
- [x] Recheck the release gate and document the finished command examples.

The keybr, work-up, keyboard-pattern, longest-word, and drill activities reuse
the same session engine and round flow.

## Release gate

The MVP is ready when a user can run a normal session from a fresh checkout,
complete it in a typical 80-column terminal, see the static target paragraph and
per-word colors, review metrics, practice misses, restart the program, and see
the resulting session in `stats`. The engine tests pass, and a PTY smoke test
verifies terminal restoration on completion and `Ctrl-C`.

## Release verification and command examples

Run the release checks from the repository root:

```sh
make check
go test -run 'TestPTY' -v ./...
make build
make completion-zsh
make man
```

Start a deterministic practice session with selected dictionary words:

```sh
./ttypist --nwords 30 --pool 1-200 --seed 1234
./ttypist --dict words.txt --pattern '^[a-z]+$' --nwords 20
./ttypist --input passage.txt --min-wpm 50 --min-accuracy 92
./ttypist stats
```

The same run settings can be supplied through `TTYP_*` variables or a
configuration file selected with `--config`.

## Post-MVP activity commands

The normal timed session is available as `type`; the root command remains a
shorthand for it, and `run` is retained as a compatibility alias:

```sh
./ttypist type --nwords 30 --seed 1234
./ttypist patterns
./ttypist magic                 # alias for patterns
./ttypist longest --nwords 50
./ttypist workup --start-level 1 --end-level 1000
./ttypist drill --letters et --stage 1
./ttypist drill --letters eta --stage 2
./ttypist keybr --start-level 1
./ttypist keybr --gibberish --start-level 1
./ttypist stats --activity keybr
```

`patterns` uses the built-in magic-key pattern set and accepts `--pattern` to
replace it. `longest` selects randomly from the 200 longest usable words in
its dictionary pool. `workup` repeats each rank band until its WPM and
accuracy thresholds are met. `drill` generates reproducible random groups from
the letters supplied with `--letters`; stage 1 uses groups of one to three
letters and stage 2 uses longer runs. `keybr` progresses through the built-in
letter sequence, repeating a level with a new target set when its thresholds
are not met. If a level has fewer matching dictionary words than requested, it
warns with the level constraints and continues with the available words.
`--gibberish` mixes deterministic pseudo-words constrained to the current
level's letters into keybr targets. All activities reuse the timed session
engine and save their activity name with each session.
