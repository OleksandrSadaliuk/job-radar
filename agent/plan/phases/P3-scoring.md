# P3 Scoring

Status: done 2026-12-21 e361d53
Depends on: P0. Owns: `internal/score/**`.
Suggested agent: Sonnet, effort medium. The prompt in T3 deserves a second read by the planner before merge.

## Goal

Cheap rules first, then Gemini only for jobs that survive them, returning a schema-checked score that never claims a skill the profile does not list.

## Uses

`domain.Filter`, `domain.Scorer`, `domain.Score`, `domain.ScoreKey`, `domain.Profile`, `domain.ContentHash`, `domain.ErrQuotaExhausted`, `domain.ErrMissingKey`, `config.Secret`.

## Tasks

- T1 `internal/score/prefilter`: `Rules` implements `domain.Filter`. Drops a job, with a short reason, when: a profile `Avoid` word or a search `Exclude` word is in the title, the company is in `AvoidCompanies`, none of `MustHave` appears anywhere in the job, the location fails both profile locations and remote, or the job is older than `MaxAgeDays`. Check: table tests, one per rule and one keep.
- T2 `internal/score/gemini/client.go`: raw REST, `POST https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent`, key in the `x-goog-api-key` header, `responseMimeType: application/json` and a `responseSchema`, thinking set to minimal, `maxOutputTokens` 1024. [VERIFY request field names and thinking config for the chosen model]. Reads `usageMetadata` for tokens. Check: `httptest.Server` tests for success, 429 with a daily-quota body (returns `ErrQuotaExhausted`), 429 per-minute (waits and retries once), 400, safety block, malformed JSON.
- T3 `internal/score/gemini/prompt.go`: a fixed system instruction (byte-identical every call so implicit caching applies) and a user turn holding the profile and the job (description capped at 6 000 runes). Output schema: `score` int 0 to 100, `verdict` strong, maybe or skip, `reasons` up to 3 short strings, `matched` and `missing` string lists. The instruction says the profile is the only source of fact about the candidate. `PromptVersion` is a constant bumped on any prompt or schema change. Check: golden test on the rendered request body.
- T4 Verification after parsing, in code, not in the prompt: drop any `matched` entry that is not in the profile skills (case and punctuation insensitive) and log it; clamp score; a `verdict` inconsistent with the score is corrected with `domain.VerdictFor`. Check: tests where the reply claims an absent skill.
- T5 Pacing: at least `MinInterval` between calls (default 4 s, from the 15 a minute the career agent observed), and a per-day counter that resets at midnight `America/Los_Angeles` and returns `ErrQuotaExhausted` at the configured cap. Uses `domain.Clock`. Check: tests with `fake.Clock`.
- T6 `Scorer` type implementing `domain.Scorer` that ties T2 to T5 together and fills `Score.Key` from `ContentHash`, `Profile.Hash`, model and prompt version. It does not read or write the store; caching is the pipeline's job. Check: test with a fake HTTP server.

## Acceptance

- `go test ./internal/score/...` green with no network.
- Adversarial test: a job demanding Kubernetes, a profile without it; the returned score has Kubernetes in `missing` and not in `matched`, even when the fake Gemini reply claims it matched.
- A missing `GEMINI_API_KEY` returns `domain.ErrMissingKey` at construction, not a panic.

## Out of scope

Choosing which jobs to score, caching, storing scores, other LLM providers.

## Notes for the agent

- Free tier and billing are exclusive per Cloud project: if the key's project has billing attached, every call is billed. The README in P7 warns about this; do not try to detect it.
- Keep the system instruction short: it is sent on every call.

## Contract requests

None.

## Log
- 2026-12-21 T1 done 31c83d9: prefilter rules, 15 tests pass
- 2026-12-21 T3 done 9546d27: prompt and golden request body, 4 tests pass
- 2026-12-21 T2 done 3a2cf41: rest client, responseJsonSchema and thinkingLevel MINIMAL verified in docs, 429 body shape [VERIFY], 12 tests pass
- 2026-12-21 T4 done 0ca3277: verify reply against profile, 3 tests pass
- 2026-12-21 T5 done f9520f6: pacing and LA daily cap, 3 tests pass
- 2026-12-21 T6 done e361d53: scorer, adversarial and missing key tests pass
