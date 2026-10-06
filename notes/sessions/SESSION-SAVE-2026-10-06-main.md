# Session save — 2026-10-06 — main

## Goal

Finalize the post-MVP activity subcommands discussed after the MVP release.

## Completed work

- Added `type` as the canonical normal typing command while preserving the
  root shorthand and `run` compatibility aliases.
- Added `patterns` with the `magic` alias, plus `longest`, `workup`, and
  `keybr` activities.
- Reused the existing session engine, renderer, persistence, and threshold
  handling for all activities.
- Added activity metadata to saved sessions and `stats --activity` filtering.
- Added workup rank-band progression, keybr letter progression, retry behavior
  for failed thresholds, and clean interruption handling.
- Added focused activity tests and PTY coverage for the `type` subcommand.
- Updated `MVP.md`, shell completion, and generated man-page content.

## Decisions

- `patterns` is the public command name; `magic` remains a convenient alias.
- Activity names are stored in the existing session-selection metadata so old
  JSONL records remain readable.
- `type` is the canonical command, while bare `ttypist` remains the shortest
  normal-session invocation.

## Verification

- `make check` passed.
- `make build` passed.
- `make race` passed.
- `go test -run 'TestPTY' -v ./...` passed.
- `make completion-zsh` and `make man` passed.
- `git diff --check` passed.

## Git state

- Branch: `main`
- HEAD: `82cd6c3 feat: add typing activity subcommands`
- Worktree was clean before this session record was added.
- This session record is uncommitted for the user to review and stage.
