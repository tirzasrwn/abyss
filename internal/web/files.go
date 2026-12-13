package web

import (
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// fileContentTypes is the read-only /files/ whitelist. Markdown notes are not
// on it: they are read through the note route, never served raw.
var fileContentTypes = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".svg":  "image/svg+xml",
	".pdf":  "application/pdf",
	".txt":  "text/plain; charset=utf-8",
	".csv":  "text/csv; charset=utf-8",
	".json": "application/json",
}

// safeFileRef applies the same traversal rules as safeRef and requires a
// whitelisted extension. It returns the content type to serve.
func safeFileRef(rel string) (string, bool) {
	if rel == "" || strings.HasPrefix(rel, "/") || strings.Contains(rel, `\`) {
		return "", false
	}
	if !strings.HasPrefix(rel, "human/") && !strings.HasPrefix(rel, "agent/") {
		return "", false
	}
	for _, seg := range strings.Split(rel, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	ct, ok := fileContentTypes[strings.ToLower(path.Ext(rel))]
	return ct, ok
}

// handleFiles serves note images and attachments from the repo. It is
// read-only, has no directory listing, and sets an explicit content type from
// the whitelist so a stored file can never be sniffed into script. Symlinks
// that resolve outside the repo are refused.
func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	rel := r.PathValue("path")
	ct, ok := safeFileRef(rel)
	if !ok || s.Repo == nil || s.Repo.Dir == "" {
		http.NotFound(w, r)
		return
	}
	p, err := repoFile(s.Repo.Dir, rel)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(p)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}

	h := w.Header()
	h.Set("Content-Type", ct)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=60")
	if ct == "image/svg+xml" {
		h.Set("Content-Security-Policy", "default-src 'none'")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// repoFile resolves rel inside root and refuses a symlink that escapes the
// repo, so a committed link cannot read files outside the clone.
func repoFile(root, rel string) (string, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	p, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", err
	}
	if p != root && !strings.HasPrefix(p, root+string(filepath.Separator)) {
		return "", fs.ErrNotExist
	}
	if info, err := os.Stat(p); err != nil || info.IsDir() {
		return "", fs.ErrNotExist
	}
	return p, nil
}
