# P6 Desktop

Status: done 2026-12-22 36a74e5
Depends on: P0. Owns: `internal/desktop/**`.
Suggested agent: Sonnet, effort medium.

## Goal

Make the app live in the background: a tray icon, desktop alerts for strong matches, start with the OS, and only ever one instance.

## Uses

`domain.Notifier`, `domain.Runner`, `domain.JobView`, `fake.Runner` in tests.

## Tasks

- T1 `Alerts` implementing `domain.Notifier` with `github.com/gen2brain/beeep` [VERIFY cgo-free build on Windows and Linux]. One alert per call: title `JobRadar: 3 strong matches`, body the top title, company and score, then `+2 more`. Errors are logged, never returned as fatal. An interface around beeep keeps tests offline. Check: test with a fake backend.
- T2 `Tray` with `fyne.io/systray` [VERIFY cgo-free on Windows; on Linux it needs a StatusNotifier host, degrade to no tray with a log line]. Menu: Open JobRadar, Run now, Pause or Resume schedule, Start with system (checkbox), Quit. Icon from an embedded `.ico` and `.png`; a dot variant while a run is going. `Run(ctx, TrayDeps{Runner, OpenURL func(), Pause func(), Resume func(), Paused func() bool, Quit func()})`. Check: build on Windows and Linux; menu actions unit-tested through the deps.
- T3 `OpenBrowser(url string) error`: `rundll32 url.dll,FileProtocolHandler` on Windows, `xdg-open` on Linux. Check: command built correctly, not executed, in tests.
- T4 Autostart: Windows `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` value `JobRadar` through `golang.org/x/sys/windows/registry`; Linux `~/.config/autostart/jobradar.desktop`. `Enabled() bool`, `Enable(exe string) error`, `Disable() error`, build-tagged per OS. Check: Linux test in a temp HOME; Windows test against a temp registry key path.
- T5 Single instance: a lock file in the data dir holding the PID, port and token of the running instance, taken with an exclusive create plus a liveness check (HTTP ping to the stored port). A second launch hands over by opening the running instance's URL and exiting 0. `Acquire(dir string) (Lock, *Existing, error)`. Check: two acquires in one test; stale lock recovery.

## Acceptance

- `go build` with `CGO_ENABLED=0` for `windows/amd64` and `linux/amd64`.
- `go test ./internal/desktop/...` green.
- Manual check on Windows, logged: tray appears, each menu item works, an alert shows, autostart toggles.

## Out of scope

The web UI, the scheduler, the pipeline, packaging and icons beyond one simple embedded mark.

## Notes for the agent

- Never block the tray loop on a run: call `Runner.RunNow` in a goroutine.
- If either library forces cgo, stop and raise it as a contract request with the alternative you found.
- For P7: call `Run` from the main goroutine. `Lock` stores the login URL, so call `Publish(server.LoginURL(addr))` once the listener is up, and `Release` on exit. A second launch gets `Existing`: open its URL if it has one, then exit 0.

## Contract requests

None.

## Log
- 2026-12-22 VERIFY D4: beeep v0.12.0 and fyne.io/systray v1.12.2 build with CGO_ENABLED=0 for windows/amd64 and linux/amd64
- 2026-12-22 T1 done f7dbbf2: Alerts over beeep behind a Send func, top score, +N more, errors logged, 4 tests pass
- 2026-12-22 T3 done 2c1c0c6: OpenBrowser per OS, http and https only, 2 tests pass
- 2026-12-22 T4 done 89e8709: Autostart registry Run value and autostart .desktop file, tests pass on Windows and in WSL Ubuntu
- 2026-12-22 T2 done 092da96: tray menu, dot icon while running, no tray without a StatusNotifier host on Linux, 4 tests pass
- 2026-12-22 T5 done 42d4101: Acquire, Publish, Release with lock file holding pid and login URL, ping and 30 s start grace, 4 tests pass
- 2026-12-22 manual Windows check done 36a74e5: alert shows, tray appears, Open, Run now dot, Pause and Resume label, Start with system toggles the Run key, Quit exits and releases the lock, second launch hands over
