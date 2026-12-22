package desktop

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Autostart struct {
	Dir string
}

func NewAutostart() Autostart {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Autostart{}
	}
	return Autostart{Dir: filepath.Join(dir, "autostart")}
}

func (a Autostart) path() (string, error) {
	if a.Dir == "" {
		return "", errors.New("autostart: no config dir")
	}
	return filepath.Join(a.Dir, "jobradar.desktop"), nil
}

func (a Autostart) Enabled() bool {
	p, err := a.path()
	if err != nil {
		return false
	}
	_, err = os.Stat(p)
	return err == nil
}

func (a Autostart) Enable(exe string) error {
	p, err := a.path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(a.Dir, 0o755); err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=JobRadar\nExec=" + desktopExec(exe) + "\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(p, []byte(entry), 0o644)
}

func (a Autostart) Disable() error {
	p, err := a.path()
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func desktopExec(exe string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\\"`, "`", "\\`", "$", `\$`, "%", "%%").Replace(exe) + `"`
}
