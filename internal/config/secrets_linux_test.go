package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveSecretsLinux(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("JOBRADAR_TEST_A", "")
	t.Setenv("JOBRADAR_TEST_B", "")
	for _, values := range []map[string]string{{"JOBRADAR_TEST_A": "one"}, {"JOBRADAR_TEST_B": "two=="}, {"JOBRADAR_TEST_A": "three"}} {
		if err := SaveSecrets(values); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(dir, "environment.d", "jobradar.conf")
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "JOBRADAR_TEST_A=three\nJOBRADAR_TEST_B=two==\n" {
		t.Errorf("file %q err=%v", b, err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v err=%v", info.Mode(), err)
	}
	if got, _ := Secret("JOBRADAR_TEST_A"); got != "three" {
		t.Errorf("process env %q", got)
	}
}
