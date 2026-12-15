# Agent CLI trio: append, brief, changes — design

> Tiga perintah CLI baru untuk agent: `abyss append` menambah isi note tanpa
> menulis ulang body, `abyss brief` memberi ringkasan hemat konteks, dan
> `abyss changes` mendaftar note yang berubah sejak waktu tertentu.

## Goals

- Agent bisa menambah section ke note yang ada tanpa membaca lalu mengirim ulang
  seluruh body; `--if-updated` dan `--force` tetap tersedia.
- Agent bisa melihat metadata, summary, dan heading tiap note sebelum memilih
  note untuk `abyss read`.
- Agent bisa melanjutkan sesi dengan melihat note yang ditambah/diubah/dihapus
  sejak timestamp atau durasi tertentu.

## Non-goals

- Tidak mengubah `abyss edit`, `abyss context`, atau format note.
- Tidak menambah web UI, MCP, atau auto-sync.
- Tidak mengubah file wiring bersama (`internal/cli/cli.go`, `help.go`,
  `README.md`, `internal/cli/SKILL.md`) dari worker; lead yang menggabungkan.

## Feature 1: `abyss append`

`abyss append <ref> [--file -] [--if-updated RFC3339] [--force] [--author agent|human] [--allow-human-write]`

- Store: `func (s *Store) Append(w WriteOpts, ref string, addition []byte) (Note, error)`.
- Menolak addition kosong/whitespace. Lock git, resolve ref, cek izin actor,
  baca note, cek stale, lalu tulis body lama + separator + addition.
- Separator: body kosong → addition apa adanya; body tidak kosong dan belum
  berakhir newline → `\n\n`; berakhir satu newline → tambah `\n`; sudah diakhiri
  baris kosong (`\n\n`) → tanpa tambahan. Addition tidak diubah.
- Update `updated` UTC, commit `note: append <rel>`, tag/title/Extra tidak berubah.
- CLI membaca body lewat `readBody`, mewajibkan sumber body (seperti `edit`),
  mengisi `IfUpdated` dari note saat ini bila flag tidak diberikan agar race
  antara read dan input tertangkap.

## Feature 2: `abyss brief`

`abyss brief [--tag T] [--limit N] [--json] [query...]`

- Pilih note: filter tag (canonical) bila ada; bila query ada pakai ranking
  `search.Query`; tanpa query urut `Updated` desc lalu `Rel` asc.
- Default limit 20; `--limit 0` tanpa batas; negatif/non-integer exit 2.
- `Brief` berisi `rel`, `title`, `tags`, `updated`, `summary`, `headings`.
  - `summary`: blockquote pertama di luar code fence, baris `>` digabung spasi,
    maksimal 240 rune.
  - `headings`: baris ATX heading (`#`..`###### `) di luar code fence, teks
    heading utuh dengan prefix `#`, urut kemunculan.
- Output teks TSV satu baris per note:
  `rel<TAB>title<TAB>tags<TAB>updated<TAB>summary<TAB>headings`, semua kolom
  lewat `oneLine`; tag dipisah koma, heading dipisah ` | `.
- Output JSON array objek field di atas; kosong = `[]`.

## Feature 3: `abyss changes`

`abyss changes --since <RFC3339|YYYY-MM-DD|duration> [--json]`

- `--since` wajib. Terima RFC3339, tanggal `YYYY-MM-DD` (UTC midnight), dan
  durasi `time.ParseDuration` ditambah suffix `d` (24h) dan `w` (7d). Durasi
  dihitung mundur dari `nowFunc()`; nol/negatif/format salah = exit 2.
- Gitx: `type Change struct { Status, Rel, Commit string; Date time.Time; Subject string }`
  dan `func (r *Repo) Changes(since time.Time) ([]Change, error)`.
- Ambil commit `HEAD` dengan committer date >= since, `--no-renames
  --name-status`, hanya path `human/` atau `agent/` berakhiran `.md`. Urutan
  commit terbaru dulu, urutan path dari git. Tanpa HEAD → slice kosong tanpa
  error.
- Output teks TSV: `status<TAB>rel<TAB>commit<TAB>date<TAB>subject` (commit
  short hash, date RFC3339 UTC, subject lewat `oneLine`).
- Output JSON array `{status, rel, commit, date, subject}`; kosong = `[]`.

## Constraints

- Go stdlib dan dependensi yang ada saja; TDD; tanpa file wiring bersama di
  worker; commit di branch `orch/<slug>`, jangan push.
