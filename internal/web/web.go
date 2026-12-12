package web

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/search"
	"abyss/internal/store"
)

//go:embed templates/*.html
var tmplFS embed.FS

//go:embed assets/style.css
var assetsFS embed.FS

type Notes interface {
	List(store.Filter) ([]store.Note, error)
	ReadActor(store.Actor, string) (store.Note, error)
	Projects() ([]store.ProjectCount, error)
}

type Server struct {
	Cfg      config.Config
	Store    Notes
	Repo     *gitx.Repo
	Now      func() time.Time
	SyncFn   func(context.Context) error
	Interval time.Duration

	index  *template.Template
	view   *template.Template
	search *template.Template

	// searchFn is a seam over internal/search.Query: that package is built by a
	// separate task, so tests inject an in-memory implementation.
	searchFn func([]store.Note, string, int) []search.Hit
}

func New(cfg config.Config, notes Notes, repo *gitx.Repo, syncFn func(context.Context) error) *Server {
	return &Server{
		Cfg:      cfg,
		Store:    notes,
		Repo:     repo,
		SyncFn:   syncFn,
		Now:      time.Now,
		Interval: 10 * time.Minute,
		index:    mustPage("index.html"),
		view:     mustPage("view.html"),
		search:   mustPage("search.html"),
		searchFn: search.Query,
	}
}

func mustPage(name string) *template.Template {
	return template.Must(template.ParseFS(tmplFS, "templates/layout.html", "templates/"+name))
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /search", s.handleSearch)
	mux.HandleFunc("GET /n/{path...}", s.handleNote)

	static, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))

	return guard(mux)
}

func (s *Server) Run(ctx context.Context) error {
	addr := s.Cfg.Addr
	if addr == "" {
		addr = "127.0.0.1:7777"
	}
	if err := checkLoopbackAddr(addr); err != nil {
		return err
	}

	srv := &http.Server{Addr: addr, Handler: s.Handler()}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

// Touch is a no-op until the auto-sync task wires the debounced timer.
func (s *Server) Touch() {}

func checkLoopbackAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("web: invalid addr %q: %w", addr, err)
	}
	if !isLoopback(host) {
		return fmt.Errorf("web: addr %q must bind to loopback", addr)
	}
	return nil
}

func isLoopback(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
