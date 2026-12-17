# Gate 2026-12-17 p0-foundation
Range 18a5da9..b4c7e42. Tests before 144 pass, after K 151 pass, after P 150 pass (rotation test merged).
## K (fa7c456)
- K1 L1 internal/domain/ids.go:16 empty company makes DedupeKey collide across unrelated jobs, second never scored -> fixed (l1)
- K2 L1 internal/config/logger.go:89 failed rotate leaves the file closed, all later log writes fail -> fixed (l1)
- K3 L0 internal/domain/fake/scorer.go:83 ScoredAt zero without Clock, ScoresSince never counts fake scores -> fixed (l1, batched)
- K4 L1 internal/domain/fake/scorer.go:89 verdict cut-offs 70/40 differ from P3's 80/50, rule in two places -> fixed (l1): domain.VerdictFor
- K5 L1 internal/domain/fake/store.go:285 FinishRun overwrites stored StartedAt and Trigger with the caller's zero values -> fixed (l1)
## P (49b3585)
- P1 L1 internal/config/logger.go:44 rotating writer keeps N backups with a rename loop; one backup is enough for a desktop log -> fixed (l1), -20 lines
- P2 L0 internal/domain/ids.go:44 sortedCopy is slices.Sorted(slices.Values(in)) -> skipped: nil slice would hash as null, changing Profile.Hash
- P3 L0 internal/config/config.go:29 Secret is two lines: v := os.Getenv(name); return v, v != "" -> fixed (l1, batched)
- P4 L0 .github/workflows/ci.yml:21 separate go vet step repeats golangci-lint's govet -> fixed (l1, batched)
- P5 L0 internal/domain/fake/fake_test.go tests of trivial fakes (Clock, Notifier, Runner) -> skipped: tests, low value either way
