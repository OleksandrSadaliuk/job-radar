# Gate 2026-12-17 p2-gate-followup
Range 52badc4..1cfa777 (P2 re-gate with real karpathy and ponytail skills). Tests before 404 pass.
## K
- K1 L1 internal/source/match.go:66 search location "Dublin, Ireland" drops a job located "Ireland" (only job-contains-search is checked) -> fixed (l1)
- K2 L1 internal/source/jobicy/jobicy.go:Search geo already filters server side, but Refine still drops jobs whose jobGeo is broader ("EMEA", "Europe") or differently worded -> fixed (l1)
