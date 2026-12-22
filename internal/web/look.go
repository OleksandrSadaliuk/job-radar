package web

import (
	"net/http"
	"slices"
)

const (
	paletteCookie = "jobradar-palette"
	themeCookie   = "jobradar-theme"
	lookMaxAge    = 400 * 24 * 60 * 60
)

var (
	palettes = [][2]string{{"pop", "Pop"}, {"sorbet", "Sorbet"}, {"poster", "Poster"}}
	themes   = [][2]string{{"system", "System"}, {"light", "Light"}, {"dark", "Dark"}}
)

type look struct {
	Palette string
	Theme   string
}

func pick(options [][2]string, value string) string {
	if slices.ContainsFunc(options, func(o [2]string) bool { return o[0] == value }) {
		return value
	}
	return options[0][0]
}

func lookOf(r *http.Request) look {
	read := func(name string) string {
		c, err := r.Cookie(name)
		if err != nil {
			return ""
		}
		return c.Value
	}
	return look{Palette: pick(palettes, read(paletteCookie)), Theme: pick(themes, read(themeCookie))}
}

func (s *Server) saveLook(w http.ResponseWriter, r *http.Request) {
	for name, value := range map[string]string{
		paletteCookie: pick(palettes, r.FormValue("palette")),
		themeCookie:   pick(themes, r.FormValue("theme")),
	} {
		http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", MaxAge: lookMaxAge, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	http.Redirect(w, r, "/settings", http.StatusSeeOther)
}
