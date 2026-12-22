package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/config"
	"github.com/OleksandrSadaliuk/job-radar/internal/desktop"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/pipeline"
	"github.com/OleksandrSadaliuk/job-radar/internal/score/gemini"
	"github.com/OleksandrSadaliuk/job-radar/internal/score/prefilter"
	"github.com/OleksandrSadaliuk/job-radar/internal/source"
	"github.com/OleksandrSadaliuk/job-radar/internal/source/httpx"
	"github.com/OleksandrSadaliuk/job-radar/internal/store/sqlite"
	"github.com/OleksandrSadaliuk/job-radar/internal/web"
)

const (
	DefaultAddr  = "127.0.0.1:7878"
	dbFileName   = "jobradar.db"
	closeTimeout = 5 * time.Second
)

type Options struct {
	DataDir  string
	Debug    bool
	Version  string
	Addr     string
	Log      *slog.Logger
	Sources  []domain.Source
	Scorer   domain.Scorer
	Notifier domain.Notifier
}

type App struct {
	Existing  *desktop.Existing
	FirstRun  bool
	URL       string
	Log       *slog.Logger
	Runner    domain.Runner
	Scheduler *pipeline.Scheduler
	Store     *sqlite.Store
	lock      *desktop.Lock
	listener  net.Listener
	server    *http.Server
}

type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func Build(ctx context.Context, o Options) (a *App, err error) {
	o, err = o.defaults()
	if err != nil {
		return nil, err
	}
	o = o.withLog()
	lock, existing, err := desktop.Acquire(o.DataDir)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return &App{Existing: existing, Log: o.Log}, nil
	}
	a = &App{lock: lock, Log: o.Log}
	defer func() {
		if err != nil {
			err = errors.Join(err, a.Close())
			a = nil
		}
	}()
	_, statErr := os.Stat(filepath.Join(o.DataDir, dbFileName))
	a.FirstRun = errors.Is(statErr, os.ErrNotExist)
	core, err := open(ctx, o)
	if err != nil {
		return nil, err
	}
	a.Store, a.Runner = core.store, core.runner
	a.Scheduler = pipeline.NewScheduler(systemClock{}, o.Log)
	srv := web.New(web.Deps{
		Store:      core.store,
		Runner:     core.runner,
		Sources:    core.infos,
		SaveKeys:   core.saveKeys,
		Log:        o.Log,
		Version:    o.Version,
		NextRun:    a.Scheduler.NextAt,
		ScoringOff: core.scoringOff,
	})
	a.listener, err = listen(o.Addr)
	if err != nil {
		return nil, err
	}
	a.URL = srv.LoginURL(a.listener.Addr().String())
	a.server = &http.Server{Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}
	if err := lock.Publish(a.URL); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *App) Start(ctx context.Context) {
	go func() {
		if err := a.server.Serve(a.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			a.Log.Error("web server stopped", "err", err)
		}
	}()
	a.Scheduler.Start(ctx, a.Runner, func() domain.Settings {
		st, err := a.Store.GetSettings(context.WithoutCancel(ctx))
		if err != nil {
			a.Log.Warn("read settings", "err", err)
			return domain.DefaultSettings()
		}
		return st
	})
}

func (a *App) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	var errs []error
	if a.server != nil {
		errs = append(errs, a.server.Shutdown(ctx))
	} else if a.listener != nil {
		errs = append(errs, a.listener.Close())
	}
	if a.Store != nil {
		errs = append(errs, a.Store.Close())
	}
	if a.lock != nil {
		errs = append(errs, a.lock.Release())
	}
	return errors.Join(errs...)
}

func RunOnce(ctx context.Context, o Options) (domain.Run, error) {
	o, err := o.defaults()
	if err != nil {
		return domain.Run{}, err
	}
	core, err := open(ctx, o.withLog())
	if err != nil {
		return domain.Run{}, err
	}
	run, err := core.runner.RunNow(ctx, "cli")
	return run, errors.Join(err, core.store.Close())
}

func OpenStore(ctx context.Context, o Options) (*sqlite.Store, error) {
	o, err := o.defaults()
	if err != nil {
		return nil, err
	}
	return sqlite.Open(ctx, filepath.Join(o.DataDir, dbFileName))
}

func (o Options) defaults() (Options, error) {
	dir, err := config.DataDir(o.DataDir)
	if err != nil {
		return o, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return o, fmt.Errorf("create data dir: %w", err)
	}
	o.DataDir = dir
	if o.Addr == "" {
		o.Addr = DefaultAddr
	}
	if o.Version == "" {
		o.Version = "dev"
	}
	return o, nil
}

func (o Options) withLog() Options {
	if o.Log == nil {
		o.Log = config.NewLogger(o.DataDir, o.Debug)
	}
	return o
}

type core struct {
	store      *sqlite.Store
	runner     domain.Runner
	infos      []domain.SourceInfo
	scoringOff func() bool
	saveKeys   func(map[string]string) error
}

func open(ctx context.Context, o Options) (core, error) {
	st, err := sqlite.Open(ctx, filepath.Join(o.DataDir, dbFileName))
	if err != nil {
		return core{}, err
	}
	c := core{store: st}
	client := httpx.New(o.Version)
	build := func() []domain.Source {
		if o.Sources != nil {
			return o.Sources
		}
		sources, errs := source.All(client)
		for _, e := range errs {
			o.Log.Warn("source disabled", "err", e)
		}
		return sources
	}
	if o.Sources == nil {
		c.infos = source.Infos(client)
	}
	for _, s := range o.Sources {
		c.infos = append(c.infos, s.Info())
	}
	scorer := newLiveScorer(o.Scorer, o.Log)
	c.scoringOff = scorer.off
	notifier := o.Notifier
	if notifier == nil {
		notifier = desktop.NewAlerts(o.Log)
	}
	inner := pipeline.New(pipeline.Deps{
		Store:    st,
		Sources:  build(),
		Filter:   prefilter.Rules{Clock: systemClock{}},
		Scorer:   scorer,
		Notifier: notifier,
		Clock:    systemClock{},
		Log:      o.Log,
	})
	c.saveKeys = func(keys map[string]string) error {
		if err := config.SaveSecrets(keys); err != nil {
			return err
		}
		if _, ok := keys[gemini.KeyEnv]; ok {
			scorer.reload()
		}
		inner.SetSources(build())
		return nil
	}
	c.runner = modelRunner{Runner: inner, store: st, scorer: scorer}
	return c, nil
}

func listen(addr string) (net.Listener, error) {
	l, err := net.Listen("tcp", addr)
	if err == nil {
		return l, nil
	}
	host, _, splitErr := net.SplitHostPort(addr)
	if splitErr != nil {
		return nil, err
	}
	return net.Listen("tcp", net.JoinHostPort(host, "0"))
}
