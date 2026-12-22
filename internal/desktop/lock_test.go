package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeLock(t *testing.T, dir string, ex Existing) string {
	t.Helper()
	p := filepath.Join(dir, "jobradar.lock")
	b, _ := json.Marshal(ex)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func mustAcquire(t *testing.T, dir string) *Lock {
	t.Helper()
	l, ex, err := Acquire(dir)
	if err != nil || l == nil || ex != nil {
		t.Fatalf("Acquire = %v, %+v, %v", l, ex, err)
	}
	return l
}

func TestAcquireTwice(t *testing.T) {
	dir := t.TempDir()
	l := mustAcquire(t, dir)
	if l2, ex, err := Acquire(dir); err != nil || l2 != nil || ex == nil || ex.URL != "" || ex.PID != os.Getpid() {
		t.Fatalf("while starting: %v, %+v, %v", l2, ex, err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}))
	defer srv.Close()
	url := srv.URL + "/?token=t"
	if err := l.Publish(url); err != nil {
		t.Fatal(err)
	}
	if l2, ex, err := Acquire(dir); err != nil || l2 != nil || ex == nil || ex.URL != url {
		t.Fatalf("running: %v, %+v, %v", l2, ex, err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	mustAcquire(t, dir)
}

func TestAcquireRecoversStaleLock(t *testing.T) {
	dead := httptest.NewServer(http.NotFoundHandler())
	deadURL := dead.URL
	dead.Close()
	denied := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer denied.Close()
	for name, ex := range map[string]Existing{
		"dead port":  {PID: 1, URL: deadURL},
		"not ours":   {PID: 1, URL: denied.URL},
		"old no url": {PID: 1},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			p := writeLock(t, dir, ex)
			if ex.URL == "" {
				old := time.Now().Add(-time.Minute)
				if err := os.Chtimes(p, old, old); err != nil {
					t.Fatal(err)
				}
			}
			mustAcquire(t, dir)
		})
	}
}

func TestReleaseKeepsOtherInstanceLock(t *testing.T) {
	dir := t.TempDir()
	l := mustAcquire(t, dir)
	p := writeLock(t, dir, Existing{PID: os.Getpid() + 1})
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Errorf("other lock removed: %v", err)
	}
}

func TestAcquireMissingDir(t *testing.T) {
	if _, _, err := Acquire(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Error("want error for missing dir")
	}
}
