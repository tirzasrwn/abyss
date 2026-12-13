package web

import (
	"encoding/json"
	"net/http"
	"sort"

	"abyss/internal/store"
)

type graphNode struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Rel    string `json:"rel,omitempty"`
	Author string `json:"author,omitempty"`
	Count  int    `json:"count,omitempty"`
}

type graphLink struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

type graphData struct {
	Nodes     []graphNode `json:"nodes"`
	Links     []graphLink `json:"links"`
	Truncated bool        `json:"truncated,omitempty"`
}

// buildGraph makes a bipartite note–tag graph from the notes themselves; there
// is no stored graph and no schema change.
func buildGraph(notes []store.Note) graphData {
	counts := map[string]int{}
	for _, n := range notes {
		for _, tag := range n.Tags {
			counts[tag]++
		}
	}
	data := graphData{Nodes: make([]graphNode, 0, len(notes)+len(counts))}
	for _, n := range notes {
		data.Nodes = append(data.Nodes, graphNode{
			ID: "note:" + n.Rel, Kind: "note", Label: n.Title,
			Rel: n.Rel, Author: string(n.Author),
		})
	}
	tags := make([]string, 0, len(counts))
	for tag := range counts {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	for _, tag := range tags {
		data.Nodes = append(data.Nodes, graphNode{
			ID: "tag:" + tag, Kind: "tag", Label: tag, Count: counts[tag],
		})
	}
	for _, n := range notes {
		seen := map[string]bool{}
		for _, tag := range n.Tags {
			if seen[tag] {
				continue
			}
			seen[tag] = true
			data.Links = append(data.Links, graphLink{
				Source: "note:" + n.Rel, Target: "tag:" + tag,
			})
		}
	}
	return data
}

func (s *Server) handleGraph(w http.ResponseWriter, r *http.Request) {
	_, raw := parseAuthor(r)
	s.renderPage(w, r, s.graph, pageData{Title: "graph", AuthorFilter: raw, Nav: "graph", NewNote: true})
}

func (s *Server) handleGraphJSON(w http.ResponseWriter, r *http.Request) {
	author, _ := parseAuthor(r)
	notes, err := s.Store.List(store.Filter{Author: author})
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	data := buildGraph(notes)
	if len(data.Nodes) > 2000 {
		data = graphData{Truncated: true}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(data)
}
