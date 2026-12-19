// Package web serves the server-rendered LudusLog application.
package web

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/a-h/templ"

	webassets "luduslog/assets"
	"luduslog/internal/auth"
	"luduslog/internal/config"
	"luduslog/internal/igdb"
	"luduslog/internal/mail"
	"luduslog/internal/models"
	"luduslog/internal/queue"
	"luduslog/internal/store"
)

//go:embed static/*
var assets embed.FS

type Server struct {
	cfg     config.Config
	st      *store.Store
	auth    *auth.Service
	q       *queue.Queue
	log     *slog.Logger
	mail    *mail.Mailer
	igdb    *igdb.Client
	mux     *http.ServeMux
	static  http.Handler
	public  http.Handler
	started time.Time
}

func New(cfg config.Config, st *store.Store, q *queue.Queue, log *slog.Logger) (*Server, error) {
	siteBaseURL = cfg.BaseURL
	s := &Server{
		cfg:     cfg,
		st:      st,
		auth:    &auth.Service{Store: st},
		q:       q,
		log:     log,
		mail:    mail.New(cfg, log),
		mux:     http.NewServeMux(),
		started: time.Now(),
	}
	if cfg.HasIGDB() {
		s.igdb = igdb.New(cfg.IgdbClientID, cfg.IgdbSecret)
	}
	sub, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, err
	}
	s.static = http.StripPrefix("/static/", http.FileServer(http.FS(sub)))
	s.public = http.StripPrefix("/assets/", http.FileServer(http.FS(webassets.FS)))
	s.routes()
	return s, nil
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler().ServeHTTP(w, r)
}

func (s *Server) handler() http.Handler {
	return s.recoverer(s.securityHeaders(s.logging(s.withSession(s.csrfProtect(s.mux)))))
}

// Page carries the fields every template can rely on.
type Page struct {
	Title          string
	Desc           string
	User           *models.User
	CSRF           string
	Path           string
	Query          url.Values
	Flash          []Flash
	Unread         int
	Instance       config.Config
	Year           int
	Error          string
	Message        string
	IsAdmin        bool
	CanModerate    bool
	CanEditCatalog bool
	SearchQuery    string
	SearchTab      string
	StarScale      int
	Handle         string
}

type Flash struct {
	Kind string
	Text string
}

func (s *Server) page(r *http.Request, title string) Page {
	csrf, _ := r.Context().Value(ctxCSRF).(string)
	u, _ := r.Context().Value(ctxUser).(*models.User)
	unread := 0
	if u != nil {
		unread = s.st.UnreadNotifications(r.Context(), u.ID)
	}
	scale := 5
	if u != nil && u.StarScale == 10 {
		scale = 10
	}
	return Page{
		Title:          title,
		User:           u,
		CSRF:           csrf,
		Path:           r.URL.Path,
		Query:          r.URL.Query(),
		Flash:          ctxValue[[]Flash](r.Context(), ctxFlash),
		Unread:         unread,
		Instance:       s.instanceConfig(r.Context()),
		Year:           time.Now().UTC().Year(),
		IsAdmin:        u.IsAdmin(),
		CanModerate:    u.CanModerate(),
		CanEditCatalog: u.CanEditCatalog(),
		SearchQuery:    r.URL.Query().Get("q"),
		SearchTab:      r.URL.Query().Get("type"),
		StarScale:      scale,
		Handle:         s.handleFor(u),
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, name string, data any) {
	fn, ok := pageRenderers[name]
	if !ok {
		s.log.Error("template not found", "name", name)
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	s.writeComponent(w, r, 0, fn(data))
}

func (s *Server) renderStatus(w http.ResponseWriter, r *http.Request, name string, status int, data any) {
	fn, ok := pageRenderers[name]
	if !ok {
		s.log.Error("template not found", "name", name)
		http.Error(w, "template not found", http.StatusInternalServerError)
		return
	}
	s.writeComponent(w, r, status, fn(data))
}

func (s *Server) renderFragment(w http.ResponseWriter, name, tmplName string, data any) {
	frags, ok := fragmentRenderers[name]
	if !ok {
		s.log.Error("fragment renderer not found", "name", name, "fragment", tmplName)
		return
	}
	fn, ok := frags[tmplName]
	if !ok {
		s.log.Error("fragment renderer not found", "name", name, "fragment", tmplName)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	b, err := renderToString(context.Background(), fn(data))
	if err != nil {
		s.log.Error("render fragment", "tmpl", tmplName, "err", err)
		return
	}
	w.Write(b)
}

func (s *Server) absolute(p string) string { return s.cfg.BaseURL + p }

func (s *Server) userURL(u *models.User) string {
	return s.absolute("/users/" + url.PathEscape(u.Username))
}

func (s *Server) isHTMX(r *http.Request) bool { return r.Header.Get("HX-Request") == "true" }

func (s *Server) redirect(w http.ResponseWriter, r *http.Request, p string) {
	if s.isHTMX(r) {
		w.Header().Set("HX-Redirect", p)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	http.Redirect(w, r, p, http.StatusSeeOther)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	s.render(w, r, "error", errorData{Page: s.page(r, "Not found"), Code: 404})
}

func (s *Server) serverError(w http.ResponseWriter, r *http.Request, err error) {
	s.log.Error("request", "path", r.URL.Path, "err", err)
	w.WriteHeader(http.StatusInternalServerError)
	s.render(w, r, "error", errorData{Page: s.page(r, "Something went wrong"), Code: 500})
}

func ctxValue[T any](ctx context.Context, key any) T {
	v, _ := ctx.Value(key).(T)
	return v
}

func (s *Server) writeComponent(w http.ResponseWriter, r *http.Request, status int, c templ.Component) {
	ctx := r.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	b, err := renderToString(ctx, c)
	if err != nil {
		s.log.Error("render component", "err", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status != 0 {
		w.WriteHeader(status)
	}
	w.Write(b)
}
