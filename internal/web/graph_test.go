package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func containsString(s, want string) bool { return strings.Contains(s, want) }

func TestGraphJSONIsBipartiteAndDeduped(t *testing.T) {
	n1 := testNote("human/2026/12/a.md", "alpha", "A", "x")
	n1.Tags = []string{"alpha", "beta"}
	n2 := testNote("agent/2026/12/b.md", "beta", "B", "x")
	h := newTestServer(n1, n2).Handler()

	rec := do(t, h, http.MethodGet, "/graph.json", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var data graphData
	if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Nodes) != 4 { // two notes, two tags
		t.Fatalf("nodes = %d, want 4 (%+v)", len(data.Nodes), data.Nodes)
	}
	if len(data.Links) != 3 { // a-alpha, a-beta, b-beta
		t.Fatalf("links = %d, want 3 (%+v)", len(data.Links), data.Links)
	}
	kinds := map[string]int{}
	for _, n := range data.Nodes {
		kinds[n.Kind]++
	}
	if kinds["note"] != 2 || kinds["tag"] != 2 {
		t.Fatalf("kinds = %+v", kinds)
	}
}

func TestGraphPageHooksAndNav(t *testing.T) {
	h := newTestServer().Handler()
	rec := do(t, h, http.MethodGet, "/graph", "", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`id="graph-canvas"`, `id="graph-save"`, `href="/graph"`} {
		if !containsString(body, want) {
			t.Errorf("graph page missing %s", want)
		}
	}
}
