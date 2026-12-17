package config

import (
	"fmt"
	"os"
	"path/filepath"
)

const (
	dataEnv    = "JOBRADAR_DATA"
	appDirName = "JobRadar"
	dirPerm    = 0o755
)

func DataDir(flagValue string) (string, error) {
	if flagValue != "" {
		return flagValue, nil
	}
	if fromEnv := os.Getenv(dataEnv); fromEnv != "" {
		return fromEnv, nil
	}
	userDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve data dir: %w", err)
	}
	return filepath.Join(userDir, appDirName), nil
}

func Secret(name string) (string, bool) {
	value := os.Getenv(name)
	if value == "" {
		return "", false
	}
	return value, true
}
