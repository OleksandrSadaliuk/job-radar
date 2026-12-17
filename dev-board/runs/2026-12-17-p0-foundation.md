# Gate 2026-12-17 p0-foundation
Range 18a5da9..b4c7e42. Tests before 144 pass, after K 151 pass.
## K
- K1 L1 internal/domain/ids.go:16 empty company makes DedupeKey collide across unrelated jobs, second never scored -> fixed (l1)
- K2 L1 internal/config/logger.go:89 failed rotate leaves the file closed, all later log writes fail -> fixed (l1)
- K3 L0 internal/domain/fake/scorer.go:83 ScoredAt zero without Clock, ScoresSince never counts fake scores -> fixed (l1, batched)
- K4 L1 internal/domain/fake/scorer.go:89 verdict cut-offs 70/40 differ from P3's 80/50, rule in two places -> fixed (l1): domain.VerdictFor
- K5 L1 internal/domain/fake/store.go:285 FinishRun overwrites stored StartedAt and Trigger with the caller's zero values -> fixed (l1)
