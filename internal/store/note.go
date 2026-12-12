package store

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Slug lowercases title and turns every non-alphanumeric run into one "-".
// Empty or all-symbol titles become "note"; the result is at most 60 chars.
func Slug(title string) string {
	s := sanitize(title, false)
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	if s == "" {
		return "note"
	}
	return s
}

// CanonicalProject lowercases and normalizes a project name. The result keeps
// only [a-z0-9._-], collapses runs, is at most 64 chars, and must be non-empty.
func CanonicalProject(s string) (string, error) {
	p := sanitize(s, true)
	if len(p) > 64 {
		p = strings.Trim(p[:64], "-")
	}
	if p == "" {
		return "", ErrProjectRequired
	}
	return p, nil
}

func sanitize(s string, keepDots bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if keepDots && (r == '.' || r == '_' || r == '-') {
			ok = true
		}
		if ok {
			b.WriteRune(r)
			continue
		}
		if v := b.String(); v != "" && !strings.HasSuffix(v, "-") {
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// RelPath builds <actor>/YYYY/MM/YYYY-MM-DD-<slug>.md.
func RelPath(a Actor, now time.Time, slug string) string {
	return fmt.Sprintf("%s/%s/%s-%s.md", a, now.Format("2006/01"), now.Format("2006-01-02"), Slug(slug))
}

// Parse reads a note. Only a leading "---" block is frontmatter; the body is
// kept byte-exact. A missing or empty project is accepted for legacy notes.
func Parse(rel string, data []byte) (Note, error) {
	rel = filepath.ToSlash(rel)
	n := Note{Rel: rel, Body: data, Author: actorFromRel(rel)}

	if fm, body, ok := splitFrontmatter(data); ok {
		var raw struct {
			Project string `yaml:"project"`
			Title   string `yaml:"title"`
			Created string `yaml:"created"`
			Updated string `yaml:"updated"`
		}
		if err := yaml.Unmarshal(fm, &raw); err != nil {
			return Note{}, fmt.Errorf("store: frontmatter: %w", err)
		}
		n.Project = raw.Project
		n.Title = raw.Title
		n.Body = body
		created, err := parseTimeField("created", raw.Created)
		if err != nil {
			return Note{}, err
		}
		updated, err := parseTimeField("updated", raw.Updated)
		if err != nil {
			return Note{}, err
		}
		n.Created, n.Updated = created, updated
	}

	if n.Title == "" {
		n.Title = headingTitle(n.Body)
	}
	if n.Title == "" {
		n.Title = slugFromRel(n.Rel)
	}
	return n, nil
}

// Format renders the leading frontmatter block followed by the body.
func (n Note) Format() []byte {
	var raw struct {
		Project string `yaml:"project"`
		Title   string `yaml:"title,omitempty"`
		Created string `yaml:"created,omitempty"`
		Updated string `yaml:"updated,omitempty"`
	}
	raw.Project = n.Project
	raw.Title = n.Title
	if !n.Created.IsZero() {
		raw.Created = n.Created.Format(time.RFC3339)
	}
	if !n.Updated.IsZero() {
		raw.Updated = n.Updated.Format(time.RFC3339)
	}
	out, err := yaml.Marshal(raw)
	if err != nil {
		return n.Body
	}
	var b bytes.Buffer
	b.WriteString("---\n")
	b.Write(out)
	b.WriteString("---\n")
	b.Write(n.Body)
	return b.Bytes()
}

func splitFrontmatter(data []byte) (fm, body []byte, ok bool) {
	if !bytes.HasPrefix(data, []byte("---\n")) {
		return nil, nil, false
	}
	rest := data[len("---\n"):]
	for pos := 0; pos <= len(rest); {
		i := bytes.IndexByte(rest[pos:], '\n')
		line := rest[pos:]
		next := len(rest)
		if i >= 0 {
			line = rest[pos : pos+i]
			next = pos + i + 1
		}
		if string(bytes.TrimSuffix(line, []byte("\r"))) == "---" {
			return rest[:pos], rest[next:], true
		}
		if i < 0 {
			break
		}
		pos = next
	}
	return nil, nil, false
}

func parseTimeField(field, value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("store: %s: %w", field, err)
	}
	return t, nil
}

func headingTitle(body []byte) string {
	for _, line := range bytes.Split(body, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if bytes.HasPrefix(line, []byte("# ")) {
			return strings.TrimSpace(string(line[2:]))
		}
	}
	return ""
}

func slugFromRel(rel string) string {
	base := strings.TrimSuffix(filepath.Base(rel), ".md")
	if len(base) > 11 && base[4] == '-' && base[7] == '-' && base[10] == '-' {
		base = base[11:]
	}
	if base == "" {
		return "note"
	}
	return base
}

func actorFromRel(rel string) Actor {
	if strings.HasPrefix(rel, "human/") {
		return Human
	}
	return Agent
}
