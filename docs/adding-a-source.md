# Source adapters

One folder per platform under internal/source/<name>. An adapter imports only source, source/httpx, domain and config.

## Adding one

1. Create internal/source/<name> with `Name`, a `defaultBase` and a `Source{c, base, now}` struct.
2. `New(c *httpx.Client, base string)` takes the base URL so tests can point it at a local server. Keyed sources also take the key.
3. Register in `init`:

```go
func init() {
	source.Register(Name, func(c *httpx.Client) (domain.Source, error) {
		return New(c, defaultBase), nil
	})
}
```

4. `toJob(raw, now) (domain.Job, bool)` maps one API record. Drop records without id, url or title. Run descriptions through `source.Clean`. Use `domain.JobID(Name, id)`.
5. Filter with `source.Match` (keywords plus the rest) or `source.Refine` when the API already searched by keyword. Clear `Locations` first when the API filtered by location itself.
6. Cap the calls per Search with constants: at most 3 queries, 2 pages. Feeds that return everything go through `source.FeedCache`.
7. `Info()` returns Name, Homepage, MinInterval (at least 1 h) and an Attribution line.
8. Keyed sources: list the env names in `KeyEnv` and read them with `config.Secret`. The registry skips the source while one is empty. Add the fields to `keyGroups` in internal/web/keys.go. A key never appears in an error, a log or a fixture.
9. Fixtures go in testdata: page1.json, page2.json (only where paging is tested), empty.json, malformed.json (page1 cut short). Trim to 3 jobs and strip personal data.
10. Tests use `sourcetest`: mapping with `CheckJobs`, paging stop, empty, malformed, 429 then success via `Flaky`, query parameters, Info. No network.

11. Add a `src-<name>` symbol to internal/web/templates/parts.html and a colour in static/app.css. Without them the source works but has no icon.

## Shared helpers

- httpx: retries 429 and 5xx, names only the host in errors, wraps `domain.ErrSourceUnavailable`.
- source: Match, Refine, Clean, RemoteFromText, ParseTime, Queries, Unique, JoinTags, SalaryPeriod, FlexInt, FlexString, FlexList, FeedCache.
- The registry skips a source whose factory errors; internal/app logs it as "source disabled".
