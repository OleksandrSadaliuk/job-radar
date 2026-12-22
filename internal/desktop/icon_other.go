//go:build !windows

package desktop

import _ "embed"

//go:embed icons/tray-dot.png
var trayDotPNG []byte

func icon(busy bool) []byte {
	if busy {
		return trayDotPNG
	}
	return trayPNG
}
