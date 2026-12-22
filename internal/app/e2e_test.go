//go:build e2e

package app

import (
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

)

func TestEndToEnd(t *testing.T) {
	o := testOptions(t)
	a, err := Build(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Start(ctx)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &http.Client{Jar: jar}
	base := strings.Split(a.URL, "?")[0]
	body := func(res *http.Response, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		b, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", res.Request.URL, res.StatusCode)
		}
		return string(b)
	}

	if page := body(c.Get(a.URL)); !strings.Contains(page, `action="/setup"`) {
		t.Fatal("first start must land on setup")
	}
	body(c.PostForm(base+"setup", url.Values{"title": {"Developer"}, "name": {"all"}, "keywords": {"job"}}))
	body(c.PostForm(base+"run", url.Values{}))
	deadline := time.Now().Add(10 * time.Second)
	for {
		page := body(c.Get(base))
		if strings.Contains(page, ">Job 1<") && !a.Runner.Running() {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("jobs never appeared in the inbox:\n%s", page)
		}
		time.Sleep(50 * time.Millisecond)
	}
	runs := body(c.Get(base + "runs"))
	if !strings.Contains(runs, "ui") && !strings.Contains(runs, "manual") {
		t.Logf("runs page:\n%s", runs)
	}
}
