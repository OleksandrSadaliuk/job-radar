package desktop

import (
	"errors"

	"golang.org/x/sys/windows/registry"
)

const autostartValue = "JobRadar"

type Autostart struct {
	Key string
}

func NewAutostart() Autostart {
	return Autostart{Key: `Software\Microsoft\Windows\CurrentVersion\Run`}
}

func (a Autostart) Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Key, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer func() { _ = k.Close() }()
	_, _, err = k.GetStringValue(autostartValue)
	return err == nil
}

func (a Autostart) Enable(exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, a.Key, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = k.Close() }()
	return k.SetStringValue(autostartValue, `"`+exe+`"`)
}

func (a Autostart) Disable() error {
	k, err := registry.OpenKey(registry.CURRENT_USER, a.Key, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = k.Close() }()
	if err := k.DeleteValue(autostartValue); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	return nil
}
