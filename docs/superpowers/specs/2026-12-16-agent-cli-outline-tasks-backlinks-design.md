# Agent CLI trio 2: outline, tasks, backlinks — design

> Tiga perintah CLI agent baru: `abyss outline` + `read --section/--lines`
> untuk membaca potongan note besar, `abyss tasks` untuk ekstrak checkbox
> lintas note, dan `abyss backlinks` untuk melihat note yang merujuk target.

## Goals

- Agent bisa melihat heading + nomor baris lalu membaca hanya section/rentang
  baris yang dibutuhkan, tanpa memuat seluruh body note panjang.
- Agent bisa mendaftar checkbox `- [ ]` / `- [x]` lintas note untuk melihat
  kerja yang belum selesai.
- Agent bisa melihat backlinks (note lain yang menyebut rel target), setara
  panel backlinks di web.

## Non-goals

- Tidak mengubah format frontmatter, search, atau web UI.
- Tidak menambah syntax link baru.
- Worker tidak menyentuh file wiring bersama (`internal/cli/cli.go`,
  `internal/cli/help.go`, `README.md`, `internal/cli/SKILL.md`, `PRD.md`);
  lead yang menggabungkan.

## Feature 1: `abyss outline` + `abyss read` slices

`abyss outline <ref> [--json]`

- `internal/search/outline.go`:
  ```go
  type Heading struct {
      Level int    `json:"level"`
      Text  string `json:"text"`
      Line  int    `json:"line"` // 1-based body line (frontmatter excluded)
  }
  func Outline(body []byte) []Heading
  ```
- Parser ATX heading (`# `..`###### `) di luar fenced code block (reuse
  `fenceState` di `internal/search/brief.go`), urut dokumen. `Text` = isi
  heading tanpa leading `#` dan spasi, trimmed.
- Output teks TSV: `line<TAB>level<TAB>text` lewat `oneLine`. JSON array
  `{line,level,text}`; kosong `[]`.
- `cmdOutline(args, stdout, stderr) int` di `internal/cli/outline_cmd.go`;
  tepat satu `<ref>`, flag `--json`; baca note via `e.st.ReadActor`, error rc1.

`abyss read <ref> [--lines A-B | --section "Heading"]`

- `read` tanpa flag tetap mencetak file raw byte-exact (frontmatter included).
- `--lines A-B`: 1-based body line (frontmatter excluded), inklusif; `A,B`
  positif, `B>=A`; `B` di-clamp ke jumlah baris; `A` melewati akhir → output
  kosong rc0; format salah → usage rc2.
- `--section "Heading"`: cari heading pertama yang `Text`-nya sama
  case-insensitive; tidak ketemu → fail rc1. Output body mulai baris heading
  itu sampai sebelum heading berikutnya dengan `Level <= Level` target (atau
  EOF), termasuk baris heading; tanpa frontmatter.
- `--lines` dan `--section` bersamaan → usage rc2.
- Implementasi helper di `internal/cli/read_slice.go`; `cmdRead` di
  `internal/cli/commands.go` diperluas untuk memanggil helper ini (satu-satunya
  file existing yang boleh disentuh worker ini).

## Feature 2: `abyss tasks`

`abyss tasks [--tag T] [--open | --done] [--json]`

- `internal/search/tasks.go`:
  ```go
  type Task struct {
      Note store.Note
      Line int    // 1-based body line
      Done bool
      Text string
  }
  func Tasks(notes []store.Note) []Task
  ```
- Baris task: indentasi opsional, marker `-`, `*`, atau `+`, spasi, `[ ]`
  (open) atau `[x]`/`[X]` (done), spasi opsional, teks trimmed. Abaikan baris
  di dalam fenced code block (pakai `fenceState`).
- Urutan: urutan note dari `store.List` (rel asc), lalu baris dokumen.
- CLI `cmdtasks` di `internal/cli/tasks_cmd.go`: value `tag`, bool `json`,
  `open`, `done`; tanpa posisi arg. Default semua task; `--open` hanya open;
  `--done` hanya done; keduanya bersamaan usage rc2. Tag canonical invalid rc2.
- Output teks TSV: `state<TAB>rel<TAB>line<TAB>text` (`state` = `open`/`done`,
  semua kolom `oneLine`). JSON array `{state,rel,line,text}`; kosong `[]`.

## Feature 3: `abyss backlinks`

`abyss backlinks <ref> [--json]`

- `internal/search/backlinks.go`:
  ```go
  func Backlinks(notes []store.Note, target store.Note) []store.Note
  ```
  Kembalikan note lain (bukan `target.Rel`) yang `Body`-nya mengandung string
  `target.Rel` persis, urut `Rel` asc. Sama dengan logika panel web.
- CLI `cmdBacklinks` di `internal/cli/backlinks_cmd.go`: satu posisi `<ref>`,
  bool `json`; baca target via `e.st.ReadActor(store.Human, ref)` (error rc1).
- Output teks TSV: `rel<TAB>tags<TAB>title` (seperti `ls`, semua `oneLine`).
  JSON array `{rel,title,tags}` dengan `tags` non-nil; kosong `[]`.

## Constraints

- Go stdlib + dependensi existing; TDD; tanpa perubahan shared wiring dari
  worker; commit di branch `orch/<slug>`, jangan push.
