# Architecture

JobRadar is one Go binary built as ports and adapters. `internal/domain` holds the types and the ports (Source, Scorer, Filter, Store, Notifier, Runner, Clock) and imports nothing else from the repo. Every other package depends on domain, and only `internal/app` joins concrete adapters together.

## Packages

- `cmd/jobradar`: flags and subcommands, the blank imports that register the sources, Windows resources and console attach.
- `internal/app`: the composition root. `Build` takes the single-instance lock, opens SQLite, builds sources, scorer, notifier, pipeline, scheduler and web server, and publishes the login URL into the lock file. `RunOnce` and `OpenStore` serve the CLI.
- `internal/domain`: types and ports. `domain/fake` has in-memory fakes, `domain/storetest` the contract tests every Store must pass.
- `internal/config`: data dir, env secrets (read, and saved as user environment variables), the rotating log file.
- `internal/store/sqlite`: storage on modernc SQLite (no cgo), migrations, YAML export and import.
- `internal/source`: the registry, shared helpers, `httpx` (retries, host-only errors) and one folder per platform.
- `internal/score/prefilter`: rule-based filter before any paid call. `internal/score/gemini`: the Gemini scorer with pacing and quota handling.
- `internal/pipeline`: one run (fetch, dedupe, filter, score, store, notify) and the scheduler.
- `internal/web`: htmx UI from `embed.FS`, token login, CSRF and same-origin checks.
- `internal/desktop`: tray, desktop alerts, autostart, single-instance lock, browser opening.

## A run

1. Each enabled search goes to each source it names (all when it names none), respecting each source's minimum interval.
2. Jobs are deduped by normalized company and title, and upserted.
3. New jobs pass the prefilter (avoid and exclude words, avoided companies, must-haves, location, age).
4. Survivors are scored by Gemini, within per-run and per-day caps. A score is cached by job content, profile, model and prompt version.
5. Scores at or above the alert threshold become desktop alerts.
6. The run and its errors are stored and shown on the runs page.

A missing Gemini key disables scoring: the run records one error, jobs are still stored, and the UI shows a banner. Saving a key in the UI rebuilds the scorer and the source list in place.

## Startup

`jobradar` with no command acquires the lock in the data dir. If another live instance holds it, the new process opens that instance's URL and exits. Otherwise it serves the UI on `127.0.0.1:7878` (or a free port), starts the scheduler and the tray, and on the first start opens the setup page.
