# Gate 2026-12-17 p2-gate-followup
Range 52badc4..1cfa777 (P2 re-gate with real karpathy and ponytail skills). Tests before 404 pass, after 409 pass.
## K (e0f9a11)
- K1 L1 internal/source/match.go:66 search location "Dublin, Ireland" drops a job located "Ireland" (only job-contains-search is checked) -> fixed (l1)
- K2 L1 internal/source/jobicy/jobicy.go:Search geo already filters server side, but Refine still drops jobs whose jobGeo is broader ("EMEA", "Europe") or differently worded -> fixed (l1)
## P (7c5957b)
- P1 L0 internal/source/registry.go:15 mutex guards a map only written from init and read after; registration is serial, delete mu -> fixed (l0)
