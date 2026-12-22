package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

func testOptions(t *testing.T) Options {
	t.Helper()
	return Options{
		DataDir:  t.TempDir(),
		Addr:     "127.0.0.1:0",
		Version:  "test",
		Log:      slog.New(slog.DiscardHandler),
		Sources:  []domain.Source{&fake.Source{Meta: domain.SourceInfo{Name: "fake"}, Items: fake.Jobs(3)}},
		Scorer:   &fake.Scorer{ModelName: "fake", Version: "v1"},
		Notifier: &fake.Notifier{},
	}
}

func TestBuildServeClose(t *testing.T) {
	o := testOptions(t)
	a, err := Build(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if a.Existing != nil || !a.FirstRun || !strings.Contains(a.URL, "token=") {
		t.Fatalf("app %+v", a)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Start(ctx)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := (&http.Client{Jar: jar}).Get(a.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Request.URL.Path != "/setup" {
		t.Fatalf("login landed on %s with %d", res.Request.URL.Path, res.StatusCode)
	}

	second, err := Build(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if second.Existing == nil || second.Existing.URL != a.URL {
		t.Fatalf("second instance must see the first, got %+v", second.Existing)
	}

	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	third, err := Build(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = third.Close() }()
	if third.Existing != nil || third.FirstRun {
		t.Fatalf("after close the lock must be free and the db kept, got %+v", third)
	}
}

func TestRunOnce(t *testing.T) {
	o := testOptions(t)
	st, err := OpenStore(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SaveSearch(context.Background(), domain.Search{Name: "all", Keywords: []string{"job"}, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	run, err := RunOnce(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	if run.Fetched != 3 || run.Fresh != 3 {
		t.Fatalf("run %+v", run)
	}
}

func TestListenFallsBack(t *testing.T) {
	busy, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Close() }()
	l, err := listen(busy.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	if l.Addr().String() == busy.Addr().String() || !strings.HasPrefix(l.Addr().String(), "127.0.0.1:") {
		t.Fatalf("fallback addr %s", l.Addr())
	}
}

func TestLiveScorer(t *testing.T) {
	var built []string
	failNext := false
	l := &liveScorer{log: slog.New(slog.DiscardHandler), build: func(model string) (domain.Scorer, error) {
		if failNext {
			return nil, errors.New("boom")
		}
		built = append(built, model)
		return &fake.Scorer{ModelName: model}, nil
	}}
	l.cur = l.first()
	l.use("")
	l.use(l.Model())
	l.use("b")
	failNext = true
	l.use("c")
	if strings.Join(built, ",") != ",b" || l.Model() != "b" || l.off() {
		t.Fatalf("built %q model %q", built, l.Model())
	}

	off := &liveScorer{log: slog.New(slog.DiscardHandler), build: func(string) (domain.Scorer, error) { return nil, domain.ErrMissingKey }}
	off.cur = off.first()
	off.use("b")
	if !off.off() {
		t.Fatal("missing key must disable scoring")
	}
	if _, err := off.Score(context.Background(), domain.Profile{}, domain.Job{}); !errors.Is(err, domain.ErrMissingKey) {
		t.Fatalf("disabled score err %v", err)
	}
}

func TestLiveScorerReload(t *testing.T) {
	missing := true
	l := &liveScorer{log: slog.New(slog.DiscardHandler), build: func(model string) (domain.Scorer, error) {
		if missing {
			return nil, domain.ErrMissingKey
		}
		return &fake.Scorer{ModelName: "m" + model}, nil
	}}
	l.cur = l.first()
	l.reload()
	if !l.off() {
		t.Fatal("still no key, scoring must stay off")
	}
	missing = false
	l.reload()
	if l.off() || l.Model() != "m" {
		t.Fatalf("off %v model %q after the key was added", l.off(), l.Model())
	}
}
