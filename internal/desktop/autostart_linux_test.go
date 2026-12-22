package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tempAutostart(t *testing.T) Autostart {
	return Autostart{Dir: filepath.Join(t.TempDir(), "autostart")}
}

func TestAutostartLinux(t *testing.T) {
	a := tempAutostart(t)
	if a.Enabled() {
		t.Fatal("enabled before Enable")
	}
	if err := a.Enable("/opt/job radar/jobradar"); err != nil {
		t.Fatal(err)
	}
	if !a.Enabled() {
		t.Fatal("not enabled after Enable")
	}
	b, err := os.ReadFile(filepath.Join(a.Dir, "jobradar.desktop"))
	if err != nil || !strings.Contains(string(b), "\nExec=\"/opt/job radar/jobradar\"\n") {
		t.Errorf("file = %q err=%v", b, err)
	}
	for range 2 {
		if err := a.Disable(); err != nil {
			t.Fatal(err)
		}
	}
	if a.Enabled() {
		t.Error("enabled after Disable")
	}
}

func TestDesktopExecEscapes(t *testing.T) {
	if got, want := desktopExec(`/a$b/"c"/50%`), `"/a\$b/\\"c\\"/50%%"`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestAutostartWithoutDir(t *testing.T) {
	var a Autostart
	if a.Enabled() || a.Enable("/x") == nil || a.Disable() == nil {
		t.Error("empty Dir should fail")
	}
}
