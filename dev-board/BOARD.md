# Dev board
Gated up to dd44763 (2026-12-22)
## Open
- CI: run `go test -race ./...` on linux; the P1 concurrency test never ran with -race (no gcc on the dev box)
- After P7: review dropped themuse (API 404, docs gone): new endpoint or a replacement source (PLAN.md D12)
- P2 adzuna and jooble fixtures from docs, live [VERIFY] pending until keys are set; with a key, check adzuna supports ie and make it the default (user wants Ireland, gb fallback)
- P3 gemini 429 body shape (QuotaFailure quotaId PerDay, RetryInfo retryDelay) is from memory, undocumented: confirm with a live key
- P3 thinkingLevel MINIMAL is rejected by models such as gemini-3.8-flash: handle if the model setting is changed
- P4 follow-up: a job sent back from Filtered keeps its prefilter score, so the backlog (v.Score != nil) never sends it to Gemini; treat PrefilterModel scores as unscored
- P7: pass scheduler.NextAt as web.Deps.NextRun and open the browser at Server.LoginURL(listener addr)
- P5 by hand: check keys and look in Edge and Firefox at 1280 and 390 px, and the o key
- P7: blank-import time/tzdata in cmd/jobradar so America/Los_Angeles loads on Windows without Go (score falls back to fixed UTC-8)
## Done
- 2026-12-22 p5-web-ui: K 4 found 4 fixed, P 1 found 1 fixed (runs/2026-12-22-p5-web-ui.md)
- 2026-12-21 p4-pipeline: K 2 found 2 fixed, P 1 found 1 fixed, tests 478 pass (runs/2026-12-21-p4-pipeline.md)
- 2026-12-21 p3-scoring: K 2 found 2 fixed, P 2 found 2 fixed, tests 455 pass (runs/2026-12-21-p3-scoring.md)
- 2026-12-17 p2-gate-followup: P2 re-gate with real skills, K 2 found 2 fixed, P 1 found 1 fixed, tests 409 pass (runs/2026-12-17-p2-gate-followup.md)
- 2026-12-17 readme: docs only, K none, P none (runs/2026-12-17-readme.md)
- 2026-12-17 adopt-master-license: history only, K none, P none (runs/2026-12-17-adopt-master-license.md)
- 2026-12-17 drop-themuse: docs only, K none, P none (runs/2026-12-17-drop-themuse.md)
- 2026-12-17 adzuna-default-country: K none, P none, tests 404 pass (runs/2026-12-17-adzuna-default-country.md)
- 2026-12-17 p2-sources: K 2 found 2 fixed, P 1 found 1 fixed, tests 403 pass (runs/2026-12-17-p2-sources.md)
- 2026-12-17 p1-storage: K 2 found 2 fixed, P 2 found 2 fixed, tests 218 pass (runs/2026-12-17-p1-storage.md)
