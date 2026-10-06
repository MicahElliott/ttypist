# Session save — 2026-10-06 — main

## Goal

Finalize the post-MVP activity subcommands and polish their CLI behavior.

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
- Added toilet-style activity banners, including the zyping `patterns` and
  `work-up` branding, with CRLF-safe terminal output.
- Removed duplicated activity help options while preserving activity-specific
  defaults.
- Added repeatable and comma-separated `--exclude` dictionary filtering with
  `TTYP_EXCLUDE` and JSON/YAML/TOML config support. Explicit positional and
  `--input` words remain unchanged, and exclusions are persisted in session
  metadata.
- Updated `MVP.md`, shell completion, and generated man-page content.

## Decisions

- `patterns` is the public command name; `magic` remains a convenient alias.
- Activity names are stored in the existing session-selection metadata so old
  JSONL records remain readable.
- `type` is the canonical command, while bare `ttypist` remains the shortest
  normal-session invocation.
- `exclude` is the public term and accepts repeated or comma-separated words;
  filtering occurs before dictionary sampling.

## Verification

- `make check` passed.
- `make build` passed.
- The focused PTY completion test passed for the `type` subcommand.
- `git diff --check` passed.

## Git state

- Branch: `main`
- HEAD: `4d0929e feat(cli): add branded activity banners`
- The exclusion implementation is staged across `MVP.md`, `activities.go`,
  `activities_test.go`, `cli.go`, `cli_test.go`, `dictionary.go`,
  `dictionary_test.go`, `persistence.go`, and `persistence_test.go`.
- This session record is modified but unstaged for the user to review.
