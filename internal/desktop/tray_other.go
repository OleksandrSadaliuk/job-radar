//go:build !linux

package desktop

func trayHost() bool {
	return true
}
