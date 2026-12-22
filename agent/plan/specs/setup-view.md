# Setup view and scoring banner: design spec

Superseded by the v0.8.0 design. The templates in internal/web are the reference now.

What the server gives the two new views, so they can be designed outside the repo (Stitch) and handed back. The design changes look only. Field names, routes and data stay as listed here.

## Where they sit

Every page renders inside one shell (`internal/web/templates/layout.html`). The design must fit inside `<main>`. The header and footer stay as they are.

```
<body hx-boost="true">
  <header class="top">
    brand link "JobRadar"
    nav: Inbox, Saved, Applied, Filtered, Searches, Profile, Settings, Runs, Sources
    status: "next 14:05" + Run now button, or "run in progress"
    ? button (keyboard help)
  </header>
  [scoring banner, new, only when scoring is off]
  <main> ...page content... </main>
  <footer>JobRadar v0.7.0</footer>
</body>
```

## Visual language already in place

From `internal/web/static/app.css`. Keep these tokens and the square look.

- Dark by default, light under `prefers-color-scheme: light`.
- Tokens: `--bg #0b0c0d`, `--panel #131517`, `--line #24272b`, `--text #e6e8ea`, `--muted #8b9096`, `--accent #c6ff1a` (light: `#4d7c00`), `--danger #ff5a5f`, `--focus`.
- Fonts: system sans (`system-ui, Segoe UI, Roboto`), mono for numbers (`Cascadia Mono, JetBrains Mono, Consolas`).
- No rounded corners (`border-radius: 0` everywhere).
- Existing form classes: `.form` (grid, gap 12px, max-width 560px), `label.check` for checkboxes, `fieldset`, `.error` (left danger border on panel).

## View 1: setup page

Shown on first start. `GET /` redirects to `GET /setup` while there is no profile and no search. Once a profile or a search exists, `/` shows the inbox and `/setup` still works if opened directly.

### Purpose

Get the user from an empty app to a first useful run in one screen: who they are, what to search, and whether AI scoring will work.

### Data the template receives

```
.Data.Profile.Title       string     e.g. "Senior Go developer"
.Data.Profile.Skills      []string   one per line in the textarea
.Data.Profile.Locations   []string   one per line
.Data.Profile.RemoteOK    bool
.Data.Search.Name         string
.Data.Search.Keywords     []string   one per line
.Data.Search.Locations    []string   one per line
.Data.Search.RemoteOnly   bool
.Data.ScoringOn           bool       true when GEMINI_API_KEY is set
.Data.KeyURL              string     where to get a Gemini key
.Data.Err                 string     validation message, empty when fine; may hold several lines
```

All values are pre-filled on a re-render after a validation error.

### The form

One form, `method="post" action="/setup"`. Names are fixed:

- Profile section
  - `title` text, required. Label: "Job title you want"
  - `skills` textarea, one per line
  - `locations` textarea, one per line
  - `remote_ok` checkbox. Label: "Remote is fine"
- First search section
  - `name` text, required
  - `keywords` textarea, one per line, required
  - `search_locations` textarea, one per line
  - `remote_only` checkbox
- Submit button: "Save and start"

On success the server saves the profile and one enabled search for all sources, then redirects to `/`. On error it re-renders the page with status 400 and `.Data.Err` set.

### Scoring status block (read-only)

- `ScoringOn` true: a short confirmation, e.g. "Gemini key found. New jobs will be scored."
- `ScoringOn` false: explain that jobs are still collected but not scored. Steps: get a key at `KeyURL` (opens in a new tab), set the `GEMINI_API_KEY` environment variable, restart JobRadar. Also warn: adding billing to the key's Cloud project ends the free tier.

### States to design

1. Empty, key found
2. Empty, key missing
3. After a failed submit: error message shown, fields keep what was typed

## View 2: scoring banner

A thin strip between the header and `<main>`, on every page, only when scoring is off (`.ScoringOff` true on the page). Text: "Scoring is off: GEMINI_API_KEY is not set. Jobs are collected but not scored." It links to `/setup`. It cannot be dismissed. Use `role="status"`.

## Constraints

- The UI is served from inside the exe and works offline. No CDN, no Tailwind script, no web fonts, no images from outside. Inline SVG is fine.
- htmx is already loaded and `hx-boost` is on, so a plain form post is enough. No extra JavaScript.
- Widths: 390 px (phone) and 1280 px. No horizontal scroll at 390.
- Accessibility: every input has a visible `<label>`, the error uses `role="alert"`, visible focus ring in `--focus`, contrast AA in both themes.
- Keyboard: Tab order follows the visual order. Enter in a text input submits.

## Hand back

- One HTML fragment for the setup content (what goes inside `<main>`), one for the banner.
- The CSS as plain rules that use the tokens above, ready to append to `app.css`. Prefix new classes with `setup-` or `banner`.
- Sample text where data goes is fine. I swap it for the template fields.
