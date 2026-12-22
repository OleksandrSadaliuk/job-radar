package desktop

import (
	"context"
	"log/slog"
	"time"

	"fyne.io/systray"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

type TrayDeps struct {
	Runner    domain.Runner
	OpenURL   func()
	Pause     func()
	Resume    func()
	Paused    func() bool
	Quit      func()
	Autostart Autostart
	Exe       string
	Log       *slog.Logger
}

func Run(ctx context.Context, d TrayDeps) {
	if !trayHost() {
		d.Log.Warn("no tray host, running without tray")
		<-ctx.Done()
		return
	}
	m := menu{ctx: ctx, d: d}
	systray.Run(m.ready, nil)
}

type menu struct {
	ctx context.Context
	d   TrayDeps
}

func (m menu) ready() {
	systray.SetIcon(icon(false))
	systray.SetTooltip("JobRadar")
	open := systray.AddMenuItem("Open JobRadar", "")
	run := systray.AddMenuItem("Run now", "")
	paused := m.d.Paused()
	pause := systray.AddMenuItem(pauseLabel(paused), "")
	auto := systray.AddMenuItemCheckbox("Start with system", "", m.d.Autostart.Enabled())
	systray.AddSeparator()
	quit := systray.AddMenuItem("Quit", "")
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		busy := false
		for {
			select {
			case <-m.ctx.Done():
				systray.Quit()
				return
			case <-quit.ClickedCh:
				m.d.Quit()
				systray.Quit()
				return
			case <-tick.C:
				if b := m.d.Runner.Running(); b != busy {
					busy = b
					systray.SetIcon(icon(b))
				}
				if p := m.d.Paused(); p != paused {
					paused = p
					pause.SetTitle(pauseLabel(p))
				}
			case <-open.ClickedCh:
				m.d.OpenURL()
			case <-run.ClickedCh:
				m.runNow()
			case <-pause.ClickedCh:
				paused = m.togglePause()
				pause.SetTitle(pauseLabel(paused))
			case <-auto.ClickedCh:
				if m.toggleAutostart() {
					auto.Check()
				} else {
					auto.Uncheck()
				}
			}
		}
	}()
}

func (m menu) runNow() {
	go func() {
		if _, err := m.d.Runner.RunNow(m.ctx, "tray"); err != nil {
			m.d.Log.Warn("tray run failed", "err", err)
		}
	}()
}

func (m menu) togglePause() bool {
	if m.d.Paused() {
		m.d.Resume()
	} else {
		m.d.Pause()
	}
	return m.d.Paused()
}

func (m menu) toggleAutostart() bool {
	var err error
	if m.d.Autostart.Enabled() {
		err = m.d.Autostart.Disable()
	} else {
		err = m.d.Autostart.Enable(m.d.Exe)
	}
	if err != nil {
		m.d.Log.Warn("autostart toggle failed", "err", err)
	}
	return m.d.Autostart.Enabled()
}

func pauseLabel(paused bool) string {
	if paused {
		return "Resume schedule"
	}
	return "Pause schedule"
}
