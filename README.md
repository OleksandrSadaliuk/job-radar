# JobRadar

Job search that comes to you. JobRadar searches open job platforms through their public APIs, scores every new job against your profile with Gemini, keeps everything in a local SQLite file, and runs quietly in the tray. Strong matches pop up as desktop alerts; a local web UI is there for triage.

One Go binary, no runtime, no installer, no cgo: `jobradar.exe` on Windows, `jobradar` on Linux.

## Install

Download the archive for your system from the releases page, unpack it, and run the binary. Or build it yourself with Go 1.27:

```
CGO_ENABLED=0 go build -ldflags "-H windowsgui -s -w" -o jobradar.exe ./cmd/jobradar
CGO_ENABLED=0 go build -ldflags "-s -w" -o jobradar ./cmd/jobradar
```

The first is Windows (no console window on double-click), the second Linux.

## Use

Double-click `jobradar.exe`, or run `jobradar` with no arguments. It starts in the tray, runs on a schedule (every 6 hours by default) and opens the web UI on the first start. On an empty install the UI starts with a setup page: your job title, skills, and a first search. A second launch opens the running instance instead of starting another.

The tray menu: open the UI, run now, pause and resume the schedule, start with the system, quit.

From a terminal:

```
jobradar               tray, web UI and scheduler
jobradar serve         the same without a tray, prints the UI address
jobradar run           one pass, then prints the counts
jobradar open          opens the running instance in the browser
jobradar export [FILE] profile, searches and settings as YAML (stdout if no FILE)
jobradar import [FILE] reads them back (stdin if no FILE)
jobradar version
```

Global flags: `--data DIR` for the data folder, `--debug` for debug logs.

On Windows the exe is a GUI program, so the shell does not wait for it. In PowerShell pipe it to keep the output in order: `.\jobradar.exe run | Out-Host`.

The UI is served on `127.0.0.1:7878` (another free port if that one is taken) and only answers the browser it opened, through a login link that carries a token.

## Keys and limits

Paste the keys in Setup or Settings, or set the environment variables yourself. JobRadar reads keys from the environment only. A key pasted in the UI is saved as a user environment variable (on Windows under your user account, on Linux in `~/.config/environment.d/jobradar.conf`, readable by you only) and works at once. It is never written to the database or the log, and the UI never shows it again. Like any user environment variable, other programs you run can read it.

- `GEMINI_API_KEY`: scoring. Get one at https://aistudio.google.com/apikey. Without it, jobs are still collected but not scored, and the UI shows a banner.
- `ADZUNA_APP_ID`, `ADZUNA_APP_KEY`: Adzuna, free key at https://developer.adzuna.com. About 250 calls a day.
- `JOOBLE_API_KEY`: Jooble, free key at https://jooble.org/api/about.
- `JOBRADAR_DATA`: overrides the data folder (default: the user config dir, `JobRadar`).

A keyed source without its key is skipped, and the sources page says which key it needs. Restart JobRadar only if you set a variable outside the UI. On Linux without a systemd user session, `environment.d` is not read at login, so set the variables in your shell profile instead.

Sources, all public JSON APIs, no scraping:

- Remotive: no key. Asks for at most 4 calls a day, so JobRadar calls it at most every 6 hours. The free feed runs 24 hours behind.
- Himalayas: no key.
- Jobicy: no key, recent remote jobs.
- Arbeitnow: no key, a paginated feed matched locally.
- Adzuna: free key, keyword and location search.
- Jooble: free key, keyword and location search.

Each source's attribution is shown in the UI, and every job links back to its posting.

### Gemini billing

Scoring uses the Gemini API free tier. Settings cap the calls per run and per day (50 and 300 by default), and the quota day resets at midnight Pacific time.

Adding billing to the Google Cloud project behind your key ends the free tier for that project without warning, and every call is then charged. Keep the key in a project with no billing unless you mean to pay.

## Privacy

Everything stays in one SQLite file in the data folder. What leaves the machine:

- To each job platform: your search keywords and locations.
- To Google's Gemini API, for each job that passes the prefilter: your profile (title, summary, skills, years of experience, locations, remote preference, salary floor, must-haves) and the job text. On the free tier Google may use this to improve its products; see the Gemini API terms.
- Nothing else. No telemetry, no accounts, no cloud copy.

Logs are written to `jobradar.log` in the data folder and never contain keys.

## How it works

```
 scheduler / tray / UI ──► pipeline run
                              │
      sources ──fetch──► dedupe ──► prefilter ──► Gemini score
                              │                       │
                              ▼                       ▼
                           SQLite  ◄──── scores, runs
                              │
             web UI (htmx) ◄──┴──► desktop alert
```

- Only plausible jobs reach Gemini: a rule-based prefilter runs first.
- A score is cached by job content, profile, model and prompt version, so a rerun never pays twice.
- Each source declares a minimum interval and attribution text; both are honoured.

More in [docs/architecture.md](docs/architecture.md). Adding a platform: [docs/adding-a-source.md](docs/adding-a-source.md).

## Build and test

```
go test ./...
go test -tags e2e ./internal/app/
go vet ./... && golangci-lint run
```

Tests never touch the network; HTTP code runs against recorded fixtures. Releases are built with goreleaser, see [CONTRIBUTING.md](CONTRIBUTING.md).

## License

MIT, see [LICENSE](LICENSE). Job listings belong to their platforms; JobRadar links back and shows each source's attribution.
