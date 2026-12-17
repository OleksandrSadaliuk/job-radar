# JobRadar

One Go binary: searches open job APIs, scores jobs against a profile with Gemini, stores them in SQLite, runs in the tray with alerts and a local htmx UI. Plan and progress: agent/plan/PLAN.md, phases in agent/plan/phases/.

## Commands (available after P0)

- Build: `CGO_ENABLED=0 go build -o jobradar.exe ./cmd/jobradar`
- Test: `go test ./...`
- Lint: `go vet ./...` then `golangci-lint run`
- Run: `go run ./cmd/jobradar` (tray, UI, scheduler), `go run ./cmd/jobradar run` (one pass)

## Architecture

- internal/domain: types and ports, imports nothing from the repo. domain/fake: in-memory fakes. domain/storetest: contract tests for any Store.
- internal/source/<name>: one adapter per platform, self-registered in internal/source/registry.go.
- internal/score: prefilter and Gemini scorer. internal/store/sqlite: storage and migrations.
- internal/pipeline: one run (fetch, dedupe, filter, score, store, notify) and the scheduler.
- internal/web: htmx UI from embed.FS. internal/desktop: tray, alerts, autostart, single instance.
- internal/app is the only package that wires concrete adapters. Everything else depends on domain only.

## Secrets

GEMINI_API_KEY, ADZUNA_APP_ID, ADZUNA_APP_KEY, JOOBLE_API_KEY come from the environment only. Never in code, tests, fixtures or logs.

# Compact instructions

Keep: current phase and task, files changed, failing test names, contract requests, [VERIFY] results.
Drop: fixture contents, API payload dumps, template markup.
