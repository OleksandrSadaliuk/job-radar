---
name: gate
description: Review gate after a feature is committed. Pass K checks the logic against the Karpathy guidelines, pass P reviews with Ponytail at ultra. Each pass plans fixes, hands them to quick fixers by level, verifies, commits, and logs everything in dev-board/. Use when the user accepts the gate offer or asks for /gate.
---

Needs a clean working tree. If it is dirty, stop and ask.

## 0. Scope and baseline

- Range: from `Gated up to` in `dev-board/BOARD.md` to HEAD. No board: from the merge base with the default branch, or `HEAD~1` when on the default branch. The user may name a range.
- Run the build and tests once. If they already fail, stop and report: the gate does not fix failures it did not cause.
- Read the diff of the range, then the code it touches: callers, callees, tests. Use the language server for definitions and references instead of reading whole files.
- Create `dev-board/runs/<YYYY-MM-DD>-<feature-slug>.md` with its header line.

## 1. Pass K: logic, Karpathy guidelines

Load the karpathy-guidelines skill. Review the range for logic errors and missed edge cases, unstated assumptions, overbuilt code, changed lines that do not trace to the feature, and behaviour no test would catch breaking. Log each finding as one line, IDs K1, K2, and so on, each with a level. That list is the plan. Then fix it (section 3).

## 2. Pass P: Ponytail at ultra

Invoke the ponytail skill with `ultra`, then the ponytail-review skill on the same range, which now includes pass K's commit. Skip anything already logged in pass K. IDs P1, P2, and so on. Plan and fix the same way. Invoke ponytail with `full` when the pass is done.

## 3. Fixing a pass

- L0 goes to quick-fixer-l0, L1 to quick-fixer-l1. One subagent at a time. Batch findings in the same file into one brief.
- A brief is: IDs, file:line, the problem in one line, the fix in one line, the verify command.
- L2: fix it in the main session.
- L3 (design, security, concurrency, migrations): do not fix. Log it as open and raise it at the end.
- After the pass, run the build and tests. A fix that breaks them is reverted and logged as failed; the rest stay.
- Commit the pass with its run file: `gate(karpathy): K1 K2 K4` or `gate(ponytail): P1 P3`. Never push.
- No findings: log `none` and go on.

## 4. Close

- Write the pass commit hashes into the run file, update `dev-board/BOARD.md`, and commit both as `gate: log <slug>`.
- Reply in under 10 lines: found, fixed, failed and open per pass, the commits, the test result.

## Formats

Terse: one line per item, no prose, no tables, no logs.

`dev-board/runs/<date>-<slug>.md`:

```
# Gate 2026-12-17 refunds
Range a1b2c3d..e5f6a7b. Tests before 41 pass, after 43 pass.
## K (9f8e7d6)
- K1 L1 src/Refund.cs:42 zero amount accepted -> fixed (l1)
- K2 L3 src/Refund.cs:88 race on concurrent refunds -> open
## P (1a2b3c4)
- P1 L0 src/Money.cs:10 delete unused RoundTo -> fixed (l0)
- P2 L1 src/Api.cs:30 reuse existing Clock helper -> failed: broke OrderTests.Refund, reverted
```

`dev-board/BOARD.md`, under 40 lines, the file a new session reads:

```
# Dev board
Gated up to 1a2b3c4 (2026-12-17)
## Open
- K2 L3 src/Refund.cs:88 race on concurrent refunds (runs/2026-12-17-refunds.md)
## Done
- 2026-12-17 refunds: K 2 found 1 fixed 1 open, P 2 found 1 fixed 1 failed (runs/2026-12-17-refunds.md)
```

Keep the last 10 Done lines; the run files hold the rest. Remove an Open line once it is fixed.
