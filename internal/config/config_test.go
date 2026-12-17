package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDir(t *testing.T) {
	userDir, err := os.UserConfigDir()
	if err != nil {
		t.Skip("no user config dir")
	}
	tests := []struct {
		name string
		flag string
		env  string
		want string
	}{
		{"flag wins", "from-flag", "from-env", "from-flag"},
		{"env when no flag", "", "from-env", "from-env"},
		{"default when neither", "", "", filepath.Join(userDir, "JobRadar")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("JOBRADAR_DATA", tt.env)
			got, err := DataDir(tt.flag)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("DataDir = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSecret(t *testing.T) {
	tests := []struct {
		name   string
		value  string
		wantOK bool
	}{
		{"present", "abc123", true},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("JOBRADAR_TEST_SECRET", tt.value)
			got, ok := Secret("JOBRADAR_TEST_SECRET")
			if ok != tt.wantOK || got != tt.value {
				t.Errorf("Secret = %q, %v", got, ok)
			}
		})
	}
}

func TestSecretUnset(t *testing.T) {
	if got, ok := Secret("JOBRADAR_DEFINITELY_UNSET_VAR"); ok || got != "" {
		t.Errorf("Secret = %q, %v", got, ok)
	}
}
