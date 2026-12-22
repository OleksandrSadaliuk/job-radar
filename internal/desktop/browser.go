package desktop

import (
	"fmt"
	"net/url"
)

func OpenBrowser(rawURL string) error {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("open browser: not a web address: %q", rawURL)
	}
	return openCmd(rawURL).Start()
}
