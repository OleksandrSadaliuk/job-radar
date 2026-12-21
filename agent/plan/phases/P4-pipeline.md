# P4 Pipeline

Status: done 2026-12-21 edc269f
Depends on: P0. Owns: `internal/pipeline/**`.
Suggested agent: Sonnet, effort medium.

## Goal

One run that turns enabled searches into stored, scored jobs and one alert, plus a scheduler. Built and tested entirely against the fakes.

## Uses

`domain.Runner`, `domain.Store`, `domain.Source`, `domain.Filter`, `domain.Scorer`, `domain.Notifier`, `domain.Clock`, `domain.Settings`, `domain.ErrQuotaExhausted`.

## Tasks

- T1 `Runner` struct with `Deps{Store, Sources, Filter, Scorer, Notifier, Clock, Log}`; `New(d Deps) *Runner`. Implements `domain.Runner`. `RunNow` returns at once with an error if a run is already going (`Running()` true). Each run reads settings, profile and enabled searches from the store at its start; with no profile it fetches and stores but scores nothing. Check: concurrent `RunNow` test, no-profile test.
- T2 Fetch: for each enabled search, each source in `Search.Sources` (all when empty) not called within its `MinInterval` (`LastSourceRun`). Sources run concurrently, at most 4 at a time, each with a 60 s timeout. A failing source adds to `Run.Errors` and the run goes on. `MarkSourceRun` after each success. Check: fake sources, one failing, one too recent.
- T3 Store and filter: `UpsertJobs` returns the fresh jobs; each fresh job goes through `Filter.Keep` with the search that found it; a dropped job is counted, gets `StateFiltered` and a prefilter Score carrying the reason (P0 semantics). Check: counts in `Run`, reason stored.
- T4 Score: survivors sorted newest first; for each, `CachedScore` first, else `Scorer.Score` and `SaveScore`, until `MaxScoresPerRun` or the day's budget (`ScoresSince` local midnight against `MaxScoresPerDay`) runs out. `ErrQuotaExhausted` stops scoring for this run without failing it; the rest stay unscored and are picked up next run. Check: cache hit test, budget test, quota test.
- T5 Notify: jobs scored in this run at or above `AlertMinScore` go to `Notifier.Notify` once, highest first, at most 5. `Run.Alerted` counts them. Check: fake notifier records exactly one call.
- T6 Finish: `StartRun` at the beginning, `FinishRun` with counts and errors at the end, also when the context is cancelled. Check: cancel mid-run test.
- T7 `Scheduler`: `Start(ctx, r domain.Runner, settings func() domain.Settings)` running every `Interval` plus up to 10% jitter, first run 1 minute after start, `Pause()` and `Resume()`, `NextAt() time.Time`. Re-reads settings each tick, so a UI change applies without restart. Check: tests with `fake.Clock` and a short interval.

## Acceptance

- `go test ./internal/pipeline/... -race` green where race is supported.
- A run with 3 sources, 40 jobs, 10 fresh, 4 kept, 1 cached and an alert threshold met performs exactly 3 scorer calls and 1 notification.

## Out of scope

Concrete sources, SQL, HTTP, UI, tray.

## Notes for the agent

- The runner must never spend more than the budget, whatever the inputs; test the edges.
- Log one structured line per run with all counts; no per-job logging above debug.

## Contract requests

None.

## Log

- 2026-12-21 T1 done 0038ade: Runner, ErrRunning on concurrent RunNow, no-profile run stores only, tests pass
- 2026-12-21 T2 done 0038ade: fetch with MinInterval, 4 parallel, 60 s timeout, failing and recent sources, tests pass
- 2026-12-21 T3 done 0038ade: upsert, filter, prefilter score with reason, backlog of unscored new jobs deduped, tests pass
- 2026-12-21 T4 done 0038ade: newest first, cache, run and day budget, quota stop, tests pass
- 2026-12-21 T5 done 0038ade: one notification, top 5 at or above threshold, tests pass
- 2026-12-21 T6 done 0038ade: FinishRun after cancel, tests pass
- 2026-12-21 T7 done edc269f: Scheduler with Pause, Resume, Paused, NextAt, tests pass
