package desktop

import (
	"runtime"
	"slices"
	"testing"
)

func TestOpenCmd(t *testing.T) {
	const u = "http://127.0.0.1:8080/?token=x"
	want := map[string][]string{
		"windows": {"rundll32", "url.dll,FileProtocolHandler", u},
		"linux":   {"xdg-open", u},
	}[runtime.GOOS]
	if got := openCmd(u).Args; !slices.Equal(got, want) {
		t.Errorf("args = %q, want %q", got, want)
	}
}

func TestOpenBrowserRejectsNonWeb(t *testing.T) {
	for _, u := range []string{"file:///C:/x.exe", `C:\x.exe`, "calc", "http://", "javascript:alert(1)"} {
		if err := OpenBrowser(u); err == nil {
			t.Errorf("OpenBrowser(%q) = nil", u)
		}
	}
}
