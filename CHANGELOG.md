# Changelog

## v0.8.1

- Fixed: Run now in an empty inbox replaced the whole page with the words "Run in progress" until the run ended.
- During a run the job lists and the runs page update on their own: jobs appear as they are found and scores fill in one by one.

## v0.8.0

- New design for every page, for desktop and phone widths, light and dark.
- Three colour mixes (Pop, Sorbet, Poster) and a light, dark or system theme, chosen in Settings.
- API keys can be pasted in Setup or Settings. They are saved as user environment variables and work without a restart.
- Setup is in the menu, edits the first search instead of adding another, and starts a run when saved.
- The sources page lists sources that still need a key.
- Skills, keywords and locations are entered as tags.

## v0.7.0

First runnable release.

- One binary: tray, web UI and scheduler, plus `serve`, `run`, `open`, `export`, `import`, `version`.
- Six sources: Remotive, Himalayas, Jobicy, Arbeitnow (no key), Adzuna, Jooble (free key).
- Rule-based prefilter, then Gemini scoring with per-run and per-day caps and a score cache.
- Local SQLite storage, YAML export and import.
- htmx web UI with a first-run setup page and a banner when scoring is off.
- Desktop alerts, start with the system, single instance.
- Windows icon and version info, release archives for Windows and Linux.
