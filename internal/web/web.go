package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/store"
)

type Server struct {
	Cfg      config.Config
	Store    *store.Store
	Repo     *gitx.Repo
	Now      func() time.Time
	SyncFn   func(context.Context) error
	Interval time.Duration
}

func New(cfg config.Config, st *store.Store, repo *gitx.Repo, syncFn func(context.Context) error) *Server {
	return &Server{Cfg: cfg, Store: st, Repo: repo, SyncFn: syncFn}
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})
}

func (s *Server) Run(ctx context.Context) error { return errors.New("web: not implemented") }

func (s *Server) Touch() {}
