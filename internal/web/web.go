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
}

func New(cfg config.Config, notes Notes, repo *gitx.Repo, syncFn func(context.Context) error) *Server {
	return &Server{Cfg: cfg, Store: notes, Repo: repo, SyncFn: syncFn, Now: time.Now, Interval: 10 * time.Minute}
}

func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not implemented", http.StatusNotImplemented)
	})
}

func (s *Server) Run(ctx context.Context) error { return errors.New("web: not implemented") }

func (s *Server) Touch() {}
