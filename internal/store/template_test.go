package store

import (
	"strings"
	"testing"
	"time"
)

func TestTemplateNames(t *testing.T) {
	got := TemplateNames()
	want := []string{"insiden", "laporan", "cheatsheet", "brd"}
	if len(got) != len(want) {
		t.Fatalf("TemplateNames() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("TemplateNames() = %v, want %v", got, want)
		}
	}
}

func TestRenderTemplateAllBuiltIns(t *testing.T) {
	now := time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC)
	for _, name := range TemplateNames() {
		body, err := RenderTemplate(name, "Judul Uji", now)
		if err != nil {
			t.Fatalf("RenderTemplate(%q): %v", name, err)
		}
		s := string(body)
		if !strings.HasPrefix(s, "# Judul Uji\n") {
			t.Errorf("%s: missing H1 with title: %q", name, s)
		}
		if !strings.Contains(s, "2026-12-15") {
			t.Errorf("%s: missing date: %q", name, s)
		}
		if !strings.Contains(s, "\n## ") {
			t.Errorf("%s: missing section headings: %q", name, s)
		}
		if strings.Contains(s, "{{") {
			t.Errorf("%s: placeholder left in body: %q", name, s)
		}
	}
}

func TestRenderTemplateUnknown(t *testing.T) {
	_, err := RenderTemplate("nope", "Judul", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("RenderTemplate(unknown) succeeded")
	}
	msg := err.Error()
	for _, want := range append([]string{"nope"}, TemplateNames()...) {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q missing %q", msg, want)
		}
	}
}

func TestRenderTemplateEmptyTitle(t *testing.T) {
	body, err := RenderTemplate("laporan", "", time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("RenderTemplate empty title: %v", err)
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		t.Fatalf("empty body: %q", body)
	}
}
