# Pin Notes Design

## Intent
Users forget exact note titles/keywords; let them pin notes from the home list and revisit them on a dedicated page.

## Shape
- Extend `~/.config/abyss/pins.json` (app state) to `{"tags":[...],"notes":[rel,...]}` preserving existing tag pins.
- Home note rows get a pin toggle button (`POST /pin-note`, redirect to safe local `next`). Pinned rows show filled/`aria-pressed="true"` state.
- New `GET /pins` page lists pinned notes in pin order, using the shared note list; missing/deleted notes are skipped. Unpin works from the same page.
- Sidebar adds a `pins` link for public notes.
- Update README/SKILL docs and tests.
