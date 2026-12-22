package config

import (
	"fmt"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestSaveSecretsWindows(t *testing.T) {
	const parent, name = `Software\JobRadarTest`, "JOBRADAR_TEST_SECRET"
	old := userEnvKey
	userEnvKey = fmt.Sprintf(`%s\%s-%d`, parent, t.Name(), os.Getpid())
	t.Cleanup(func() {
		_ = registry.DeleteKey(registry.CURRENT_USER, userEnvKey)
		_ = registry.DeleteKey(registry.CURRENT_USER, parent)
		userEnvKey = old
	})
	t.Setenv(name, "")
	for _, value := range []string{"first", "second"} {
		if err := SaveSecrets(map[string]string{name: value}); err != nil {
			t.Fatal(err)
		}
		if got, ok := Secret(name); !ok || got != value {
			t.Errorf("process env %q", got)
		}
		k, err := registry.OpenKey(registry.CURRENT_USER, userEnvKey, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		got, _, err := k.GetStringValue(name)
		_ = k.Close()
		if err != nil || got != value {
			t.Errorf("stored %q err=%v", got, err)
		}
	}
}
