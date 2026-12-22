package desktop

import _ "embed"

var (
	//go:embed icons/tray.ico
	trayICO []byte
	//go:embed icons/tray-dot.ico
	trayDotICO []byte
)

func icon(busy bool) []byte {
	if busy {
		return trayDotICO
	}
	return trayICO
}
