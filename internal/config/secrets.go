package config

import (
	"errors"
	"fmt"
	"os"
)

func SaveSecrets(values map[string]string) error {
	if err := persistSecrets(values); err != nil {
		return fmt.Errorf("save keys: %w", err)
	}
	var errs []error
	for name, value := range values {
		errs = append(errs, os.Setenv(name, value))
	}
	return errors.Join(errs...)
}
