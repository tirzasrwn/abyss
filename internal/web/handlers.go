package web

import (
	"bytes"
	"errors"
	"html/template"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"abyss/internal/search"
	"abyss/internal/store"
)

// markdown is the single pipeline for the reader and the editor preview: GFM,
// footnotes and server-side heading IDs, with mermaid fences marked for
// client-side drawing. Raw HTML stays disabled (no html.WithUnsafe()).
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM, extension.Footnote),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
	goldmark.WithRendererOptions(renderer.WithNodeRenderers(
		util.Prioritized(&mermaidRenderer{}, 100),
	)),
)

// renderMarkdown converts a note body. rel is the note path, used to resolve
// relative image sources against the note's own directory.
func renderMarkdown(rel string, body []byte) template.HTML {
	doc := markdown.Parser().Parse(text.NewReader(body))
	rewriteImages(doc, path.Dir(rel))

	var buf bytes.Buffer
	if err := markdown.Renderer().Render(&buf, body, doc); err != nil {
		return template.HTML(template.HTMLEscapeString(string(body)))
	}
	return template.HTML(buf.String())
}

// mermaidRenderer emits mermaid fences as <pre class="mermaid">source</pre> so
// viewer.js can draw them, and leaves every other fence to goldmark.
type mermaidRenderer struct{}

func (m *mermaidRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, m.renderFenced)
}

func (m *mermaidRenderer) renderFenced(w util.BufWriter, source []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
	block := n.(*ast.FencedCodeBlock)
	if !strings.EqualFold(string(block.Language(source)), "mermaid") {
		return defaultFenced(w, source, n, entering)
	}
	if entering {
		_, _ = w.WriteString(`<pre class="mermaid">`)
		for i := range block.Lines().Len() {
			line := block.Lines().At(i)
			_, _ = w.Write(util.EscapeHTML(line.Value(source)))
		}
	} else {
		_, _ = w.WriteString("</pre>\n")
	}
	return ast.WalkContinue, nil
}

// defaultFenced is goldmark's own fenced-code renderer, captured so the
// mermaid hook keeps default output (including language-* classes) for the
// fences it does not own.
var defaultFenced = func() renderer.NodeRendererFunc {
	reg := rendererFuncRegistry{}
	html.NewRenderer().RegisterFuncs(reg)
	return reg[ast.KindFencedCodeBlock]
}()

type rendererFuncRegistry map[ast.NodeKind]renderer.NodeRendererFunc

func (r rendererFuncRegistry) Register(kind ast.NodeKind, fn renderer.NodeRendererFunc) {
	r[kind] = fn
}

// rewriteImages points relative image sources at /files/<dir>/. Absolute,
// scheme, fragment and dot-dot sources are left untouched.
func rewriteImages(doc ast.Node, dir string) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if img, ok := n.(*ast.Image); ok {
			img.Destination = []byte(rewriteImageSrc(dir, string(img.Destination)))
		}
		return ast.WalkContinue, nil
	})
}

func rewriteImageSrc(dir, src string) string {
	if src == "" || strings.HasPrefix(src, "#") || strings.HasPrefix(src, "/") ||
		strings.Contains(src, `\`) || hasDotDotSegment(src) {
		return src
	}
	if u, err := url.Parse(src); err == nil && u.IsAbs() {
		return src
	}
	return path.Join("/files", dir, src)
}

// hasDotDotSegment reports whether src climbs out of the note directory. Only
// a real ".." segment counts; "shot..png" and "a/..b/x.png" stay put.
func hasDotDotSegment(src string) bool {
	for _, seg := range strings.Split(src, "/") {
		if seg == ".." {
			return true
		}
	}
	return false
}

// highlight escapes a search snippet and wraps every query token in <mark>.
// The snippet is escaped piecewise, so note text can never become live HTML.
func highlight(q, snippet string) template.HTML {
	tokens := strings.Fields(q)
	escaped := template.HTMLEscapeString(snippet)
	if len(tokens) == 0 {
		return template.HTML(escaped)
	}
	// Longest first so "ca|cache" matches "cache" whole, not its prefix.
	slices.SortStableFunc(tokens, func(a, b string) int { return len(b) - len(a) })
	parts := make([]string, len(tokens))
	for i, tok := range tokens {
		parts[i] = regexp.QuoteMeta(tok)
	}
	re, err := regexp.Compile("(?i)" + strings.Join(parts, "|"))
	if err != nil {
		return template.HTML(escaped)
	}

	var b strings.Builder
	last := 0
	for _, m := range re.FindAllStringIndex(snippet, -1) {
		b.WriteString(template.HTMLEscapeString(snippet[last:m[0]]))
		b.WriteString("<mark>")
		b.WriteString(template.HTMLEscapeString(snippet[m[0]:m[1]]))
		b.WriteString("</mark>")
		last = m[1]
	}
	b.WriteString(template.HTMLEscapeString(snippet[last:]))
	return template.HTML(b.String())
}

type pageData struct {
	Title  string
	Query  string
	Groups []projectGroup
	Note   *store.Note
	Body   template.HTML
	HasH1  bool
	Hits   []search.Hit

	// Editor and form state.
	Editor    bool
	Rel       string
	BodyText  string
	Updated   string
	Tags      []string
	TagsText  string
	Author    string
	FormTitle string
	Err       string

	// Header sync status.
	SyncAt    string
	SyncState string
	SyncErr   string
}

type projectGroup struct {
	Name  string
	Count int
	Notes []store.Note
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	notes, err := s.Store.List(store.Filter{})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	counts, err := s.Store.Tags()
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	s.renderPage(w, s.index, pageData{Title: "notes", Groups: groupByTag(notes, counts)})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var hits []search.Hit
	if q != "" {
		notes, err := s.Store.List(store.Filter{})
		if err != nil {
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}
		hits = s.searchFn(notes, q, 20)
	}
	s.renderPage(w, s.search, pageData{Title: "search", Query: q, Hits: hits})
}

func (s *Server) handleNote(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	if trimmed, ok := strings.CutSuffix(rel, "/edit"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleEdit(w, r, trimmed)
		return
	}
	if !safeRef(rel) {
		http.NotFound(w, r)
		return
	}
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	if note.Title == "" {
		note.Title = strings.TrimSuffix(path.Base(rel), ".md")
	}
	body := renderMarkdown(note.Rel, note.Body)
	s.renderPage(w, s.view, pageData{
		Title: note.Title,
		Note:  &note,
		Body:  body,
		HasH1: strings.Contains(string(body), "<h1"),
		Query: r.URL.Query().Get("q"),
		Rel:   note.Rel,
	})
}

func (s *Server) handleEdit(w http.ResponseWriter, r *http.Request, rel string) {
	note, err := s.Store.ReadActor(store.Human, rel)
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.renderPage(w, s.editor, pageData{
		Title:    "edit " + note.Title,
		Editor:   true,
		Note:     &note,
		Rel:      note.Rel,
		BodyText: string(note.Body),
		Updated:  note.Updated.Format(time.RFC3339),
		Tags:     s.tagNames(),
	})
}

func (s *Server) handleNewForm(w http.ResponseWriter, r *http.Request) {
	s.renderPage(w, s.newNote, pageData{
		Title:  "new note",
		Editor: true,
		Author: string(store.Human),
		Tags:   s.tagNames(),
	})
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	author := store.Human
	if r.PostFormValue("author") == string(store.Agent) {
		author = store.Agent
	}
	opts := store.CreateOpts{
		Tags:  parseTags(r.PostFormValue("tags")),
		Title: r.PostFormValue("title"),
		Body:  []byte(r.PostFormValue("body")),
		Actor: author,
		Now:   s.Now(),
	}
	note, err := s.Store.Create(opts)
	if errors.Is(err, store.ErrTagsRequired) {
		s.renderPageStatus(w, s.newNote, pageData{
			Title:     "new note",
			Editor:    true,
			Author:    string(author),
			TagsText:  r.PostFormValue("tags"),
			FormTitle: opts.Title,
			BodyText:  string(opts.Body),
			Tags:      s.tagNames(),
			Err:       err.Error(),
		}, http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/n/"+note.Rel+"/edit", http.StatusSeeOther)
}

func (s *Server) handleNotePost(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	if rel == "" {
		http.NotFound(w, r)
		return
	}
	if trimmed, ok := strings.CutSuffix(rel, "/delete"); ok {
		if !safeRef(trimmed) {
			http.NotFound(w, r)
			return
		}
		s.handleDelete(w, r, trimmed)
		return
	}
	if !safeRef(rel) {
		http.NotFound(w, r)
		return
	}
	s.handleSave(w, r, rel)
}

// safeRef rejects anything that is not a repo-relative markdown note path, so
// URL-encoded traversal never reaches the store.
func safeRef(rel string) bool {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) {
		return false
	}
	if !strings.HasSuffix(rel, ".md") {
		return false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func (s *Server) handleSave(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	body := []byte(r.PostFormValue("body"))
	updated, ok := parseUpdated(r.PostFormValue("updated"))
	if !ok {
		http.Error(w, "bad request: updated is missing or not RFC3339", http.StatusBadRequest)
		return
	}
	force := r.PostFormValue("force") != ""

	note, err := s.Store.Update(store.WriteOpts{
		Actor: store.Human, IfUpdated: updated, Force: force,
	}, rel, body)
	if errors.Is(err, store.ErrStale) {
		s.renderConflict(w, rel, r.PostFormValue("updated"), string(body))
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/n/"+note.Rel, http.StatusSeeOther)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request, rel string) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if r.PostFormValue("confirm") == "" {
		http.Error(w, "delete needs confirmation", http.StatusBadRequest)
		return
	}
	updated, ok := parseUpdated(r.PostFormValue("updated"))
	if !ok {
		http.Error(w, "bad request: updated is missing or not RFC3339", http.StatusBadRequest)
		return
	}
	force := r.PostFormValue("force") != ""

	err := s.Store.Delete(store.WriteOpts{
		Actor: store.Human, IfUpdated: updated, Force: force,
	}, rel)
	if errors.Is(err, store.ErrStale) {
		s.renderDeleteConflict(w, rel, r.PostFormValue("updated"))
		return
	}
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	s.Touch()
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	rel := r.PostFormValue("rel")
	if !safeRef(rel) {
		rel = ""
	}
	_, _ = w.Write([]byte(renderMarkdown(rel, []byte(r.PostFormValue("body")))))
}

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	_ = s.runSync(r.Context())
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderConflict(w http.ResponseWriter, rel, rawUpdated, body string) {
	data := pageData{
		Title:    "note changed",
		Rel:      rel,
		BodyText: body,
		Updated:  rawUpdated,
		Err:      "This note changed on disk since you opened it. Copy your text or tick force to overwrite.",
	}
	s.renderPageStatus(w, s.conflict, data, http.StatusConflict)
}

// renderDeleteConflict is the stale-delete page. Its form targets the delete
// route (not save) and requires force, so "delete anyway" never writes a body.
func (s *Server) renderDeleteConflict(w http.ResponseWriter, rel, rawUpdated string) {
	data := pageData{
		Title:   "note changed",
		Rel:     rel,
		Updated: rawUpdated,
		Err:     "This note changed on disk since you opened it. Deleting anyway discards the version on disk.",
	}
	s.renderPageStatus(w, s.deleteConflict, data, http.StatusConflict)
}

func parseUpdated(v string) (time.Time, bool) {
	if v == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

func (s *Server) tagNames() []string {
	counts, err := s.Store.Tags()
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(counts))
	for _, pc := range counts {
		names = append(names, pc.Tag)
	}
	slices.Sort(names)
	return names
}

func (s *Server) renderPage(w http.ResponseWriter, tmpl *template.Template, data pageData) {
	s.renderPageStatus(w, tmpl, data, 0)
}

func (s *Server) renderPageStatus(w http.ResponseWriter, tmpl *template.Template, data pageData, status int) {
	at, state, errText := s.syncStatus()
	if !at.IsZero() {
		data.SyncAt = at.Format("2006-01-02 15:04")
	}
	data.SyncState = state
	data.SyncErr = errText

	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if status != 0 {
		w.WriteHeader(status)
	}
	_, _ = buf.WriteTo(w)
}

// groupByTag groups notes by their first tag, newest first inside each group.
// A note with several tags appears in the group of its first tag only.
func groupByTag(notes []store.Note, counts []store.TagCount) []projectGroup {
	byName := make(map[string][]store.Note)
	for _, n := range notes {
		name := "(untagged)"
		if len(n.Tags) > 0 {
			name = n.Tags[0]
		}
		byName[name] = append(byName[name], n)
	}

	known := make(map[string]int, len(counts))
	for _, pc := range counts {
		known[pc.Tag] = pc.Count
	}

	groups := make([]projectGroup, 0, len(byName))
	for name, ns := range byName {
		slices.SortFunc(ns, func(a, b store.Note) int {
			if c := b.Updated.Compare(a.Updated); c != 0 {
				return c
			}
			return strings.Compare(a.Rel, b.Rel)
		})
		count, ok := known[name]
		if !ok {
			count = len(ns)
		}
		groups = append(groups, projectGroup{Name: name, Count: count, Notes: ns})
	}

	slices.SortFunc(groups, func(a, b projectGroup) int {
		if a.Count != b.Count {
			return b.Count - a.Count
		}
		return strings.Compare(a.Name, b.Name)
	})
	return groups
}

// parseTags splits a comma-separated form value; canonicalization happens in
// the store.
func parseTags(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if v := strings.TrimSpace(p); v != "" {
			out = append(out, v)
		}
	}
	return out
}
