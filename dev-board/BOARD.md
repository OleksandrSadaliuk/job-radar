# Dev board
Gated up to 4c0849c (2026-12-22)
## Open
- K2 L3 internal/desktop/lock.go:44 double launch after a crash can start two instances; use an OS file lock (runs/2026-12-22-p6-desktop.md)
- CI: run `go test -race ./...` on linux; the P1 concurrency test never ran with -race (no gcc on the dev box)
- After P7: review dropped themuse (API 404, docs gone): new endpoint or a replacement source (PLAN.md D12)
- P2 adzuna and jooble fixtures from docs, live [VERIFY] pending until keys are set; with a key, check adzuna supports ie and make it the default (user wants Ireland, gb fallback)
- P3 gemini 429 body shape (QuotaFailure quotaId PerDay, RetryInfo retryDelay) is from memory, undocumented: confirm with a live key
- P3 thinkingLevel MINIMAL is rejected by models such as gemini-3.8-flash: handle if the model setting is changed
- P5 by hand: check keys and look in Edge and Firefox at 1280 and 390 px, and the o key
- P7 setup view: swap in the Stitch design when it is back (spec agent/plan/specs/setup-view.md)
- P7 by hand: double-click jobradar.exe on Windows 11 (no console, tray, browser on first start), one live run with real keys
- P7 `jobradar run` while the tray instance runs can score the same jobs twice: it does not take the lock
- P7 a model change rebuilds the Gemini scorer and resets its pacing state
- P7 sources that fail to build (missing key) are logged but not listed on the sources page
- P7 [VERIFY] Gemini key URL https://aistudio.google.com/apikey in internal/web/setup.go and README
- P7 README screenshot
- K5 L3 internal/app/app.go:125 Close closes the store while a run may still be finishing, leaving its run row unfinished (runs/2026-12-22-p7-assembly.md)
## Done
- 2026-12-22 p7-assembly: K 5 found 4 fixed 1 open, P 1 found 1 fixed, tests 519 pass (runs/2026-12-22-p7-assembly.md)
- 2026-12-22 p6-desktop: K 2 found 1 fixed 1 open, P 1 found 1 fixed, tests 510 pass (runs/2026-12-22-p6-desktop.md)
- 2026-12-22 backlog-prefiltered: K 1 found 1 fixed, P none, tests 491 pass (runs/2026-12-22-backlog-prefiltered.md)
- 2026-12-22 p5-web-ui: K 4 found 4 fixed, P 1 found 1 fixed (runs/2026-12-22-p5-web-ui.md)
- 2026-12-21 p4-pipeline: K 2 found 2 fixed, P 1 found 1 fixed, tests 478 pass (runs/2026-12-21-p4-pipeline.md)
- 2026-12-21 p3-scoring: K 2 found 2 fixed, P 2 found 2 fixed, tests 455 pass (runs/2026-12-21-p3-scoring.md)
- 2026-12-17 p2-gate-followup: P2 re-gate with real skills, K 2 found 2 fixed, P 1 found 1 fixed, tests 409 pass (runs/2026-12-17-p2-gate-followup.md)
- 2026-12-17 readme: docs only, K none, P none (runs/2026-12-17-readme.md)
- 2026-12-17 adopt-master-license: history only, K none, P none (runs/2026-12-17-adopt-master-license.md)
- 2026-12-17 drop-themuse: docs only, K none, P none (runs/2026-12-17-drop-themuse.md)
- 2026-12-17 adzuna-default-country: K none, P none, tests 404 pass (runs/2026-12-17-adzuna-default-country.md)
