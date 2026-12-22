package web

import (
	"bytes"
	"crypto/rand"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/OleksandrSadaliuk/job-radar/internal/domain"
)

//go:embed templates static
var files embed.FS

type Deps struct {
	Store      domain.Store
	Runner     domain.Runner
	Sources    []domain.SourceInfo
	Log        *slog.Logger
	Version    string
	NextRun    func() time.Time
	ScoringOff func() bool
	SaveKeys   func(map[string]string) error
}

type Server struct {
	d     Deps
	token string
	base  *template.Template
	pages map[string]*template.Template
	mux   *http.ServeMux
	busy  atomic.Bool
}

type page struct {
	Title      string
	Nav        string
	Status     statusView
	Version    string
	ScoringOff bool
	Look       look
	Data       any
}

func New(d Deps) *Server {
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	s := &Server{d: d, token: rand.Text(), mux: http.NewServeMux()}
	s.parse()
	s.routes()
	return s
}

func (s *Server) Handler() http.Handler {
	return s.guard(http.NewCrossOriginProtection().Handler(s.mux))
}

func (s *Server) LoginURL(addr string) string {
	return "http://" + addr + "/?token=" + s.token
}

func (s *Server) routes() {
	static, err := fs.Sub(files, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	s.mux.HandleFunc("GET /{$}", s.firstRun(s.list("Inbox", "/", domain.StateNew, domain.StateSeen)))
	s.mux.HandleFunc("GET /setup", s.setup)
	s.mux.HandleFunc("POST /setup", s.saveSetup)
	s.mux.HandleFunc("GET /saved", s.list("Saved", "/saved", domain.StateSaved))
	s.mux.HandleFunc("GET /applied", s.list("Applied", "/applied", domain.StateApplied))
	s.mux.HandleFunc("GET /filtered", s.list("Filtered", "/filtered", domain.StateFiltered))
	s.mux.HandleFunc("GET /jobs/{id}", s.job)
	s.mux.HandleFunc("POST /jobs/{id}/state", s.setState)
	s.mux.HandleFunc("GET /searches", s.searches)
	s.mux.HandleFunc("GET /searches/new", s.searchForm)
	s.mux.HandleFunc("GET /searches/{id}", s.searchForm)
	s.mux.HandleFunc("POST /searches", s.saveSearch)
	s.mux.HandleFunc("POST /searches/{id}/toggle", s.toggleSearch)
	s.mux.HandleFunc("POST /searches/{id}/delete", s.deleteSearch)
	s.mux.HandleFunc("GET /profile", s.profile)
	s.mux.HandleFunc("POST /profile", s.saveProfile)
	s.mux.HandleFunc("GET /settings", s.settings)
	s.mux.HandleFunc("POST /settings", s.saveSettings)
	s.mux.HandleFunc("POST /keys", s.saveKeys)
	s.mux.Handle("GET /keys", http.RedirectHandler("/settings#keys", http.StatusSeeOther))
	s.mux.HandleFunc("POST /look", s.saveLook)
	s.mux.HandleFunc("GET /runs", s.runs)
	s.mux.HandleFunc("GET /sources", s.sources)
	s.mux.HandleFunc("GET /status", s.status)
	s.mux.HandleFunc("POST /run", s.runNow)
}

func (s *Server) parse() {
	s.base = template.Must(template.New("").Funcs(funcs).ParseFS(files, "templates/layout.html", "templates/status.html", "templates/parts.html"))
	names, err := fs.Glob(files, "templates/*.html")
	if err != nil {
		panic(err)
	}
	s.pages = map[string]*template.Template{}
	for _, n := range names {
		name := strings.TrimSuffix(strings.TrimPrefix(n, "templates/"), ".html")
		if name == "layout" || name == "status" || name == "parts" {
			continue
		}
		s.pages[name] = template.Must(template.Must(s.base.Clone()).ParseFS(files, n))
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, code int, name string, p page) {
	p.Status = s.statusView(false)
	p.Version = s.d.Version
	p.ScoringOff = s.d.ScoringOff()
	p.Look = lookOf(r)
	if p.Nav == "" {
		p.Nav = r.URL.Path
	}
	s.write(w, code, s.pages[name], "layout", p)
}

func (s *Server) write(w http.ResponseWriter, code int, t *template.Template, name string, data any) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		s.d.Log.Error("render", "template", name, "err", err)
		http.Error(w, "render failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = buf.WriteTo(w)
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	s.d.Log.Error("web", "err", err)
	http.Error(w, "internal error", http.StatusInternalServerError)
}

func back(r *http.Request, fallback string) string {
	b := r.FormValue("back")
	if !strings.HasPrefix(b, "/") || strings.HasPrefix(b, "//") || strings.HasPrefix(b, "/\\") {
		return fallback
	}
	if u, err := url.Parse(b); err != nil || u.Scheme != "" || u.Host != "" {
		return fallback
	}
	return b
}
