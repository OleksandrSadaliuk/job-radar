package web

import (
	"context"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
	"github.com/OleksandrSadaliuk/job-radar/internal/domain/fake"
)

type env struct {
	t      *testing.T
	store  *fake.Store
	runner *fake.Runner
	srv    *Server
	saved  map[string]string
	ts     *httptest.Server
	c      *http.Client
}

func setup(t *testing.T) *env {
	t.Helper()
	e := setupWith(t, false)
	if err := e.store.SaveProfile(context.Background(), domain.Profile{Title: "Go developer"}); err != nil {
		t.Fatal(err)
	}
	return e
}

func setupWith(t *testing.T, scoringOff bool) *env {
	t.Helper()
	e := &env{t: t, store: fake.NewStore(), runner: &fake.Runner{}}
	e.srv = New(Deps{
		ScoringOff: func() bool { return scoringOff && e.saved[geminiKeyEnv] == "" },
		SaveKeys:   func(k map[string]string) error { e.saved = k; return nil },
		Store:      e.store,
		Runner:     e.runner,
		Sources:    []domain.SourceInfo{{Name: "fake", Attribution: "Jobs by Fake", Homepage: "https://fake.test"}, {Name: "keyed", KeyEnv: []string{"JOBRADAR_TEST_KEY"}}},
		Version:    "test",
		NextRun:    func() time.Time { return time.Date(2026, 12, 22, 18, 30, 0, 0, time.Local) },
	})
	e.ts = httptest.NewServer(e.srv.Handler())
	t.Cleanup(e.ts.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	e.c = &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res := e.do(http.MethodGet, e.srv.LoginURL(e.ts.Listener.Addr().String()), nil, nil)
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("login status %d", res.StatusCode)
	}
	return e
}

func (e *env) do(method, target string, form url.Values, hdr map[string]string) *http.Response {
	e.t.Helper()
	if !strings.HasPrefix(target, "http") {
		target = e.ts.URL + target
	}
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range hdr {
		if k == "Host" {
			req.Host = v
			for _, c := range e.c.Jar.Cookies(req.URL) {
				req.AddCookie(c)
			}
			continue
		}
		req.Header.Set(k, v)
	}
	res, err := e.c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = res.Body.Close() })
	return res
}

func (e *env) get(path string) (int, string) {
	e.t.Helper()
	res := e.do(http.MethodGet, path, nil, nil)
	b, err := io.ReadAll(res.Body)
	if err != nil {
		e.t.Fatal(err)
	}
	return res.StatusCode, string(b)
}

func (e *env) post(path string, form url.Values) *http.Response {
	e.t.Helper()
	return e.do(http.MethodPost, path, form, nil)
}

func (e *env) seed(n int) []domain.Job {
	e.t.Helper()
	jobs := fake.Jobs(n)
	if _, err := e.store.UpsertJobs(context.Background(), jobs); err != nil {
		e.t.Fatal(err)
	}
	return jobs
}

func (e *env) score(id string, model string, value int, reasons ...string) {
	e.t.Helper()
	err := e.store.SaveScore(context.Background(), domain.Score{JobID: id, Key: domain.ScoreKey{ContentHash: id, Model: model}, Value: value, Verdict: domain.VerdictFor(value), Reasons: reasons, ScoredAt: time.Now()})
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) state(id string, s domain.JobState) {
	e.t.Helper()
	if err := e.store.SetState(context.Background(), id, s); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) jobState(id string) domain.JobState {
	e.t.Helper()
	v, err := e.store.GetJob(context.Background(), id)
	if err != nil {
		e.t.Fatal(err)
	}
	return v.State
}

func wantOrder(t *testing.T, body string, parts ...string) {
	t.Helper()
	last := -1
	for _, p := range parts {
		i := strings.Index(body, p)
		if i < 0 {
			t.Fatalf("missing %q", p)
		}
		if i < last {
			t.Fatalf("%q out of order", p)
		}
		last = i
	}
}

func TestGuard(t *testing.T) {
	e := setup(t)
	host := e.ts.Listener.Addr().String()
	_, port, _ := strings.Cut(host, ":")

	anon := &http.Client{CheckRedirect: e.c.CheckRedirect}
	res, err := anon.Get(e.ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("no cookie: %d", res.StatusCode)
	}

	res, err = anon.Get(e.ts.URL + "/?token=wrong")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("bad token: %d", res.StatusCode)
	}

	res = e.do(http.MethodGet, e.srv.LoginURL(host)+"&page=2", nil, nil)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/?page=2" {
		t.Errorf("login redirect: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	cookie := res.Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Errorf("cookie flags: %+v", cookie)
	}

	cases := []struct {
		name   string
		method string
		hdr    map[string]string
		want   int
	}{
		{"ok", http.MethodGet, nil, http.StatusOK},
		{"localhost", http.MethodGet, map[string]string{"Host": "localhost:" + port}, http.StatusOK},
		{"rebinding host", http.MethodGet, map[string]string{"Host": "evil.test:" + port}, http.StatusForbidden},
		{"wrong port", http.MethodGet, map[string]string{"Host": "127.0.0.1:1"}, http.StatusForbidden},
		{"cross site post", http.MethodPost, map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"foreign origin post", http.MethodPost, map[string]string{"Origin": "http://evil.test"}, http.StatusForbidden},
	}
	for _, c := range cases {
		path := "/"
		if c.method == http.MethodPost {
			path = "/run"
		}
		if got := e.do(c.method, path, url.Values{}, c.hdr).StatusCode; got != c.want {
			t.Errorf("%s: got %d want %d", c.name, got, c.want)
		}
	}
	if len(e.runner.Triggers()) != 0 {
		t.Error("blocked post started a run")
	}

	rec := httptest.NewRecorder()
	e.srv.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusForbidden {
		t.Errorf("no local addr: %d", rec.Code)
	}
}

func TestInbox(t *testing.T) {
	e := setup(t)
	jobs := e.seed(5)
	e.score(jobs[0].ID, "gemini", 60)
	e.score(jobs[1].ID, "gemini", 90)
	e.state(jobs[3].ID, domain.StateHidden)
	e.state(jobs[4].ID, domain.StateFiltered)
	e.score(jobs[4].ID, domain.PrefilterModel, 0, "excluded word: php")
	e.state(jobs[2].ID, domain.StateSeen)

	code, body := e.get("/")
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	wantOrder(t, body, ">Job 2<", ">Job 1<", ">Job 3<")
	for _, absent := range []string{">Job 4<", ">Job 5<"} {
		if strings.Contains(body, absent) {
			t.Errorf("inbox shows %s", absent)
		}
	}
	wantOrder(t, body, `class="badge strong">90`, `class="badge maybe">60`, `class="badge none">-`)

	_, body = e.get("/?min=70")
	if !strings.Contains(body, ">Job 2<") || strings.Contains(body, ">Job 1<") {
		t.Error("min score filter")
	}
	_, body = e.get("/?state=seen")
	if !strings.Contains(body, ">Job 3<") || strings.Contains(body, ">Job 2<") {
		t.Error("state filter")
	}
	_, body = e.get("/?state=hidden")
	if !strings.Contains(body, ">Job 2<") {
		t.Error("state outside the page set must be ignored")
	}
	_, body = e.get("/?q=job+2")
	if !strings.Contains(body, ">Job 2<") || strings.Contains(body, ">Job 1<") {
		t.Error("text filter")
	}

	_, body = e.get("/filtered")
	if !strings.Contains(body, ">Job 5<") || !strings.Contains(body, "excluded word: php") || !strings.Contains(body, `value="new">to inbox`) {
		t.Error("filtered page needs the job, its reason and a way back")
	}
}

func TestPaging(t *testing.T) {
	e := setup(t)
	e.seed(pageSize + 1)
	_, body := e.get("/")
	if strings.Count(body, `class="row-link"`) != pageSize || !strings.Contains(body, "page=2") {
		t.Fatal("first page")
	}
	_, body = e.get("/?page=2")
	if strings.Count(body, `class="row-link"`) != 1 || !strings.Contains(body, "page=1") || strings.Contains(body, "page=3") {
		t.Fatal("second page")
	}
}

func TestJobPanel(t *testing.T) {
	e := setup(t)
	jobs := e.seed(1)
	id := jobs[0].ID
	if err := e.store.SaveScore(context.Background(), domain.Score{JobID: id, Key: domain.ScoreKey{Model: "gemini"}, Value: 85, Verdict: domain.VerdictStrong, Reasons: []string{"Go backend"}, Matched: []string{"go"}, Missing: []string{"k8s"}}); err != nil {
		t.Fatal(err)
	}
	code, body := e.get("/jobs/" + id)
	if code != http.StatusOK {
		t.Fatalf("status %d", code)
	}
	for _, want := range []string{"Description of job 1", "Go backend", `chip ok">go`, `chip miss">k8s`, "via Jobs by Fake", `href="https://example.test/jobs/1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if got := e.jobState(id); got != domain.StateSeen {
		t.Errorf("state %s, want seen", got)
	}
	e.state(id, domain.StateSaved)
	e.get("/jobs/" + id)
	if got := e.jobState(id); got != domain.StateSaved {
		t.Errorf("opening must not downgrade %s", got)
	}
	if code, _ := e.get("/jobs/nope"); code != http.StatusNotFound {
		t.Errorf("unknown job: %d", code)
	}
}

func TestSetState(t *testing.T) {
	e := setup(t)
	id := e.seed(1)[0].ID
	res := e.post("/jobs/"+id+"/state", url.Values{"state": {"saved"}, "back": {"/saved?q=x"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/saved?q=x" {
		t.Fatalf("redirect %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if got := e.jobState(id); got != domain.StateSaved {
		t.Errorf("state %s", got)
	}
	for _, b := range []string{"//evil.test", "https://evil.test", "/\\evil.test", "/\t/evil.test", "/\n/evil.test"} {
		res = e.post("/jobs/"+id+"/state", url.Values{"state": {"new"}, "back": {b}})
		if res.Header.Get("Location") != "/" {
			t.Errorf("back %q gave %q", b, res.Header.Get("Location"))
		}
	}
	if res := e.post("/jobs/"+id+"/state", url.Values{"state": {"bogus"}}); res.StatusCode != http.StatusBadRequest {
		t.Errorf("bad state: %d", res.StatusCode)
	}
	if res := e.post("/jobs/nope/state", url.Values{"state": {"saved"}}); res.StatusCode != http.StatusNotFound {
		t.Errorf("unknown job: %d", res.StatusCode)
	}
}

func TestSearches(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	form := url.Values{"name": {"Go IE"}, "keywords": {"golang\r\n\r\n backend \n"}, "exclude": {"php"}, "locations": {"Dublin"}, "max_age_days": {"14"}, "remote_only": {"on"}, "enabled": {"on"}, "sources": {"fake"}}
	if res := e.post("/searches", form); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", res.StatusCode)
	}
	missing := url.Values{"id": {"999"}, "name": {"x"}, "keywords": {"go"}}
	if res := e.post("/searches", missing); res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown id: %d", res.StatusCode)
	}
	list, _ := e.store.ListSearches(ctx)
	if len(list) != 1 {
		t.Fatalf("searches %d", len(list))
	}
	got := list[0]
	if got.Name != "Go IE" || strings.Join(got.Keywords, "|") != "golang|backend" || got.MaxAgeDays != 14 || !got.RemoteOnly || !got.Enabled || strings.Join(got.Sources, "|") != "fake" {
		t.Fatalf("saved %+v", got)
	}
	id := strconv.FormatInt(got.ID, 10)
	_, body := e.get("/searches/" + id)
	for _, want := range []string{`value="Go IE"`, "golang\nbackend", `value="fake" checked`} {
		if !strings.Contains(body, want) {
			t.Errorf("edit form missing %q", want)
		}
	}
	_, body = e.get("/searches")
	if !strings.Contains(body, "Go IE") {
		t.Error("list")
	}

	e.post("/searches/"+id+"/toggle", url.Values{})
	list, _ = e.store.ListSearches(ctx)
	if list[0].Enabled {
		t.Error("toggle")
	}

	for name, bad := range map[string]url.Values{
		"no name":        {"keywords": {"go"}},
		"no keywords":    {"name": {"x"}},
		"unknown source": {"name": {"x"}, "keywords": {"go"}, "sources": {"nope"}},
		"bad age":        {"name": {"x"}, "keywords": {"go"}, "max_age_days": {"-1"}},
	} {
		res := e.post("/searches", bad)
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), `class="error"`) {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}

	e.post("/searches/"+id+"/delete", url.Values{})
	list, _ = e.store.ListSearches(ctx)
	if len(list) != 0 {
		t.Error("delete")
	}
	if code, _ := e.get("/searches/999"); code != http.StatusNotFound {
		t.Errorf("unknown search: %d", code)
	}
	if code, _ := e.get("/searches/new"); code != http.StatusOK {
		t.Errorf("new form: %d", code)
	}
}

func TestProfile(t *testing.T) {
	e := setup(t)
	if code, body := e.get("/profile"); code != http.StatusOK || !strings.Contains(body, `name="title"`) {
		t.Fatalf("empty profile form: %d", code)
	}
	form := url.Values{"title": {"Go developer"}, "summary": {"Backend"}, "skills": {"go\nsql"}, "years": {"7"}, "locations": {"Dublin"}, "remote_ok": {"on"}, "salary_min": {"70000"}, "salary_currency": {"eur"}, "salary_period": {"year"}, "must_have": {"go"}, "avoid": {"php"}, "avoid_companies": {"Acme"}}
	if res := e.post("/profile", form); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", res.StatusCode)
	}
	p, err := e.store.GetProfile(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "Go developer" || strings.Join(p.Skills, "|") != "go|sql" || p.YearsExperience != 7 || !p.RemoteOK || p.MinSalary == nil || p.MinSalary.Min != 70000 || p.MinSalary.Currency != "EUR" || strings.Join(p.AvoidCompanies, "|") != "Acme" {
		t.Fatalf("saved %+v", p)
	}
	_, body := e.get("/profile")
	for _, want := range []string{`value="Go developer"`, "go\nsql", `value="70000"`, `value="EUR"`} {
		if !strings.Contains(body, want) {
			t.Errorf("form missing %q", want)
		}
	}
	for name, bad := range map[string]url.Values{"no title": {"years": {"3"}}, "bad years": {"title": {"x"}, "years": {"abc"}}} {
		if res := e.post("/profile", bad); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

func TestSettings(t *testing.T) {
	e := setup(t)
	if _, body := e.get("/settings"); !strings.Contains(body, `value="6h"`) {
		t.Error("defaults not shown")
	}
	form := url.Values{"interval": {"2h"}, "alert_min_score": {"75"}, "max_per_run": {"20"}, "max_per_day": {"100"}, "model": {"gemini-x"}}
	if res := e.post("/settings", form); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save: %d", res.StatusCode)
	}
	st, _ := e.store.GetSettings(context.Background())
	want := domain.Settings{Interval: 2 * time.Hour, AlertMinScore: 75, MaxScoresPerRun: 20, MaxScoresPerDay: 100, Model: "gemini-x"}
	if st != want {
		t.Fatalf("saved %+v", st)
	}
	long := maps.Clone(form)
	long.Set("interval", "90m")
	if res := e.post("/settings", long); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("save 90m: %d", res.StatusCode)
	}
	if _, body := e.get("/settings"); !strings.Contains(body, `value="1h30m"`) {
		t.Error("90m not shown as 1h30m")
	}
	if res := e.post("/settings", form); res.StatusCode != http.StatusSeeOther {
		t.Fatalf("restore: %d", res.StatusCode)
	}
	for name, field := range map[string][2]string{"short interval": {"interval", "1m"}, "junk interval": {"interval", "soon"}, "score range": {"alert_min_score", "101"}, "no model": {"model", ""}} {
		bad := maps.Clone(form)
		bad.Set(field[0], field[1])
		if res := e.post("/settings", bad); res.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
	if st2, _ := e.store.GetSettings(context.Background()); st2 != want {
		t.Error("invalid form changed settings")
	}
}

func TestStatusAndRunNow(t *testing.T) {
	e := setup(t)
	_, body := e.get("/status")
	if strings.Contains(body, "hx-trigger") || !strings.Contains(body, `id="run-now"`) || !strings.Contains(body, "18:30") {
		t.Errorf("idle status: %s", body)
	}
	e.runner.Busy = true
	_, body = e.get("/status")
	if !strings.Contains(body, `hx-trigger="every 3s"`) || strings.Contains(body, "run-now") {
		t.Errorf("busy status: %s", body)
	}
	res := e.do(http.MethodPost, "/run", url.Values{}, map[string]string{"HX-Request": "true"})
	if res.StatusCode != http.StatusOK || len(e.runner.Triggers()) != 0 {
		t.Error("busy runner must not start another run")
	}

	e.runner.Busy = false
	res = e.do(http.MethodPost, "/run", url.Values{}, map[string]string{"HX-Request": "true"})
	b, _ := io.ReadAll(res.Body)
	if !strings.Contains(string(b), "hx-trigger") {
		t.Error("run now fragment must start polling")
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(e.runner.Triggers()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := e.runner.Triggers(); len(got) != 1 || got[0] != "ui" {
		t.Errorf("triggers %v", got)
	}
	if res := e.post("/run", url.Values{"back": {"/runs"}}); res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/runs" {
		t.Errorf("no-js run now: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestRunNowFromThePageKeepsThePage(t *testing.T) {
	e := setup(t)
	e.runner.Busy = true
	res := e.do(http.MethodPost, "/run", url.Values{}, map[string]string{"HX-Request": "true", "HX-Boosted": "true"})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("boosted run now: %d %q, want a redirect to a full page", res.StatusCode, res.Header.Get("Location"))
	}
	if _, body := e.get("/"); !strings.Contains(body, "Looking for jobs") || !strings.Contains(body, runTick) {
		t.Error("the empty inbox must say a run is going and refresh itself")
	}
	if res := e.do(http.MethodGet, "/status", nil, nil); res.Header.Get("HX-Trigger") != runTick {
		t.Error("each status poll must refresh the list")
	}
}

func TestStatusIsBusyBeforeTheRunnerIs(t *testing.T) {
	e := setup(t)
	e.srv.busy.Store(true)
	if _, body := e.get("/"); !strings.Contains(body, "Run in progress") {
		t.Error("a run that is just starting must show as running")
	}
	e.post("/run", url.Values{})
	if got := e.runner.Triggers(); len(got) != 0 {
		t.Errorf("a second run started: %v", got)
	}
}

func TestRunsAndSources(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	id, err := e.store.StartRun(ctx, "schedule")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.FinishRun(ctx, domain.Run{ID: id, FinishedAt: time.Now(), Fetched: 42, Errors: []string{"remotive: timeout"}}); err != nil {
		t.Fatal(err)
	}
	_, body := e.get("/runs")
	for _, want := range []string{"schedule", ">42<", "remotive: timeout"} {
		if !strings.Contains(body, want) {
			t.Errorf("runs missing %q", want)
		}
	}

	t.Setenv("JOBRADAR_TEST_KEY", "")
	if err := e.store.MarkSourceRun(ctx, "fake", time.Date(2026, 12, 1, 9, 0, 0, 0, time.Local)); err != nil {
		t.Fatal(err)
	}
	_, body = e.get("/sources")
	for _, want := range []string{"Jobs by Fake", "2026-12-01 09:00", "missing JOBRADAR_TEST_KEY", "never"} {
		if !strings.Contains(body, want) {
			t.Errorf("sources missing %q", want)
		}
	}
	t.Setenv("JOBRADAR_TEST_KEY", "set")
	if _, body = e.get("/sources"); strings.Contains(body, "missing JOBRADAR_TEST_KEY") || strings.Contains(body, ">set<") {
		t.Error("key present must enable the source and never print the value")
	}
}

func TestPagesWithoutJS(t *testing.T) {
	e := setup(t)
	for _, p := range []string{"/", "/saved", "/applied", "/filtered", "/searches", "/searches/new", "/profile", "/settings", "/runs", "/sources", "/static/htmx.min.js", "/static/keys.js", "/static/ui.js", "/static/app.css"} {
		if code, _ := e.get(p); code != http.StatusOK {
			t.Errorf("%s: %d", p, code)
		}
	}
	_, body := e.get("/")
	for _, want := range []string{`method="post" action="/run"`, `<form class="filters" method="get"`, `hx-boost="true"`} {
		if !strings.Contains(body, want) {
			t.Errorf("layout missing %q", want)
		}
	}
}
