# JobRadar plan

One Go binary that searches open job platforms through their public APIs, scores every new job against your profile with Gemini, keeps everything in SQLite, and runs in the background with a tray icon, desktop alerts and a local web UI. Strong matches come to you; the UI is for triage, not for checking.

## Goals

- Search open platforms by keyword, location and remote through public APIs. No scraping, no email parsing, no login walls.
- Score each new job 0 to 100 against one profile with Gemini, with reasons, matched skills and an honest list of what is missing.
- One file: `jobradar.exe` on Windows, `jobradar` on Linux. No runtime, no installer, no cgo.
- Background by default: scheduled runs, tray icon, a desktop alert for strong matches, a fast keyboard-first UI.

Not in v1: applying, CV writing, scraping LinkedIn, Indeed or Glassdoor, multiple users, cloud hosting, mobile.

## Architecture

Ports and adapters. `internal/domain` holds the types and the ports (interfaces) and imports nothing else from the repo. Every other package depends on `domain` only. `internal/app` is the single composition root that wires concrete adapters together.

```
 scheduler / tray / UI ──► Runner (pipeline)
                              │
      Sources ──fetch──► dedupe ──► Filter ──► Scorer (Gemini)
                              │                    │
                              ▼                    ▼
                           Store (SQLite) ◄── scores, runs
                              │
             web UI (htmx) ◄──┴──► Notifier (desktop alert)
```

## Repo layout

```
cmd/jobradar/            entry point, CLI parsing only
internal/domain/         types, ports, errors          (P0)
internal/domain/fake/    in-memory fakes of every port (P0)
internal/domain/storetest/  contract tests any Store must pass (P0)
internal/config/         paths, env secrets, logging   (P0)
internal/store/sqlite/   Store on SQLite, migrations   (P1)
internal/source/         HTTP toolkit, registry, local match (P2)
internal/source/<name>/  one adapter per platform      (P2)
internal/score/          prefilter, Gemini scorer      (P3)
internal/pipeline/       one run, scheduler            (P4)
internal/web/            handlers, templates, static   (P5)
internal/desktop/        tray, alerts, autostart, lock (P6)
internal/app/            wiring, subcommands           (P7)
docs/                    architecture, adding a source (P7)
agent/plan/              this plan and the phase logs
```

## Phase index

Status values: todo, in progress, done, blocked. Keep each line in step with the phase file.

- P0 Foundation: skeleton, contracts, fakes, config, CI. Depends on nothing. Status: done 2026-12-17 9669623
- P1 Storage: SQLite store and migrations. Depends on P0. Status: done 2026-12-17 ed3ff5b
- P2 Sources: HTTP toolkit, registry, six adapters (themuse dropped, D12). Depends on P0. Status: done 2026-12-17 d142114
- P3 Scoring: prefilter, Gemini scorer, cache key, pacing. Depends on P0. Status: done 2026-12-21 e361d53
- P4 Pipeline: one run and the scheduler. Depends on P0. Status: done 2026-12-21 edc269f
- P5 Web UI: embedded htmx dashboard. Depends on P0. Status: done 2026-12-22 ff883d9
- P6 Desktop: tray, alerts, autostart, single instance. Depends on P0. Status: done 2026-12-22 36a74e5
- P7 Assembly and release: wiring, CLI, one exe, packaging, docs. Depends on P0 to P6. Status: in progress 2026-12-22

P0 goes first. P1 to P6 can run in any order or in parallel: each owns its own paths and tests only against the fakes from P0. P7 joins them.

## Rules for every phase

- Read this file and your phase file only. Touch only the paths your phase owns.
- The contracts in `internal/domain` are frozen after P0. A phase that needs a change writes it under Contract requests in its phase file and stops that task. Only the planner changes contracts.
- Standard library first. Add a dependency only where the phase file names it.
- No network in tests. HTTP code is tested against recorded fixtures in `testdata/`.
- No comments in code. Names carry the meaning.
- Before logging a task done: `go vet ./...`, `golangci-lint run`, `go test ./...` all green.
- Commit per task: `P2: remotive adapter`. Never push.
- Facts marked [VERIFY] are checked against the live source or docs before the code that relies on them is merged.

## Logging

Each phase file ends with a Log. One line per finished task, nothing else:

```
- 2026-12-18 T3 done 1a2b3c4: remotive adapter, 7 tests pass
- 2026-12-18 T4 blocked: himalayas search needs a key now, see Contract requests
```

Update the phase Status line when it starts (`in progress 2026-12-18`) and ends (`done 2026-12-19 9f8e7d6`), and the matching line in the Phase index. No prose, no pasted output.

## Decisions

- D1 Go 1.27 with `CGO_ENABLED=0`: one static binary on Windows and Linux.
- D2 SQLite through `modernc.org/sqlite`, pure Go. [VERIFY current version]
- D3 UI is stdlib `net/http`, `html/template` and htmx served from `embed.FS`, opened in the default browser. No Node build. Rejected Wails and Fyne: cgo or a WebView dependency for no user-visible gain.
- D4 Tray `fyne.io/systray`, alerts `github.com/gen2brain/beeep`. [VERIFY both build with cgo off on Windows and Linux]
- D5 Gemini over raw REST (`generateContent` with a response schema), not an SDK: one endpoint, fewer dependencies, easy to fake.
- D6 Ports live in one `domain` package rather than beside each consumer, so phases can be built in parallel against a fixed contract.
- D7 SQLite is the single source of truth for profile, searches, settings and job states. YAML only for export and import. Secrets only from the environment.
- D8 Scheduler is an in-process ticker with jitter. No cron library.
- D9 A rule-based prefilter runs before Gemini, so only plausible jobs cost a call.
- D10 Score cache key is job content hash, profile hash, model and prompt version. A rerun never pays twice for the same question.
- D11 Each source declares a minimum interval and attribution text; the pipeline honours the interval and the UI shows the attribution.
- D12 themuse dropped from v1 on 17 Dec 2026: `/api/public/jobs` returns 404 and the developer docs are gone. Review after P7: a new endpoint, or a replacement source.

## Sources for v1

Search-capable, public JSON, checked by a third party on 29 Oct 2026. Every endpoint and payload is [VERIFY] at build time and recorded as a fixture.

- remotive: no key, `?search=`, asks for at most 4 calls a day and a link back. 24 h delay on the free feed.
- himalayas: no key for 20 results a call, search endpoint `/jobs/api/search`, free key for more.
- jobicy: no key, tag and geo filters, last 7 days only.
- arbeitnow: no key, paginated feed, matched locally.
- adzuna: free key (`ADZUNA_APP_ID`, `ADZUNA_APP_KEY`), keyword and location search, 250 calls a day.
- jooble: free key (`JOOBLE_API_KEY`), POST keyword and location search.

Dropped, review after P7: themuse (no key, category and location filters). Its public API answered 404 and its docs page was gone on 17 Dec 2026, see D12.

Later, same interface: company boards on Greenhouse, Lever, Ashby, Recruitee and SmartRecruiters (endpoints proven in the career-agent repo), HN Who is hiring via Algolia.

## Open questions

- Q1 "So I don't have to jump into the app each time" is read as: it runs in the background and pushes alerts, and the UI is for triage. Confirm.
- Q2 Module path `github.com/OleksandrSadaliuk/job-radar`. Confirm.
- Q3 Gemini model and limits at build time. The career agent used `gemini-3.1-flash-lite` with thinking minimal and observed 15 requests a minute; daily cap about 1000 [VERIFY]; the quota day resets at midnight Pacific. Attaching billing to the key's Cloud project removes the free tier silently.
