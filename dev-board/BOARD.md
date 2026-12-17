# Dev board
Gated up to 586cd22 (2026-12-17)
## Open
- CI: run `go test -race ./...` on linux; the P1 concurrency test never ran with -race (no gcc on the dev box)
- P2 T7 themuse blocked: /api/public/jobs answers 404, docs gone; replace or drop the source
- P2 adzuna and jooble fixtures from docs, live [VERIFY] pending until keys are set
- P2 O1 adzuna default country is gb when a search names no country; confirm with the user
## Done
- 2026-12-17 p2-sources: K 2 found 2 fixed, P 1 found 1 fixed, tests 403 pass (runs/2026-12-17-p2-sources.md)
- 2026-12-17 p1-storage: K 2 found 2 fixed, P 2 found 2 fixed, tests 218 pass (runs/2026-12-17-p1-storage.md)
- 2026-12-17 p0-foundation: K 5 found 5 fixed, P 5 found 3 fixed 2 skipped, tests 150 pass (runs/2026-12-17-p0-foundation.md)
