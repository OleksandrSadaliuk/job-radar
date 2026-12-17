# JobRadar

Job search that comes to you. JobRadar searches open job platforms through their public APIs, scores every new job against your profile with Gemini, keeps everything in a local SQLite file, and runs quietly in the tray. Strong matches pop up as desktop alerts; a local web UI is there for triage.

One Go binary, no runtime, no installer, no cgo: `jobradar.exe` on Windows, `jobradar` on Linux.

## Status

Work in progress, built phase by phase. Plan: [agent/plan/PLAN.md](agent/plan/PLAN.md).

- Done: P0 foundation (types, ports, fakes, config), P1 storage (SQLite, migrations, YAML export and import), P2 sources (HTTP toolkit, registry, six adapters).
- Next: P3 scoring, P4 pipeline and scheduler, P5 web UI, P6 tray and alerts, P7 wiring and release.

The app is not runnable end to end until P7.

## How it works

```
 scheduler / tray / UI ──► pipeline run
                              │
      sources ──fetch──► dedupe ──► prefilter ──► Gemini score
                              │                       │
                              ▼                       ▼
                           SQLite  ◄──── scores, runs
                              │
             web UI (htmx) ◄──┴──► desktop alert
```

- Only plausible jobs reach Gemini: a rule-based prefilter runs first.
- A score is cached by job content, profile, model and prompt version, so a rerun never pays twice.
- Each source declares a minimum interval and attribution text; both are honoured.

## Sources

No scraping, no login walls, public JSON APIs only.

- Remotive, Himalayas, Jobicy, Arbeitnow: no key.
- Adzuna: free key, `ADZUNA_APP_ID` and `ADZUNA_APP_KEY`.
- Jooble: free key, `JOOBLE_API_KEY`.

A keyed source without its key is skipped with a readable reason. Adding a platform: [internal/source/README.md](internal/source/README.md).

## Configuration

Secrets come from the environment only, never from files:

- `GEMINI_API_KEY` for scoring
- `ADZUNA_APP_ID`, `ADZUNA_APP_KEY`, `JOOBLE_API_KEY` for the keyed sources
- `JOBRADAR_DATA` to override the data folder (default: the user config dir, `JobRadar`)

Profile, searches and settings live in SQLite and can be exported to and imported from YAML.

## Build and test

Requires Go 1.27.

```
CGO_ENABLED=0 go build ./...
go test ./...
go vet ./... && golangci-lint run
```

From P7 on, the binary builds with `CGO_ENABLED=0 go build -o jobradar.exe ./cmd/jobradar`.

Tests never touch the network; HTTP code runs against recorded fixtures.

## Layout

```
internal/domain        types and ports, imports nothing else from the repo
internal/config        paths, env secrets, logging
internal/store/sqlite  storage and migrations
internal/source        HTTP toolkit, registry, one adapter per platform
internal/score         prefilter and Gemini scorer        (P3)
internal/pipeline      one run and the scheduler          (P4)
internal/web           htmx UI from embed.FS              (P5)
internal/desktop       tray, alerts, autostart            (P6)
internal/app           wiring                             (P7)
```

## License

MIT, see [LICENSE](LICENSE). Job listings belong to their platforms; JobRadar links back and shows each source's attribution.
