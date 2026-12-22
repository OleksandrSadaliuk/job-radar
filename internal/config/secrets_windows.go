package config

import (
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	hwndBroadcast   = 0xffff
	wmSettingChange = 0x001a
	smtoAbortIfHung = 0x0002
	broadcastWaitMS = 1000
)

var (
	userEnvKey         = "Environment"
	sendMessageTimeout = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
)

func persistSecrets(values map[string]string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, userEnvKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer func() { _ = k.Close() }()
	for name, value := range values {
		if err := k.SetStringValue(name, value); err != nil {
			return err
		}
	}
	go announceEnvironment()
	return nil
}

func announceEnvironment() {
	section, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return
	}
	_, _, _ = sendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(section)), smtoAbortIfHung, broadcastWaitMS, 0)
}
