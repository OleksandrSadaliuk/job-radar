# P7 Assembly and release

Status: in progress 2026-12-22
Depends on: P0 to P6 done. Owns: `internal/app/**`, `cmd/jobradar/**`, `docs/**`, `README.md`, `CONTRIBUTING.md`, `CHANGELOG.md`, `.goreleaser.yaml`, `winres/**`.
Suggested agent: Sonnet, effort medium; the planner reviews the README.

## Goal

Join the parts into one binary that starts in the tray with a double-click, and works as a CLI from a terminal.

## Uses

Everything public from P0 to P6. This is the only phase allowed to import concrete adapters.

## Tasks

- T1 `internal/app`: `Build(ctx, Options) (*App, error)` opens the store, builds sources from the registry (blank-imports every adapter), prefilter, Gemini scorer (or a disabled scorer that leaves jobs unscored, with a UI banner, when the key is missing), alerts, runner, scheduler, web server on `127.0.0.1` with port 7878 falling back to a free port, and the single-instance lock. The scorer is rebuilt when `Settings.Model` changes. `Close` shuts down in reverse order within 5 s. Check: build and close with fakes swapped in through Options.
- T2 `cmd/jobradar` subcommands, stdlib `flag` only: no args starts tray, server and scheduler and opens the UI on first start; `serve` does the same headless; `run` does one pass and prints the Run counts; `open` opens the running instance's UI; `export` and `import` YAML; `version`. Global flags `--data`, `--debug`. Check: tests on argument parsing.
- T3 Windows single exe: build with `-ldflags "-H windowsgui -s -w -X main.version=..."` so a double-click shows no console, and call `AttachConsole(ATTACH_PARENT_PROCESS)` at start so subcommands still print in a terminal [VERIFY on Windows 11]. Icon, version info and manifest through `github.com/tc-hib/go-winres`. Check: manual, logged.
- T4 First run: empty profile and no searches open a short setup page in the UI (profile basics, one search, Gemini key status with a link to get a key). Check: test that an empty store routes to setup.
- T5 `.goreleaser.yaml`: `windows/amd64`, `linux/amd64`, `linux/arm64`, cgo off, zip and tar.gz, checksums. Check: `goreleaser release --snapshot --clean` locally.
- T6 Docs: `README.md` (what it does, screenshot, install, keys and limits per source, the Gemini billing warning, privacy: what leaves the machine), `docs/architecture.md` (the PLAN diagram and the package rules), `docs/adding-a-source.md` (from P2), `CONTRIBUTING.md`, `CHANGELOG.md`. Check: every command in the README run once and logged.
- T7 End-to-end test behind a build tag `e2e`: real SQLite, fake sources and fake scorer, start the app, hit the UI, trigger a run, assert jobs appear. Check: `go test -tags e2e ./...`.

## Acceptance

- `CGO_ENABLED=0 go build -o jobradar.exe ./cmd/jobradar` gives one file that runs on a clean Windows 11 machine with no other install.
- Double-click: tray icon, browser opens on first start, alert after a run with a strong match.
- `jobradar run` in a terminal prints the run counts.

## Out of scope

New features. Anything found missing goes to a new phase in PLAN.md, not into P7.

## Notes for the agent

- Wiring only: if a part does not fit, the fix belongs to its phase, raised as a contract request.
- Live API calls happen here for the first time: run once by hand with real keys, record what happened in the log, then rely on fixtures again.

## Contract requests

- CR1 approved 2026-12-22 by the user: web gets `Deps.ScoringOff` (banner) and `GET/POST /setup`, with `/` routing to setup on an empty store. Done on `feature/p7-prereqs`.
- CR2 approved 2026-12-22 by the user: pipeline stops scoring on `domain.ErrMissingKey` with one run error. Done on `feature/p7-prereqs`.
- CR3 approved 2026-12-22 by the user: `internal/source/README.md` moves to `docs/adding-a-source.md`.

## Log
- 2026-12-22 prereqs done d7178cb, merged b34224c: CR1 to CR3, setup spec at agent/plan/specs/setup-view.md, tests pass
- 2026-12-22 T1 done 9526dda: internal/app Build, Start, Close, RunOnce, live scorer, tests pass
- 2026-12-22 T2 done d00e8ff: cmd/jobradar subcommands, console attach, parse and command tests pass
- 2026-12-22 T3 done a2de0a2: go-winres icon, version info, manifest; version info read back from the exe; double-click check left to the user
- 2026-12-22 T4 done d7178cb: setup routing and placeholder view; Stitch design swap deferred to BOARD
- 2026-12-22 T5 done 8e7f7a1: goreleaser v2.20.6 snapshot built windows zip, linux amd64 and arm64 tar.gz, checksums
- 2026-12-22 T6 done 270ee65: README, architecture, adding a source, contributing, changelog; README commands run: builds, tests, version, run (57 fetched live, scoring off), import, export, serve, second serve, open when not running
- 2026-12-22 T7 done 9ddcf38: e2e test, go test -tags e2e ./internal/app/ pass; linux test binaries pass under WSL
