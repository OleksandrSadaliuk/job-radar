package web

import (
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestSaveKeys(t *testing.T) {
	e := setupWith(t, true)
	for _, k := range []string{"ADZUNA_APP_ID", "ADZUNA_APP_KEY", "JOOBLE_API_KEY"} {
		t.Setenv(k, "")
	}
	if _, body := e.get("/settings"); strings.Contains(body, "Key set") {
		t.Fatal("no key is set yet")
	}

	const secret = "not-a-real-key_1"
	res := e.post("/keys", url.Values{geminiKeyEnv: {"  " + secret + "\n"}, "ADZUNA_APP_ID": {""}, "PATH": {"evil"}})
	if res.StatusCode != http.StatusSeeOther || res.Header.Get("Location") != "/settings?saved=keys" {
		t.Fatalf("save: %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	if !maps.Equal(e.saved, map[string]string{geminiKeyEnv: secret}) {
		t.Fatalf("saved names %d, want only the trimmed Gemini key", len(e.saved))
	}
	_, body := e.get("/settings?saved=keys")
	if strings.Contains(body, secret) || strings.Contains(body, `class="banner"`) || !strings.Contains(body, "Key set") || !strings.Contains(body, `class="saved"`) {
		t.Error("the page must show the key as set, drop the banner and never echo the key")
	}

	if res := e.do(http.MethodGet, "/keys", nil, nil); res.Header.Get("Location") != "/settings#keys" {
		t.Errorf("refresh after an error: %d", res.StatusCode)
	}

	e.saved = nil
	for name, form := range map[string]url.Values{"all blank": {geminiKeyEnv: {""}}, "half of a pair": {"ADZUNA_APP_ID": {"abcd"}}} {
		if res := e.post("/keys", form); res.StatusCode != http.StatusBadRequest || e.saved != nil {
			t.Errorf("%s: %d, saved %d", name, res.StatusCode, len(e.saved))
		}
	}
	t.Setenv("ADZUNA_APP_KEY", "already-set")
	if res := e.post("/keys", url.Values{"ADZUNA_APP_ID": {"abcd"}}); res.StatusCode != http.StatusSeeOther || len(e.saved) != 1 {
		t.Errorf("replacing one key of a set pair: %d, saved %d", res.StatusCode, len(e.saved))
	}
	e.saved = nil
	for name, bad := range map[string]string{"newline": "abcd\nPATH=x", "space": "two words", "dollar": "$HOME/key", "short": "abc", "long": strings.Repeat("a", 513)} {
		res := e.post("/keys", url.Values{"JOOBLE_API_KEY": {bad}})
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != http.StatusBadRequest || e.saved != nil || !strings.Contains(string(b), `class="error"`) || strings.Contains(string(b), bad) {
			t.Errorf("%s: %d", name, res.StatusCode)
		}
	}
}

func TestSaveKeysFailure(t *testing.T) {
	e := setupWith(t, true)
	e.srv.d.SaveKeys = func(map[string]string) error { return errors.New("registry is read only") }
	res := e.post("/keys", url.Values{geminiKeyEnv: {"not-a-real-key"}})
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(string(b), errKeysNotSaved.Error()) || strings.Contains(string(b), "not-a-real-key") {
		t.Errorf("failed save: %d", res.StatusCode)
	}
}

func TestSetupSavesKeysAndReusesSearch(t *testing.T) {
	e := setupWith(t, true)
	form := url.Values{"title": {"Developer"}, "name": {"First"}, "keywords": {"go"}, geminiKeyEnv: {"not-a-real-key"}}
	for _, name := range []string{"First", "Renamed"} {
		form.Set("name", name)
		if res := e.post("/setup", form); res.StatusCode != http.StatusSeeOther {
			t.Fatalf("%s: %d", name, res.StatusCode)
		}
	}
	if e.saved[geminiKeyEnv] == "" {
		t.Error("key not saved from setup")
	}
	list, err := e.store.ListSearches(t.Context())
	if err != nil || len(list) != 1 || list[0].Name != "Renamed" {
		t.Errorf("setup must edit the first search, got %+v %v", list, err)
	}
}

func TestLook(t *testing.T) {
	e := setup(t)
	if _, body := e.get("/settings"); !strings.Contains(body, `data-palette="pop" data-theme="system"`) {
		t.Error("default look")
	}
	e.post("/look", url.Values{"palette": {"poster"}, "theme": {"dark"}})
	for _, path := range []string{"/", "/settings", "/setup"} {
		if _, body := e.get(path); !strings.Contains(body, `data-palette="poster" data-theme="dark"`) {
			t.Errorf("%s lost the look", path)
		}
	}
	e.post("/look", url.Values{"palette": {`"><script>`}, "theme": {"x"}})
	if _, body := e.get("/"); !strings.Contains(body, `data-palette="pop" data-theme="system"`) {
		t.Error("an unknown look must fall back to the default")
	}
}

func TestScopeStaysInside(t *testing.T) {
	e := setup(t)
	if got := ready(e.srv.sourceRows()); got != 1 {
		t.Errorf("ready = %d, want 1", got)
	}
	for _, s := range spots(e.srv.sourceRows()) {
		if s.X < 0 || s.X > 300 || s.Y < 0 || s.Y > 300 {
			t.Errorf("%s at %d,%d is outside the radar", s.Source, s.X, s.Y)
		}
	}
}
