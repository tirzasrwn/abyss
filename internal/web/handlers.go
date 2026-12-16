package web

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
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
	Title string
	Query string
	Notes []store.Note
	// Home strip pins, in pin order; TagCounts is already ordered
	// pinned-first and capped to MaxHomeTags.
	PinnedTags []string
	PinnedRels []string
	PinLimit   int
	TagCounts  []store.TagCount
	Page       int
	Per        int
	Total      int
	PageCount  int
	PrevPage   int
	NextPage   int
	Pages      []pageItem
	Tag        string
	Note       *store.Note
	// NotePage marks the public note reader; only that page gets the 50vh
	// overscroll padding and TOC chrome. History and diff pages also carry
	// Note data but are ordinary scrolling pages.
	NotePage  bool
	Body      template.HTML
	HasH1     bool
	Hits      []search.Hit
	Backlinks []store.Note
	Related   []search.RelatedHit

	// Editor and form state.
	Editor    bool
	Vault     bool
	VaultView string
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

	// Author filter: "" is all, otherwise the raw valid value (agent|human).
	AuthorFilter string
	// Root is the notes repo path, so the viewer can show a note's full path.
	Root string
	// Self is the current request URI, used to rebuild filter links.
	Self string
	// Nav is the active sidebar section: notes, tags, graph or search.
	Nav string
	// NewNote shows the top-bar create button on list pages only.
	NewNote bool

	// Note history and diff views.
	Commits []historyCommitView
	Diff    []diffLine
	Rev     string
}

// HasPin reports whether tag is currently pinned, for the home strip's pin
// buttons and their filled state.
func (p pageData) HasPin(tag string) bool {
	for _, t := range p.PinnedTags {
		if t == tag {
			return true
		}
	}
	return false
}

// HasNotePin reports whether the note row is currently pinned.
func (p pageData) HasNotePin(rel string) bool {
	for _, r := range p.PinnedRels {
		if r == rel {
			return true
		}
	}
	return false
}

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

func (s *Server) handleSync(w http.ResponseWriter, r *http.Request) {
	_ = s.runSync(r.Context())
	next := "/"
	if err := r.ParseForm(); err == nil {
		if v := r.PostFormValue("next"); strings.HasPrefix(v, "/") && !strings.HasPrefix(v, "//") {
			next = v
		}
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// parseAuthor reads ?author. Only agent and human filter; anything else,
// including empty, means all authors.
func parseAuthor(r *http.Request) (store.Actor, string) {
	v := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("author")))
	switch v {
	case string(store.Agent), string(store.Human):
		return store.Actor(v), v
	}
	return "", ""
}

func (s *Server) renderConflict(w http.ResponseWriter, r *http.Request, rel, rawUpdated, body string) {
	data := pageData{
		Title:    "note changed",
		Rel:      rel,
		BodyText: body,
		Updated:  rawUpdated,
		Err:      "This note changed on disk since you opened it. Copy your text or tick force to overwrite.",
	}
	s.renderPageStatus(w, r, s.conflict, data, http.StatusConflict)
}

// renderDeleteConflict is the stale-delete page. Its form targets the delete
// route (not save) and requires force, so "delete anyway" never writes a body.

func (s *Server) renderDeleteConflict(w http.ResponseWriter, r *http.Request, rel, rawUpdated string) {
	data := pageData{
		Title:   "note changed",
		Rel:     rel,
		Updated: rawUpdated,
		Err:     "This note changed on disk since you opened it. Deleting anyway discards the version on disk.",
	}
	s.renderPageStatus(w, r, s.deleteConflict, data, http.StatusConflict)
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

// authorURL returns base with its author parameter replaced; empty author
// means all and drops the parameter.
func authorURL(base, author string) string {
	u, err := url.Parse(base)
	if err != nil {
		return base
	}
	q := u.Query()
	q.Del("author")
	if author != "" {
		q.Set("author", author)
	}
	u.RawQuery = q.Encode()
	return u.RequestURI()
}

// pageItem is one cell of the numbered pager: a page number or a gap marker.
type pageItem struct {
	N       int
	Gap     bool
	Current bool
}

// pageItems builds the numbered window: first and last page, the current page
// with one neighbour on each side, and an ellipsis wherever pages are skipped.
func pageItems(page, count int) []pageItem {
	if count <= 7 {
		out := make([]pageItem, 0, count)
		for i := 1; i <= count; i++ {
			out = append(out, pageItem{N: i, Current: i == page})
		}
		return out
	}
	var nums []int
	switch {
	case page <= 4:
		nums = []int{1, 2, 3, 4, 5, count}
	case page >= count-3:
		nums = []int{1, count - 4, count - 3, count - 2, count - 1, count}
	default:
		nums = []int{1, page - 1, page, page + 1, count}
	}
	out := make([]pageItem, 0, len(nums)+2)
	for i, n := range nums {
		if i > 0 && n-nums[i-1] > 1 {
			out = append(out, pageItem{Gap: true})
		}
		out = append(out, pageItem{N: n, Current: n == page})
	}
	return out
}

func (s *Server) renderPage(w http.ResponseWriter, r *http.Request, tmpl *template.Template, data pageData) {
	s.renderPageStatus(w, r, tmpl, data, 0)
}

// renderPageStatus records the request URI so shared templates can rebuild a
// link with a different author filter.
func (s *Server) renderPageStatus(w http.ResponseWriter, r *http.Request, tmpl *template.Template, data pageData, status int) {
	data.Self = r.URL.RequestURI()
	data.Root = s.Cfg.Clone
	if data.PinnedRels == nil {
		data.PinnedRels = s.readNotePins()
	}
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

// parseTags splits a comma-separated form value. Canonicalization happens in
// the store on write.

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
