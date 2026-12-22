package desktop

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func tempAutostart(t *testing.T) Autostart {
	t.Helper()
	const parent = `Software\JobRadarTest`
	a := Autostart{Key: fmt.Sprintf(`%s\%s-%d`, parent, t.Name(), os.Getpid())}
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, a.Key)
		_ = registry.DeleteKey(registry.CURRENT_USER, parent)
	})
	return a
}

func TestAutostartWindows(t *testing.T) {
	a := tempAutostart(t)
	exe := `C:\Program Files\JobRadar\jobradar.exe`
	if a.Enabled() {
		t.Fatal("enabled before Enable")
	}
	if err := a.Disable(); err != nil {
		t.Fatalf("Disable on missing key: %v", err)
	}
	if err := a.Enable(exe); err != nil {
		t.Fatal(err)
	}
	if !a.Enabled() {
		t.Fatal("not enabled after Enable")
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Key, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	v, _, err := k.GetStringValue(autostartValue)
	_ = k.Close()
	if err != nil || v != `"`+exe+`"` {
		t.Errorf("value = %q err=%v", v, err)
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
