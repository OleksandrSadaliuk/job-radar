# P1 Storage

Status: done 2026-12-17 ed3ff5b
Depends on: P0. Owns: `internal/store/sqlite/**`.
Suggested agent: Sonnet, effort medium.

## Goal

`domain.Store` on one SQLite file, cgo-free, with embedded forward-only migrations, passing the same contract tests as the fake.

## Uses

`domain.Store` and every sub-interface, `domain.DedupeKey`, `domain.DefaultSettings`, `storetest.Run`.

## Tasks

- T1 `Open(ctx, path string) (*Store, error)`: `modernc.org/sqlite` v1.64.0 [VERIFIED 2026-12-17 latest on proxy], WAL mode, `busy_timeout=5000`, `foreign_keys=on`, one writer connection and a small reader pool. `Close` closes both. Check: open and close in `t.TempDir()`.
- T2 Migrations: `migrations/0001_init.sql` and later files embedded with `embed.FS`, applied in order inside a transaction, version kept in `PRAGMA user_version`. A migration never edits an earlier file. Check: open twice, second open applies nothing.
- T3 Schema: `jobs` (id pk, source, external_id, dedupe_key indexed, url, title, company, location, remote, salary json, tags json, description, posted_at, fetched_at, state, state_at), `scores` (job_id fk, content_hash, profile_hash, model, prompt_version, value, verdict, reasons json, matched json, missing json, tokens_in, tokens_out, scored_at; unique on the four key columns plus job_id), `searches`, `profile` (single row, json), `settings` (single row, json), `runs` (errors json), `source_runs` (source pk, last_at). Times as RFC 3339 UTC text. Check: migration test.
- T4 JobStore: `UpsertJobs` in one transaction; a job is fresh when neither its ID nor its DedupeKey exists. `ListJobs` joins the latest score per job and applies filter, sort, limit and offset in SQL. Check: `storetest` job cases.
- T5 ScoreStore, SearchStore, ProfileStore, SettingsStore, RunStore. `CachedScore` matches on the four ScoreKey fields regardless of job, so a cross-posted job reuses a score. `ScoresSince` excludes `PrefilterModel` scores. Check: `storetest` remaining cases.
- T6 `store_test.go` calls `storetest.Run(t, func(t *testing.T) domain.Store { ... t.TempDir() ... })`. Add a concurrency test: 8 goroutines upserting and listing for 2 seconds with `-race` where the platform supports it. Check: `go test ./internal/store/...`.
- T7 `Export(ctx, w io.Writer) error` and `Import(ctx, r io.Reader) error` for profile, searches and settings as YAML (`gopkg.in/yaml.v3`). Jobs and scores are not exported. Check: round-trip test.

## Acceptance

- `storetest.Run` green against SQLite.
- `go build` with `CGO_ENABLED=0` works on Windows and Linux.
- A 10 000-job database lists the first page sorted by score in under 50 ms on a laptop (benchmark, not a test gate).

## Out of scope

Pipeline logic, any HTTP, schema for features not in the contract.

## Notes for the agent

- Keep SQL in the package as constants or embedded files; no ORM, no query builder.
- JSON columns are for lists only; everything filtered or sorted on is a real column.
- If `storetest` and SQLite disagree, the contract wins: fix the store, or raise a contract request if the test itself is wrong.

## Contract requests

None.

## Log
- 2026-12-17 T1 done ac8ba91: Open with WAL writer and read-only pool of 4, pragmas checked, 2 tests pass
- 2026-12-17 T2 done 0661505: embedded migrations in user_version, second open applies nothing, 4 tests pass
- 2026-12-17 T3 done d24fdb0: schema with latest_scores for sort by score, columns and constraints tests pass
- 2026-12-17 T4 done b5e0266: job store, storetest job cases pass
- 2026-12-17 T5 done d1543b3: score, search, profile, settings, run stores, storetest all 32 cases pass
- 2026-12-17 T6 done f1c5084: contract and 8-goroutine concurrency test pass, -race not run (no gcc here)
- 2026-12-17 T7 done 382f713: yaml export and import, round trip and partial import tests pass
- 2026-12-17 acceptance ed3ff5b: cgo-off builds for windows and linux, 10k jobs first page by score 22.6 ms
