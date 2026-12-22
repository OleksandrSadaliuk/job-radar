# Contributing

Requires Go 1.27 and golangci-lint.

## Checks

```
CGO_ENABLED=0 go build ./...
go test ./...
go test -tags e2e ./internal/app/
go vet ./... && golangci-lint run
```

Tests never touch the network. HTTP code runs against recorded fixtures in each adapter's testdata.

## Rules

- No comments in code.
- `internal/domain` imports nothing from the repo. Only `internal/app` wires concrete adapters.
- Secrets are read from the environment only, never in code, tests, fixtures or logs. The UI saves them through `config.SaveSecrets`.
- Adding a job platform: [docs/adding-a-source.md](docs/adding-a-source.md).

## Branches

`main` holds releases, `develop` collects finished work. Branch `feature/<name>` or `fix/<name>` from `develop` and merge back with `--no-ff`.

## Windows resources

The icon, version info and manifest live in `winres/winres.json`. After changing them:

```
go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out cmd/jobradar/rsrc --arch amd64
```

## Release

Bump the versions in `winres/winres.json`, rerun go-winres make (see above), and commit the new `.syso`.

Tag `vX.Y.Z` on `main`, then:

```
go run github.com/goreleaser/goreleaser/v2@v2.20.6 release --clean
```

A local dry run: `release --snapshot --clean`, output in `dist/`.
