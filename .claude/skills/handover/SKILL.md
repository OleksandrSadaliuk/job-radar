---
name: handover
description: Write a short brief to .claude/handover.md so a fresh session can continue this work. Use when the user asks for a handover or a brief, before they step away from a long session, or when the session guard suggests a new session.
---

Write `.claude/handover.md`, replacing any earlier version. Under 40 lines, facts only, no logs or exploration output.

Sections, in this order:

1. **Goal**: the task in one or two sentences, and what done looks like.
2. **State**: what is finished, with file paths and commit hashes. Branch name if not the default.
3. **Decisions**: each with a one-line reason, including approaches rejected and why.
4. **Next**: the very next step, then the open TODOs in order.
5. **Verify**: the exact build and test commands, and the last known result (for example "41 passing, 1 failing: OrderTests.Refund").
6. **Gotchas**: anything that cost time and would cost it again.

Then reply with one line: the brief is written, start a new session and say "continue from .claude/handover.md".
