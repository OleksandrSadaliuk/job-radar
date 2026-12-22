package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSetupRouting(t *testing.T) {
	e := setupWith(t, false)
	res := e.do(http.MethodGet, "/", nil, nil)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/setup" {
		t.Fatalf("empty store: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	code, body := e.get("/setup")
	if code != http.StatusOK || !strings.Contains(body, "Gemini key found") || strings.Contains(body, `class="banner"`) {
		t.Fatalf("setup page with key: %d", code)
	}

	bad := url.Values{"title": {"Go developer"}, "skills": {"go\nsql"}}
	res = e.post("/setup", bad)
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing search: %d", res.StatusCode)
	}

	form := url.Values{"title": {"Go developer"}, "skills": {"go\nsql"}, "locations": {"Dublin"}, "remote_ok": {"on"}, "name": {"Go jobs"}, "keywords": {"golang\ngo developer"}, "search_locations": {"Ireland"}, "remote_only": {"on"}}
	res = e.post("/setup", form)
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/" {
		t.Fatalf("save: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	ctx := context.Background()
	p, err := e.store.GetProfile(ctx)
	if err != nil || p.Title != "Go developer" || strings.Join(p.Skills, "|") != "go|sql" || !p.RemoteOK {
		t.Fatalf("profile %+v %v", p, err)
	}
	searches, err := e.store.ListSearches(ctx)
	if err != nil || len(searches) != 1 {
		t.Fatalf("searches %+v %v", searches, err)
	}
	if sr := searches[0]; sr.Name != "Go jobs" || strings.Join(sr.Keywords, "|") != "golang|go developer" || strings.Join(sr.Locations, "|") != "Ireland" || !sr.RemoteOnly || !sr.Enabled || len(sr.Sources) != 0 {
		t.Fatalf("search %+v", sr)
	}
	if code, _ := e.get("/"); code != http.StatusOK {
		t.Fatalf("inbox after setup: %d", code)
	}
}

func TestScoringOffBanner(t *testing.T) {
	e := setupWith(t, true)
	_, body := e.get("/setup")
	if !strings.Contains(body, `class="banner"`) || !strings.Contains(body, geminiKeyURL) || strings.Contains(body, "Gemini key found") {
		t.Fatal("setup page without a key needs the banner and the key link")
	}
	_, body = e.get("/runs")
	if !strings.Contains(body, `class="banner"`) || !strings.Contains(body, `href="/settings#keys"`) {
		t.Fatal("banner missing on other pages")
	}
	_, body = setupWith(t, false).get("/runs")
	if strings.Contains(body, `class="banner"`) {
		t.Fatal("banner shown with scoring on")
	}
}
