package desktop

import "os/exec"

func openCmd(url string) *exec.Cmd {
	return exec.Command("xdg-open", url)
}
