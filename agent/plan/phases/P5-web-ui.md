# P5 Web UI

Status: todo
Depends on: P0. Owns: `internal/web/**`.
Suggested agent: Sonnet, effort medium. Use the gate's Ponytail pass hard on this phase: UI code bloats fastest.

## Goal

A local, keyboard-first dashboard served from the binary: triage new matches in seconds, edit searches, profile and settings, and see runs and sources, with a sharp dark look.

## Uses

`domain.Store`, `domain.Runner`, `domain.SourceInfo`, `domain.JobView`, `domain.JobFilter`, `fake.Store` and `fake.Runner` in tests.

## Tasks

- T1 `Server` with `New(Deps{Store, Runner, Sources []domain.SourceInfo, Log, Version}) *Server` and `Handler() http.Handler`. Stdlib `ServeMux` with method patterns. Templates and static files from `embed.FS`. htmx vendored into `static/` with its licence [VERIFY current 2.x version]. Check: handler tests with `httptest`.
- T2 Security for a localhost app: listen on `127.0.0.1` only (P7 picks the port); reject requests whose `Host` is not `127.0.0.1:<port>` or `localhost:<port>` (DNS rebinding); a random per-launch token passed once in the URL sets a `SameSite=Strict`, `HttpOnly` cookie, and every request without the cookie gets 403. Check: tests for each rule.
- T3 Inbox `/`: new and seen jobs, sorted by score, unscored last. Each row: score badge coloured by verdict, title, company, location and remote, source, age. Filters: text, min score, source, state. Paging by 50. Check: render test with fake data.
- T4 Job panel `/jobs/{id}`: description, reasons, matched and missing as chips, salary, link out with the source attribution, state buttons. Opening it marks the job seen. Check: test.
- T5 Keyboard: `j` and `k` move, `Enter` opens, `o` opens the original posting, `s` save, `a` applied, `h` hide, `u` undo last state change, `r` run now, `/` focus filter, `?` shortcut help. Small vanilla JS file, no framework beyond htmx. Check: state endpoints tested; keys checked by hand and logged.
- T6 Pages: Saved and Applied lists, Filtered (jobs the prefilter dropped, with the reason, and a button to send one back to the inbox), Searches (list, add, edit, delete, enable), Profile form, Settings form (interval, alert threshold, budgets, model), Runs (last 50 with counts and errors), Sources (name, last call, attribution, disabled reason). Check: form round-trip tests.
- T7 Look: dark by default with a light theme from `prefers-color-scheme`; near-black background, one acid accent colour, sharp corners, a monospace face for numbers and scores, dense rows, visible focus ring, no layout shift on htmx swaps. One CSS file under 400 lines, CSS variables for every colour. Check: by hand on Windows in Edge and Firefox at 1280 px and 390 px wide, logged.
- T8 Header status: next scheduled run, run-in-progress indicator polled with htmx every 5 s only while a run is going, `Run now` button. Check: test.

## Acceptance

- `go test ./internal/web/...` green.
- Every page works with JavaScript off except keyboard shortcuts and live status.
- A request from another origin or host header is refused.

## Out of scope

Opening the browser, tray, notifications, choosing the port, any SPA framework or CSS build step.

## Notes for the agent

- Server-rendered HTML first; htmx only to swap fragments. If a page needs custom JS beyond the keyboard file, stop and raise it.
- Show the source attribution next to every outbound link; some platforms require it.

## Contract requests

None.

## Log
