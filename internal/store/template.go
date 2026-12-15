package store

import (
	"fmt"
	"strings"
	"time"
)

type noteTemplate struct {
	name string
	body string
}

// templates is the fixed, documented order shown by TemplateNames and CLI help.
var templates = []noteTemplate{
	{
		name: "insiden",
		body: `# {{title}}

Tanggal: {{date}}
Status: investigasi

## Ringkasan

## Dampak

## Timeline

## Penyebab

## Perbaikan

## Pencegahan
`,
	},
	{
		name: "laporan",
		body: `# {{title}}

Tanggal: {{date}}

## Ringkasan

## Temuan

## Keputusan

## Langkah Berikutnya
`,
	},
	{
		name: "cheatsheet",
		body: `# {{title}}

Tanggal: {{date}}

## Perintah

## Catatan
`,
	},
	{
		name: "brd",
		body: `# {{title}}

Tanggal: {{date}}

## Latar Belakang

## Tujuan

## Ruang Lingkup

## Kebutuhan

## Risiko
`,
	},
}

// TemplateNames returns built-in template names in their fixed documented order.
func TemplateNames() []string {
	names := make([]string, len(templates))
	for i, tpl := range templates {
		names[i] = tpl.name
	}
	return names
}

// RenderTemplate returns the body for a built-in template with {{title}} and
// {{date}} substituted. now's date is formatted as YYYY-MM-DD.
func RenderTemplate(name, title string, now time.Time) ([]byte, error) {
	for _, tpl := range templates {
		if tpl.name != name {
			continue
		}
		body := strings.ReplaceAll(tpl.body, "{{title}}", strings.TrimSpace(title))
		body = strings.ReplaceAll(body, "{{date}}", now.Format("2006-01-02"))
		return []byte(body), nil
	}
	return nil, fmt.Errorf("template: unknown template %q (available: %s)", name, strings.Join(TemplateNames(), ", "))
}
