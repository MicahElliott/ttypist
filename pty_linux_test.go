//go:build linux

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

func TestPTYHelperProcess(t *testing.T) {
	if os.Getenv("TTYP_TEST_PTY") != "1" {
		return
	}

	args := os.Args
	for index, arg := range args {
		if arg == "--" {
			args = args[index+1:]
			break
		}
	}
	before, err := term.GetState(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Fprintln(os.Stderr, "get initial terminal state:", err)
		os.Exit(1)
	}
	exitCode := runCLI(args, os.Stdin, os.Stdout, os.Stderr)
	after, err := term.GetState(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Fprintln(os.Stderr, "get restored terminal state:", err)
		os.Exit(1)
	}
	if reflect.DeepEqual(before, after) {
		fmt.Fprint(os.Stdout, "\r\nPTY_TERMINAL_RESTORED\r\n")
	} else {
		fmt.Fprint(os.Stdout, "\r\nPTY_TERMINAL_NOT_RESTORED\r\n")
	}
	os.Exit(exitCode)
}

func TestPTYCompletionAdvancesPromptAndRestoresTerminal(t *testing.T) {
	pty := startPTYWithSize(t, 20, "--min-wpm", "0", "--min-accuracy", "0", "one", "two", "three", "four", "five")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "one two three four ")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "five ")
	pty.waitFor(t, "Test of 5 words")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("completion process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("completion output = %q, want restored terminal marker", output)
	}
	if strings.Contains(output, "PTY_TERMINAL_NOT_RESTORED") {
		t.Fatalf("completion output = %q, terminal was not restored", output)
	}
}

func TestPTYTypeSubcommandCompletesAndRestoresTerminal(t *testing.T) {
	pty := startPTY(t, "type", "--min-wpm", "0", "--min-accuracy", "0", "one")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "one ")
	pty.waitFor(t, "Test of 1 words")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("type subcommand process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("type subcommand output = %q, want restored terminal marker", output)
	}
}

func TestPTYFinalScreenOffersStats(t *testing.T) {
	pty := startPTY(t, "--min-wpm", "0", "--min-accuracy", "0", "one")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "one ")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "s")
	pty.waitFor(t, "STATS")
	pty.waitFor(t, "Press <ENTER> to return")
	pty.write(t, "\r")
	pty.waitFor(t, "TRAINING SUMMARY")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("stats screen process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "Recent sessions") {
		t.Fatalf("stats screen output = %q, want recent sessions", output)
	}
}

func TestPTYFinalScreenReturnsToTraining(t *testing.T) {
	pty := startPTY(t, "--min-wpm", "0", "--min-accuracy", "0", "one")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "one ")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "t")
	pty.waitFor(t, "Press <ENTER> to begin test")
	pty.write(t, "\r")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "one ")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("return-to-training process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("return-to-training output = %q, want restored terminal marker", output)
	}
}

func TestPTYPatternsWarnsAndUsesAvailableWords(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	words := []string{"print", "printer", "word", "content", "moment", "stable", "project", "could", "between", "however"}
	entries := make([]string, 0, len(words)+1)
	for index, word := range words {
		entries = append(entries, fmt.Sprintf("%d\t1\t%s", index+1, word))
	}
	entries = append(entries, "300\t1\trecord")
	if err := os.WriteFile(dictionary, []byte(strings.Join(entries, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pty := startPTY(t, "patterns", "--dict", dictionary, "--nwords", "50", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "WARNING")
	pty.waitFor(t, "patterns requested 50 words")
	pty.waitFor(t, "only 11 dictionary words match")
	pty.waitFor(t, "Continuing with 11 words")
	pty.waitFor(t, "WORDS 11")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Interrupted test")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("patterns shortfall process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("patterns shortfall output = %q, want restored terminal marker", output)
	}
}

func TestPTYPatternsRepeatUsesNewTargetSequence(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	words := []string{"should", "could", "would", "might", "government", "have", "have", "however", "back", "between"}
	if err := os.WriteFile(dictionary, []byte(strings.Join(words, "\n")+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	options := defaultCLIOptions()
	options.dictionaryPath = dictionary
	options.pool = "1-10"
	options.nwords = 10
	options.seed = 1234
	options.patternText = magicPattern
	options.pattern = regexp.MustCompile(magicPattern)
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
		t.Fatalf("pattern retry targets = %v and %v, want different sequences", first, second)
	}

	pty := startPTYWithSize(t, 200, "patterns", "--dict", dictionary, "--nwords", "10", "--seed", "1234", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()
	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	if !strings.Contains(pty.output.String(), strings.Join(first, " ")) {
		t.Fatalf("first pattern target output = %q, want %q", pty.output.String(), strings.Join(first, " "))
	}
	pty.write(t, strings.Join(first, " ")+" ")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "t")
	pty.waitFor(t, "Press <ENTER> to begin test")
	pty.write(t, "\r")
	pty.waitFor(t, "\r\n> ")
	if !strings.Contains(pty.output.String(), strings.Join(second, " ")) {
		t.Fatalf("repeated pattern target output = %q, want %q", pty.output.String(), strings.Join(second, " "))
	}
	pty.write(t, strings.Join(second, " ")+" ")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("patterns repeat process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("patterns repeat output = %q, want restored terminal marker", output)
	}
}

func TestPTYCtrlCRestoresTerminal(t *testing.T) {
	pty := startPTY(t, "--min-wpm", "0", "--min-accuracy", "0", "one", "two")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Interrupted test")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("Ctrl-C process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("Ctrl-C output = %q, want restored terminal marker", output)
	}
	if strings.Contains(output, "PTY_TERMINAL_NOT_RESTORED") {
		t.Fatalf("Ctrl-C output = %q, terminal was not restored", output)
	}
}

func TestPTYPracticeWaitsForExplicitFinish(t *testing.T) {
	pty := startPTY(t, "--min-wpm", "0", "--min-accuracy", "0", "one")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "two ")
	pty.waitFor(t, "Type these review words")
	pty.write(t, "one one ")
	pty.write(t, "\r")
	pty.waitFor(t, "Practice: 2 words, 2 correct.")
	pty.waitFor(t, "Press <ENTER> to continue to the round summary")
	pty.write(t, "\r")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("practice process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("practice output = %q, want restored terminal marker", output)
	}
}

func TestPTYOffersMissedLetterPatternRound(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	if err := os.WriteFile(dictionary, []byte("1\t1\tman\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pty := startPTY(t, "--dict", dictionary, "--nwords", "1", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "han ")
	pty.waitFor(t, "problem letters:")
	pty.waitFor(t, "Type these review words")
	pty.write(t, "\r")
	pty.waitFor(t, "Practice: 0 words, 0 correct.")
	pty.waitFor(t, "Press <ENTER> to continue to the round summary")
	pty.write(t, "\r")
	pty.waitFor(t, "Press <P> for a letter-pattern drill")
	pty.write(t, "p")
	pty.waitFor(t, "PATTERNS")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "man ")
	pty.waitFor(t, "Test of 1 words")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("letter pattern process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("letter pattern output = %q, want restored terminal marker", output)
	}
}

func TestPTYCanAdvancePastFailedWorkupBand(t *testing.T) {
	pty := startPTY(t, "workup", "--start-level", "2", "--end-level", "5", "--band-size", "2", "--nwords", "1", "--min-wpm", "0", "--min-accuracy", "100")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "BAND 2-3")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "x ")
	pty.waitFor(t, "Status: ")
	pty.waitFor(t, "SORRY")
	pty.waitFor(t, "Type these review words")
	pty.write(t, "\r")
	pty.waitFor(t, "Press <ENTER> to continue to the round summary")
	pty.write(t, "\r")
	pty.waitFor(t, "Press a letter for")
	pty.waitFor(t, "band anyway")
	pty.write(t, "n")
	pty.waitFor(t, "BAND 4-5")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("advance past failed band process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("advance past failed band output = %q, want restored terminal marker", output)
	}
	if sorryAt, reviewAt := strings.Index(output, "SORRY"), strings.Index(output, "Type these review words"); sorryAt < 0 || reviewAt < 0 || sorryAt > reviewAt {
		t.Fatalf("failed round output order = %q, want SORRY before review", output)
	}
}

func TestPTYEnterAbortsOnlyCurrentWorkupRound(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	if err := os.WriteFile(dictionary, []byte("2\t2\tthe\n3\t3\tthat\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pty := startPTY(t, "workup", "--dict", dictionary, "--start-level", "2", "--end-level", "5", "--band-size", "2", "--nwords", "2", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "BAND 2-3")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "x ")
	pty.write(t, "\r")
	pty.waitFor(t, "Interrupted test of 1 words")
	pty.waitFor(t, "Status: ")
	pty.waitFor(t, "SORRY")
	pty.waitFor(t, "Type these review words")
	pty.write(t, "\r")
	pty.waitFor(t, "Press <ENTER> to continue to the round summary")
	pty.write(t, "\r")
	pty.waitFor(t, "Press a letter for")
	pty.write(t, "q")
	pty.waitFor(t, "TRAINING SUMMARY")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("Enter-aborted workup process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("Enter-aborted workup output = %q, want restored terminal marker", output)
	}
}

func TestPTYKeybrGibberishStartsAndRestoresTerminal(t *testing.T) {
	pty := startPTY(t, "keybr", "--gibberish", "--start-level", "1", "--nwords", "3", "--seed", "1234", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.waitFor(t, "╻┏ ┏━╸")
	pty.begin(t)
	pty.waitFor(t, "LEVEL 1")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Interrupted test")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("keybr gibberish process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("keybr gibberish output = %q, want restored terminal marker", output)
	}
}

func TestPTYKeybrWarnsAndUsesAvailableWords(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	if err := os.WriteFile(dictionary, []byte("1\t1\tzoo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pty := startPTY(t, "keybr", "--dict", dictionary, "--start-level", "16", "--nwords", "2", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "WARNING")
	pty.waitFor(t, "keybr level 16 adds 'z'")
	pty.waitFor(t, "only 1 dictionary word match")
	pty.waitFor(t, "Continuing with 1 word")
	pty.waitFor(t, "LEVEL 16")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "zoo ")
	pty.waitFor(t, "Press a letter for")
	pty.write(t, "q")
	pty.waitFor(t, "TRAINING SUMMARY")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("keybr shortfall process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("keybr shortfall output = %q, want restored terminal marker", output)
	}
}

func TestPTYKeybrStartLevelIsOneBased(t *testing.T) {
	dictionary := t.TempDir() + "/words.txt"
	if err := os.WriteFile(dictionary, []byte("1\t1\tpup\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pty := startPTY(t, "keybr", "--dict", dictionary, "--start-level", "10", "--nwords", "1", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "LEVEL 10")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Interrupted test")
	pty.waitFor(t, "TRAINING SUMMARY")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("keybr start-level process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("keybr start-level output = %q, want restored terminal marker", output)
	}
}

func TestPTYDrillStartsAndRestoresTerminal(t *testing.T) {
	pty := startPTY(t, "drill", "--letters", "et", "--stage", "1", "--nwords", "3", "--seed", "1234", "--min-wpm", "0", "--min-accuracy", "0")
	defer pty.close()

	pty.begin(t)
	pty.waitFor(t, "LETTERS et")
	pty.waitFor(t, "\r\n> ")
	pty.write(t, "\x03")
	pty.waitFor(t, "Interrupted test")
	pty.waitFor(t, "Press <T> to return to training")
	pty.write(t, "\r")

	output, err := pty.finish()
	if err != nil {
		t.Fatalf("drill process = %v; output = %q", err, output)
	}
	if !strings.Contains(output, "PTY_TERMINAL_RESTORED") {
		t.Fatalf("drill output = %q, want restored terminal marker", output)
	}
}

type testPTY struct {
	master *os.File
	cmd    *exec.Cmd
	chunks chan []byte
	output bytes.Buffer
	scan   int
}

func startPTY(t *testing.T, args ...string) *testPTY {
	return startPTYWithSize(t, 80, args...)
}

func startPTYWithSize(t *testing.T, columns int, args ...string) *testPTY {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("open PTY master: %v", err)
	}
	ptyNumber, err := unix.IoctlGetInt(int(master.Fd()), unix.TIOCGPTN)
	if err != nil {
		master.Close()
		t.Fatalf("get PTY number: %v", err)
	}
	if err := unix.IoctlSetPointerInt(int(master.Fd()), unix.TIOCSPTLCK, 0); err != nil {
		master.Close()
		t.Fatalf("unlock PTY: %v", err)
	}
	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", ptyNumber), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		master.Close()
		t.Fatalf("open PTY slave: %v", err)
	}
	if err := unix.IoctlSetWinsize(int(master.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: uint16(columns)}); err != nil {
		slave.Close()
		master.Close()
		t.Fatalf("set PTY size: %v", err)
	}

	cmdArgs := append([]string{"-test.run=TestPTYHelperProcess", "--"}, args...)
	cmd := exec.Command(os.Args[0], cmdArgs...)
	cmd.Env = append(os.Environ(), "TTYP_TEST_PTY=1", "XDG_DATA_HOME="+t.TempDir())
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 0}
	if err := cmd.Start(); err != nil {
		slave.Close()
		master.Close()
		t.Fatalf("start PTY child: %v", err)
	}
	if err := slave.Close(); err != nil {
		master.Close()
		t.Fatalf("close PTY slave: %v", err)
	}

	pty := &testPTY{master: master, cmd: cmd, chunks: make(chan []byte, 16)}
	go pty.read()
	t.Cleanup(pty.close)
	return pty
}

func (p *testPTY) read() {
	buffer := make([]byte, 4096)
	for {
		count, err := p.master.Read(buffer)
		if count > 0 {
			chunk := append([]byte(nil), buffer[:count]...)
			p.chunks <- chunk
		}
		if err != nil {
			close(p.chunks)
			return
		}
	}
}

func (p *testPTY) waitFor(t *testing.T, needle string) {
	t.Helper()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		text := p.output.String()
		if index := strings.Index(text[p.scan:], needle); index >= 0 {
			p.scan += index + len(needle)
			return
		}
		select {
		case chunk, ok := <-p.chunks:
			if !ok {
				t.Fatalf("PTY closed before %q; output = %q", needle, p.output.String())
			}
			p.output.Write(chunk)
		case <-deadline.C:
			t.Fatalf("timed out waiting for %q; output = %q", needle, p.output.String())
		}
	}
}

func (p *testPTY) write(t *testing.T, input string) {
	t.Helper()
	if _, err := p.master.Write([]byte(input)); err != nil {
		t.Fatalf("write PTY input %q: %v", input, err)
	}
}

func (p *testPTY) begin(t *testing.T) {
	t.Helper()
	p.waitFor(t, "Press <ENTER> to begin test")
	p.write(t, "\r")
}

func (p *testPTY) finish() (string, error) {
	err := p.cmd.Wait()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case chunk, ok := <-p.chunks:
			if !ok {
				return p.output.String(), err
			}
			p.output.Write(chunk)
		case <-deadline.C:
			return p.output.String(), fmt.Errorf("timed out draining PTY output: %w", err)
		}
	}
}

func (p *testPTY) close() {
	if p.master != nil {
		_ = p.master.Close()
		p.master = nil
	}
	if p.cmd != nil && p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}
