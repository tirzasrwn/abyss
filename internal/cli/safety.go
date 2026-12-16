package cli

import (
	"bytes"
	"strings"
)

// hasLeadingFrontmatter reports whether body starts, after an optional UTF-8
// BOM and blank lines, with a frontmatter delimiter line.
func hasLeadingFrontmatter(body []byte) bool {
	data := body
	for len(data) > 0 {
		line, rest, found := bytes.Cut(data, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		line = bytes.TrimSpace(line)
		line = bytes.TrimPrefix(line, []byte("\xef\xbb\xbf"))
		if len(line) == 0 {
			if !found {
				return false
			}
			data = rest
			continue
		}
		return string(line) == "---"
	}
	return false
}

// splitTagList flattens repeated or comma-separated tag flag values.
func splitTagList(vals []string) []string {
	var out []string
	for _, v := range vals {
		for _, part := range strings.Split(v, ",") {
			if t := strings.TrimSpace(part); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// appendLinksSection adds a trailing "## Lihat juga" list to a note body.
func appendLinksSection(body []byte, entries []string) []byte {
	if len(entries) == 0 {
		return body
	}
	var sep string
	switch {
	case len(body) == 0:
	case bytes.HasSuffix(body, []byte("\n\n")):
	case bytes.HasSuffix(body, []byte("\n")):
		sep = "\n"
	default:
		sep = "\n\n"
	}
	var b bytes.Buffer
	b.Write(body)
	b.WriteString(sep)
	b.WriteString("## Lihat juga\n\n")
	for _, v := range entries {
		b.WriteString("- ")
		b.WriteString(v)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func tagsLabel(tags []string) string {
	if len(tags) == 0 {
		return "(none)"
	}
	return strings.Join(tags, ",")
}
