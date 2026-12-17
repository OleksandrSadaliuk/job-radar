# P2 Sources

Status: done 2026-12-17 d142114
Depends on: P0. Owns: `internal/source/**`.
Suggested agent: Sonnet, effort medium. Each adapter task can go to quick-fixer-l1 once T1 to T3 are done.

## Goal

A small HTTP toolkit and a registry, then one adapter per open platform. Adding a platform later means one new folder and one registry line.

## Uses

`domain.Source`, `domain.SourceInfo`, `domain.Job`, `domain.Search`, `domain.JobID`, `domain.ErrSourceUnavailable`, `domain.ErrMissingKey`, `config.Secret`.

## Tasks

- T1 `internal/source/httpx`: `Client` wrapping `*http.Client` with a 20 s timeout, `User-Agent: JobRadar/<version> (+https://github.com/OleksandrSadaliuk/job-radar)`, retry with backoff on 429 and 5xx (3 tries, honour `Retry-After`), and `GetJSON(ctx, url, out any)` and `PostJSON(ctx, url, body, out any)`. Errors after retries wrap `domain.ErrSourceUnavailable`. Check: tests with `httptest.Server`.
- T2 `internal/source/match.go`: `Match(s domain.Search, j domain.Job, now time.Time) bool` for platforms without server-side search: any keyword in title or tags or description, no exclude word in title, location or remote rule, max age. `Clean(html string) string`: HTML to plain text, collapse whitespace, cap at 20 000 runes. Check: table tests.
- T3 `internal/source/registry.go`: `type Factory func(c *httpx.Client) (domain.Source, error)`, `Register(name string, f Factory)`, `All(c *httpx.Client) ([]domain.Source, []error)`. A factory returns `domain.ErrMissingKey` when its keys are absent; `All` skips it and reports why. Each adapter registers itself in its package `init`; P7 imports them for side effects. Check: tests.
- T4 to T10, one adapter each, in `internal/source/<name>/`: `remotive`, `himalayas`, `jobicy`, `themuse`, `arbeitnow`, `adzuna`, `jooble`. For each:
  - Read the platform's API docs and record one real response to `testdata/<case>.json` by hand, with personal data removed. Mark the endpoint and field mapping [VERIFY]d in the adapter task's log line.
  - Map every field to `domain.Job`; `ExternalID` from the platform id, `PostedAt` in UTC, description through `Clean`, `Remote` from the platform flag or location text.
  - Use server-side search parameters where the platform has them, else fetch and filter with `Match`.
  - Fill `SourceInfo`: homepage, key env names, `MinInterval` (remotive 6 h for its 4-a-day request, others 1 h unless the docs say otherwise), attribution text the UI must show.
  - Tests against the fixture through `httptest.Server`: mapping, paging stop, empty result, malformed JSON, 429 then success.
- T11 `internal/source/README.md`: how to add a platform, in the steps above, short. P7 moves it to `docs/adding-a-source.md`.

## Acceptance

- `go test ./internal/source/...` green with no network.
- Each adapter's mapped jobs have non-empty ID, Source, URL, Title, and a parsable PostedAt or the zero time.
- Removing the Adzuna or Jooble keys disables only those adapters, with a readable reason.

## Out of scope

Company board adapters (Greenhouse, Lever, Ashby, Recruitee, SmartRecruiters), scraping, deduplication across sources (the store does it), scheduling.

## Notes for the agent

- Respect the platforms: never call faster than `MinInterval`, always keep the job URL so the UI links back, and keep the attribution text.
- Never put a real API key in code, tests or fixtures. Keys come from `config.Secret` only.
- A platform whose API has changed or vanished: log it blocked with what you saw, move on to the next adapter.
- Implementation design: agent/plan/phases/P2-sources-design.md. Read it before T1.

## Contract requests

None.

## Log
- 2026-12-17 T1 done 106b319: httpx client, 12 tests pass, [VERIFY] ok
- 2026-12-17 T2 done 3d857a5: match, clean, text, jsonx, 84 tests pass, [VERIFY] ok
- 2026-12-17 T3 done f00428d: registry and sourcetest, 7 tests pass, [VERIFY] ok
- 2026-12-17 T4 done a987994: remotive adapter, 11 tests pass, [VERIFY] ok
- 2026-12-17 T5 done 20f1033: himalayas adapter, 11 tests pass, [VERIFY] changed (salaryPeriod field, no offset on browse feed)
- 2026-12-17 T6 done c275b7c: jobicy adapter, 11 tests pass, [VERIFY] changed (unified /api/jobs endpoint, salaryMin/Max/Period fields, RFC 3339 pubDate)
- 2026-12-17 T7 blocked: themuse /api/public/jobs answers 404 and the v2 docs page is gone, see design T7
- 2026-12-17 T7 dropped: user decision, review after P7, see PLAN.md D12
- 2026-12-17 T8 done 596a920: arbeitnow adapter, 10 tests pass, [VERIFY] ok
- 2026-12-17 T9 done 62fc68d: adzuna adapter, 15 tests pass, fixture from docs, [VERIFY] pending (no live key)
- 2026-12-17 T10 done 68ecce8: jooble adapter, 15 tests pass, fixture from docs, [VERIFY] pending (no live key)
- 2026-12-17 T11 done d142114: readme and sources_test, 2 tests pass, [VERIFY] ok
