package main

import (
	"errors"
	"time"
	"unicode/utf8"
)

const defaultSlowPerRune = 150 * time.Millisecond

var ErrSessionNotActive = errors.New("typing session is not active")
var ErrWordTooWide = errors.New("word is wider than the available prompt")

type SessionStatus uint8

const (
	SessionActive SessionStatus = iota
	SessionCompleted
	SessionAborted
)

type InputKind uint8

const (
	InputRune InputKind = iota
	InputSpace
	InputBackspace
	InputDeleteWord
	InputCtrlC
	InputReturn
)

type Input struct {
	Kind InputKind
	Rune rune
}

func RuneInput(r rune) Input { return Input{Kind: InputRune, Rune: r} }

type TimingConfig struct {
	SlowPerRune time.Duration
	TargetWPM   float64
	Penalty     time.Duration
}

func DefaultTimingConfig() TimingConfig {
	return TimingConfig{SlowPerRune: defaultSlowPerRune, Penalty: time.Second}
}

func (c TimingConfig) slowThreshold(target string) time.Duration {
	runes := utf8.RuneCountInString(target)
	if c.TargetWPM > 0 {
		seconds := float64(runes) * 12 / c.TargetWPM
		return time.Duration(seconds * float64(time.Second))
	}
	perRune := c.SlowPerRune
	if perRune <= 0 {
		perRune = defaultSlowPerRune
	}
	return time.Duration(runes) * perRune
}

func (c TimingConfig) extraSlowThreshold(target string) time.Duration {
	return 2 * c.slowThreshold(target)
}

type Attempt struct {
	Target    string
	Entered   string
	Correct   bool
	Slow      bool
	ExtraSlow bool
	Duration  time.Duration
	TargetIdx int
}

type Session struct {
	targets        []string
	config         TimingConfig
	status         SessionStatus
	focus          int
	current        []rune
	wordStarted    time.Time
	sessionStarted time.Time
	endedAt        time.Time
	attempts       []Attempt
}

func NewSession(targets []string, config TimingConfig) *Session {
	copyTargets := append([]string(nil), targets...)
	if config.SlowPerRune <= 0 && config.TargetWPM <= 0 {
		config.SlowPerRune = defaultSlowPerRune
	}
	return &Session{
		targets: copyTargets,
		config:  config,
		status:  SessionActive,
	}
}

func (s *Session) Apply(input Input, now time.Time) error {
	if s.status != SessionActive {
		return ErrSessionNotActive
	}

	switch input.Kind {
	case InputCtrlC:
		s.abort(now)
	case InputBackspace:
		if len(s.current) > 0 {
			s.current = s.current[:len(s.current)-1]
		}
	case InputDeleteWord:
		s.current = nil
	case InputRune:
		if input.Rune == ' ' || input.Rune == '\t' || input.Rune == '\r' || input.Rune == '\n' {
			return nil
		}
		if !utf8.ValidRune(input.Rune) {
			return nil
		}
		if s.wordStarted.IsZero() {
			s.wordStarted = now
			if s.sessionStarted.IsZero() {
				s.sessionStarted = now
			}
		}
		s.current = append(s.current, input.Rune)
	case InputSpace:
		if len(s.current) == 0 {
			return nil
		}
		s.commit(now)
	}
	return nil
}

func (s *Session) commit(now time.Time) {
	target := s.targets[s.focus]
	entered := string(s.current)
	duration := now.Sub(s.wordStarted)
	s.attempts = append(s.attempts, Attempt{
		Target:    target,
		Entered:   entered,
		Correct:   entered == target,
		Slow:      duration > s.config.slowThreshold(target),
		ExtraSlow: duration >= s.config.extraSlowThreshold(target),
		Duration:  duration,
		TargetIdx: s.focus,
	})
	s.current = nil
	s.wordStarted = time.Time{}
	s.focus++
	if s.focus == len(s.targets) {
		s.status = SessionCompleted
		s.endedAt = now
	}
}

func (s *Session) abort(now time.Time) {
	s.status = SessionAborted
	s.endedAt = now
}

func (s *Session) Status() SessionStatus { return s.status }

func (s *Session) FocusIndex() int { return s.focus }

func (s *Session) CurrentTarget() string {
	if s.focus >= len(s.targets) {
		return ""
	}
	return s.targets[s.focus]
}

func (s *Session) CurrentText() string { return string(s.current) }

func (s *Session) Targets() []string {
	return append([]string(nil), s.targets...)
}

func (s *Session) Attempts() []Attempt {
	return append([]Attempt(nil), s.attempts...)
}

func (s *Session) StartedAt() time.Time { return s.sessionStarted }

func (s *Session) EndedAt() time.Time { return s.endedAt }

type Metrics struct {
	Elapsed      time.Duration
	RawWPM       float64
	PenalizedWPM float64
	Accuracy     float64
	Correct      int
	Incorrect    int
	Unattempted  int
	Attempted    int
}

func (s *Session) Metrics(now time.Time) Metrics {
	m := Metrics{
		Attempted:   len(s.attempts),
		Unattempted: len(s.targets) - len(s.attempts),
	}
	if m.Unattempted < 0 {
		m.Unattempted = 0
	}
	for _, attempt := range s.attempts {
		if attempt.Correct {
			m.Correct++
		} else {
			m.Incorrect++
		}
	}
	if m.Attempted > 0 {
		m.Accuracy = float64(m.Correct) / float64(m.Attempted) * 100
	}
	if s.sessionStarted.IsZero() {
		return m
	}
	end := now
	if !s.endedAt.IsZero() {
		end = s.endedAt
	}
	m.Elapsed = end.Sub(s.sessionStarted)
	if m.Elapsed <= 0 {
		return m
	}
	targetCharacters := standardCharacterCount(s.attempts)
	minutes := m.Elapsed.Minutes()
	m.RawWPM = float64(targetCharacters) / 5 / minutes
	penalized := m.Elapsed + time.Duration(m.Incorrect)*s.config.Penalty
	if penalized > 0 {
		m.PenalizedWPM = float64(targetCharacters) / 5 / penalized.Minutes()
	}
	return m
}

// standardCharacterCount applies the conventional five-keystrokes-per-word
// WPM definition. The spaces between committed target words count as
// characters alongside the target runes.
func standardCharacterCount(attempts []Attempt) int {
	characters := 0
	for _, attempt := range attempts {
		characters += utf8.RuneCountInString(attempt.Target)
	}
	if len(attempts) > 1 {
		characters += len(attempts) - 1
	}
	return characters
}

type ParagraphLine struct {
	Start int
	End   int
}

type Paragraph struct {
	Lines []ParagraphLine
}

// BuildParagraph wraps the complete target sequence once. The renderer uses
// the same word ranges for the static target text and the live input lines.
func BuildParagraph(targets []string, width int) (Paragraph, error) {
	if width < 1 {
		width = 1
	}
	for _, target := range targets {
		if utf8.RuneCountInString(target) > width {
			return Paragraph{}, ErrWordTooWide
		}
	}

	paragraph := Paragraph{}
	start := 0
	lineWidth := 0
	for end, target := range targets {
		wordWidth := utf8.RuneCountInString(target)
		nextWidth := wordWidth
		if end > start {
			nextWidth++
		}
		if end > start && lineWidth+nextWidth > width {
			paragraph.Lines = append(paragraph.Lines, ParagraphLine{Start: start, End: end})
			start = end
			lineWidth = wordWidth
			continue
		}
		lineWidth += nextWidth
	}
	if start < len(targets) {
		paragraph.Lines = append(paragraph.Lines, ParagraphLine{Start: start, End: len(targets)})
	}
	return paragraph, nil
}
