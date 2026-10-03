# Session save — 2026-10-03 — main

## Goal

Build out the ttypist MVP from `design.md` and establish a repeatable,
testable workflow for future sessions.

## Completed work

- Built the Go session engine with per-word timing, correction handling,
  correctness, slow-word feedback, metrics, and deterministic selection.
- Built the terminal renderer with static paragraph alignment, append-only
  input lines, UTF-8 input, Backspace, `Ctrl-W`, ignored Return, `Ctrl-C`, and
  raw-mode restoration.
- Added the embedded dictionary, CLI commands and flags, environment/config
  sources, persistence, untimed missed-word practice, and `stats` reporting.
- Added `Makefile`, `.gitignore`, project `AGENTS.md`, and the MVP acceptance
  contract and implementation checklist.
- Fixed raw-mode line endings so appended prompts and summaries remain aligned.

## Decisions

- Treat the target text as one logical word sequence and precompute paragraph
  breaks before typing begins.
- Keep completed input lines in scrollback and redraw only the active line.
- Count correction time in word timing; target-WPM timing overrides the default
  per-rune threshold.
- Keep the MVP single-user and local; defer adaptive courses and activity
  wrappers until after the release gate.

## Verification

- `make check` passed: formatting check, tests, and vet.
- `make build` passed.
- Interactive PTY sessions completed normal typing and interrupted sessions,
  including prompt advancement and aligned summaries.
- CLI configuration, completion, man-page generation, persistence, practice,
  and stats checks passed in the preceding implementation sessions.

## Known problems and next step

The remaining unchecked MVP items are PTY coverage as a committed automated
test and a final release-gate review/documentation pass. The next session
should inspect the current checklist before changing scope.

## Git state

- Branch: `main`
- HEAD before this handoff update: `f32f711 feat(stats): add recent session and hardest word reporting`
- The worktree was clean before this handoff update.
- This updated session record is uncommitted for the user to review and stage.
