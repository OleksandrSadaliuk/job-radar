package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"syscall"

	"github.com/OleksandrSadaliuk/job-radar/internal/app"
	"github.com/OleksandrSadaliuk/job-radar/internal/config"
	"github.com/OleksandrSadaliuk/job-radar/internal/desktop"

	_ "time/tzdata"

	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/adzuna"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/arbeitnow"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/himalayas"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/jobicy"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/jooble"
	_ "github.com/OleksandrSadaliuk/job-radar/internal/source/remotive"
)

var version = "dev"

const usage = `Usage: jobradar [--data DIR] [--debug] [command]

Commands:
  (none)         start in the tray with the web UI and the scheduler
  serve          the same without a tray
  run            one pass, then print the counts
  open           open the running instance in the browser
  export [FILE]  write profile, searches and settings as YAML (stdout if no FILE)
  import [FILE]  read them back (stdin if no FILE)
  version        print the version
`

var (
	errUsage      = errors.New("usage")
	errNotRunning = errors.New("JobRadar is not running")
)

type command struct {
	name string
	arg  string
	opts app.Options
}

func main() {
	attachConsole()
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func parse(args []string, stderr io.Writer) (command, error) {
	fs := flag.NewFlagSet("jobradar", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { _, _ = fmt.Fprint(stderr, usage) }
	var c command
	fs.StringVar(&c.opts.DataDir, "data", "", "data directory")
	fs.BoolVar(&c.opts.Debug, "debug", false, "debug logging")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	c.name = fs.Arg(0)
	if c.name != "" {
		if err := fs.Parse(fs.Args()[1:]); err != nil {
			return c, err
		}
	}
	rest := fs.Args()
	switch c.name {
	case "", "serve", "run", "open", "version":
		if len(rest) > 0 {
			return c, fmt.Errorf("%w: unexpected %q", errUsage, rest[0])
		}
	case "export", "import":
		if len(rest) > 1 {
			return c, fmt.Errorf("%w: unexpected %q", errUsage, rest[1])
		}
		if len(rest) == 1 {
			c.arg = rest[0]
		}
	default:
		return c, fmt.Errorf("%w: unknown command %q", errUsage, c.name)
	}
	c.opts.Version = version
	return c, nil
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	c, err := parse(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "%v\n\n%s", err, usage)
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	switch c.name {
	case "version":
		_, _ = fmt.Fprintln(stdout, "jobradar", version)
		return 0
	case "run":
		err = runOnce(ctx, c.opts, stdout)
	case "open":
		err = openExisting(c.opts)
	case "export":
		err = export(ctx, c.opts, c.arg, stdout)
	case "import":
		err = importFrom(ctx, c.opts, c.arg, stdin)
	default:
		err = start(ctx, stop, c.opts, c.name == "serve", stdout)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "jobradar:", err)
		return 1
	}
	return 0
}

func start(ctx context.Context, stop func(), o app.Options, headless bool, stdout io.Writer) (err error) {
	a, err := app.Build(ctx, o)
	if err != nil {
		return err
	}
	if a.Existing != nil {
		if headless {
			_, err = fmt.Fprintln(stdout, "already running at", a.Existing.URL)
			return err
		}
		return desktop.OpenBrowser(a.Existing.URL)
	}
	defer func() { err = errors.Join(err, a.Close()) }()
	a.Start(ctx)
	if headless {
		if _, err := fmt.Fprintln(stdout, "JobRadar at", a.URL); err != nil {
			return err
		}
		<-ctx.Done()
		return nil
	}
	open := func() {
		if err := desktop.OpenBrowser(a.URL); err != nil {
			a.Log.Warn("open browser", "err", err)
		}
	}
	if a.FirstRun {
		open()
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	desktop.Run(ctx, desktop.TrayDeps{
		Runner:    a.Runner,
		OpenURL:   open,
		Pause:     a.Scheduler.Pause,
		Resume:    a.Scheduler.Resume,
		Paused:    a.Scheduler.Paused,
		Quit:      stop,
		Autostart: desktop.NewAutostart(),
		Exe:       exe,
		Log:       a.Log,
	})
	return nil
}

func runOnce(ctx context.Context, o app.Options, stdout io.Writer) error {
	r, err := app.RunOnce(ctx, o)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "fetched %d, new %d, filtered %d, scored %d, alerted %d\n", r.Fetched, r.Fresh, r.Filtered, r.Scored, r.Alerted)
	for _, e := range r.Errors {
		_, _ = fmt.Fprintln(stdout, "error:", e)
	}
	return err
}

func openExisting(o app.Options) error {
	dir, err := config.DataDir(o.DataDir)
	if err != nil {
		return err
	}
	lock, existing, err := desktop.Acquire(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return errNotRunning
	}
	if err != nil {
		return err
	}
	if existing != nil {
		return desktop.OpenBrowser(existing.URL)
	}
	return errors.Join(errNotRunning, lock.Release())
}

func export(ctx context.Context, o app.Options, path string, stdout io.Writer) (err error) {
	st, err := app.OpenStore(ctx, o)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if path == "" {
		return st.Export(ctx, stdout)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return st.Export(ctx, f)
}

func importFrom(ctx context.Context, o app.Options, path string, stdin io.Reader) (err error) {
	st, err := app.OpenStore(ctx, o)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, st.Close()) }()
	if path == "" {
		return st.Import(ctx, stdin)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	return st.Import(ctx, f)
}
