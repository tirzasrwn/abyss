package web

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"abyss/internal/config"
	"abyss/internal/gitx"
	"abyss/internal/search"
	"abyss/internal/store"
	"abyss/internal/vault"
)

//go:embed templates/*.html
var tmplFS embed.FS

//go:embed assets
var assetsFS embed.FS

type Notes interface {
	List(store.Filter) ([]store.Note, error)
	ReadActor(store.Actor, string) (store.Note, error)
	Tags() ([]store.TagCount, error)
	Create(store.CreateOpts) (store.Note, error)
	Update(store.WriteOpts, string, []byte) (store.Note, error)
	Delete(store.WriteOpts, string) error
}

type Server struct {
	Cfg      config.Config
	Store    Notes
	Repo     *gitx.Repo
	Vault    *vault.Vault
	Now      func() time.Time
	SyncFn   func(context.Context) error
	Interval time.Duration

	// PinsPath is the JSON file holding the home strip's pinned tags, in pin
	// order. Empty disables pinning (tests that do not care about it).
	PinsPath string
	pinsMu   sync.Mutex

	index          *template.Template
	view           *template.Template
	tag            *template.Template
	tags           *template.Template
	pins           *template.Template
	graph          *template.Template
	search         *template.Template
	editor         *template.Template
	vault          *template.Template
	newNote        *template.Template
	conflict       *template.Template
	deleteConflict *template.Template
	history        *template.Template
	diff           *template.Template

	// syncMu guards the auto-sync state read by the header on every render.
	syncMu    sync.Mutex
	syncAt    time.Time
	syncState string
	syncErr   string
	resetCh   chan struct{}
	// syncRun serializes SyncFn so the timer and a manual request never run at
	// once.
	syncRun sync.Mutex

	// searchFn is a seam over internal/search.Query: that package is built by a
	// separate task, so tests inject an in-memory implementation.
	searchFn func([]store.Note, string, int) []search.Hit
}

// DefaultPinsPath keeps the home strip's pins in the config dir: app state
// belongs next to the config file, not in the notes repo.
func DefaultPinsPath() string {
	return filepath.Join(filepath.Dir(config.Path()), "pins.json")
}

func New(cfg config.Config, notes Notes, repo *gitx.Repo, syncFn func(context.Context) error) *Server {
	return &Server{
		Cfg:            cfg,
		Store:          notes,
		Repo:           repo,
		SyncFn:         syncFn,
		Now:            time.Now,
		Interval:       10 * time.Minute,
		index:          mustPage("index.html"),
		view:           mustPage("view.html"),
		tag:            mustPage("tag.html"),
		tags:           mustPage("tags.html"),
		pins:           mustPage("pins.html"),
		graph:          mustPage("graph.html"),
		search:         mustPage("search.html"),
		editor:         mustPage("editor.html"),
		vault:          mustPage("vault.html"),
		newNote:        mustPage("new.html"),
		conflict:       mustPage("conflict.html"),
		deleteConflict: mustPage("delete_conflict.html"),
		history:        mustPage("history.html"),
		diff:           mustPage("diff.html"),
		resetCh:        make(chan struct{}, 1),
		syncState:      "idle",
		searchFn:       search.Query,
	}
}

// assetVersions maps an embedded asset path to its content hash prefix, so a
// page can link /static/x?v=<hash> and the browser can cache it for good.
var assetVersions = map[string]string{}

func init() {
	sub, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		return
	}
	_ = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if data, readErr := fs.ReadFile(sub, p); readErr == nil {
			sum := sha256.Sum256(data)
			assetVersions[p] = hex.EncodeToString(sum[:8])
		}
		return nil
	})
}

// assetURL returns a versioned /static URL for a name like "style.css".
func assetURL(name string) string {
	if v, ok := assetVersions[name]; ok {
		return "/static/" + name + "?v=" + v
	}
	return "/static/" + name
}

func mustPage(name string) *template.Template {
	return template.Must(template.New(name).Funcs(template.FuncMap{
		"highlight": highlight,
		"authorURL": authorURL,
		"asset":     assetURL,
	}).ParseFS(tmplFS, "templates/layout.html", "templates/"+name))
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /search", s.handleSearch)
	mux.HandleFunc("GET /search.json", s.handleSearchJSON)
	mux.HandleFunc("GET /graph", s.handleGraph)
	mux.HandleFunc("GET /graph.json", s.handleGraphJSON)
	mux.HandleFunc("GET /tags", s.handleTags)
	mux.HandleFunc("GET /tags/{tag}", s.handleTag)
	mux.HandleFunc("GET /pins", s.handlePins)
	mux.HandleFunc("GET /new", s.handleNewForm)
	mux.HandleFunc("POST /new", s.handleCreate)
	mux.HandleFunc("POST /preview", s.handlePreview)
	mux.HandleFunc("POST /sync", s.handleSync)
	mux.HandleFunc("POST /pin", s.handlePin)
	mux.HandleFunc("POST /pin-note", s.handlePinNote)
	mux.HandleFunc("GET /n/{path...}", s.handleNote)
	mux.HandleFunc("POST /n/{path...}", s.handleNotePost)
	mux.HandleFunc("GET /files/{path...}", s.handleFiles)
	mux.HandleFunc("GET /vault", s.handleVaultPage)
	mux.HandleFunc("GET /vault/new", s.handleVaultNewPage)
	mux.HandleFunc("GET /vault/tags", s.handleVaultTagsPage)
	mux.HandleFunc("GET /vault/tags/{tag}", s.handleVaultTagPage)
	mux.HandleFunc("GET /vault/graph", s.handleVaultGraphPage)
	mux.HandleFunc("GET /vault/change-passphrase", s.handleVaultChangePage)
	mux.HandleFunc("GET /vault/n/{id}", s.handleVaultNotePage)
	mux.HandleFunc("GET /vault/n/{id}/edit", s.handleVaultNotePage)
	mux.HandleFunc("GET /vault/meta", s.handleVaultMeta)
	mux.HandleFunc("POST /vault/setup", s.handleVaultSetup)
	mux.HandleFunc("GET /vault/notes", s.handleVaultNotes)
	mux.HandleFunc("GET /vault/notes/{id}", s.handleVaultBlob)
	mux.HandleFunc("PUT /vault/notes/{id}", s.handleVaultPut)
	mux.HandleFunc("POST /vault/notes/{id}/delete", s.handleVaultDelete)
	mux.HandleFunc("GET /vault/source/{path...}", s.handleVaultSource)
	mux.HandleFunc("POST /vault/source/delete", s.handleVaultSourceDelete)
	mux.HandleFunc("POST /vault/publish", s.handleVaultPublish)
	mux.HandleFunc("POST /vault/rekey", s.handleVaultRekey)
	mux.HandleFunc("POST /vault/render", s.handleVaultRender)

	static, err := fs.Sub(assetsFS, "assets")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /static/", staticAssets(static))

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

	loopCtx, stopLoop := context.WithCancel(ctx)
	defer stopLoop()
	go s.syncLoop(loopCtx)

	srv := &http.Server{
		Addr:              addr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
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

// Touch arms (or re-arms) the auto-sync timer. Every successful mutation calls
// it; the timer exists only while Run is alive. The send is non-blocking so a
// burst of writes coalesces into one pending reset.
func (s *Server) Touch() {
	select {
	case s.resetCh <- struct{}{}:
	default:
	}
}

// syncLoop is the single goroutine that owns the debounce timer. It waits for
// reset signals, a fire, or shutdown. Success goes idle until the next Touch.
// A transient failure re-arms at the same interval; a dirty worktree is not
// retried (nothing will change it) until the next Touch.
func (s *Server) syncLoop(ctx context.Context) {
	var timer *time.Timer
	var fire <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			if timer != nil {
				timer.Stop()
			}
			return
		case <-s.resetCh:
			s.setState("pending")
			if timer == nil {
				timer = time.NewTimer(s.Interval)
			} else {
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(s.Interval)
			}
			fire = timer.C
		case <-fire:
			fire = nil
			if err := s.runSync(ctx); err != nil && !errors.Is(err, gitx.ErrDirty) {
				timer.Reset(s.Interval)
				fire = timer.C
			}
		}
	}
}

// runSync performs one sync under a 60s ceiling and records the outcome. It is
// single-flight: a manual request waits for an in-flight timer sync.
func (s *Server) runSync(ctx context.Context) error {
	s.syncRun.Lock()
	defer s.syncRun.Unlock()

	if s.SyncFn == nil {
		s.recordSync(nil)
		return nil
	}
	sctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	err := s.SyncFn(sctx)
	s.recordSync(err)
	return err
}

func (s *Server) recordSync(err error) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	if err != nil {
		s.syncState = "failed"
		s.syncErr = err.Error()
		return
	}
	s.syncState = "idle"
	s.syncErr = ""
	s.syncAt = s.Now()
}

func (s *Server) setState(state string) {
	s.syncMu.Lock()
	s.syncState = state
	s.syncMu.Unlock()
}

func (s *Server) syncStatus() (at time.Time, state, errText string) {
	s.syncMu.Lock()
	defer s.syncMu.Unlock()
	return s.syncAt, s.syncState, s.syncErr
}

// staticAssets serves the embedded UI with content-hash ETags so a navigation
// revalidates each asset with a cheap 304 instead of downloading it again.
func staticAssets(fsys fs.FS) http.Handler {
	files := http.StripPrefix("/static/", http.FileServerFS(fsys))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/static/")
		if version, ok := assetVersions[name]; ok {
			w.Header().Set("ETag", `"`+version+`"`)
		}
		if r.URL.Query().Get("v") != "" {
			// The URL names one exact content hash; it can never go stale.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		files.ServeHTTP(w, r)
	})
}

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
