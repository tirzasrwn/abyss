# Abyss: Product Requirements Document

**Status:** Draft v0.5
**Language:** Go (idiomatic)

---

## 1. Overview

Abyss is a markdown note app shared by a human and an AI agent. It has two interfaces over one set of notes:

- **Web UI** for the human.
- **CLI** for the agent.

Notes are stored in a single git repository over HTTPS. The main purpose is persistent project memory: an agent saves useful context while working, and a later session finds it again with fuzzy search instead of starting from zero.

## 2. Goals and Non-Goals

### Goals
- Let an agent save and retrieve project context across sessions.
- Give the human a comfortable way to read, edit, and search all notes.
- Keep agent notes and human notes separate, with clear permission rules.
- Store everything as plain markdown in git, so the data is portable and has no lock-in.
- Ship an agent skill (`SKILL.md`) so the agent knows how to use Abyss.

### Non-Goals (v1)
- Hosted or multi-user deployment.
- Real-time collaboration.
- Mobile app.
- Rich-text (WYSIWYG) editor.
- Login or authentication on the web UI (it is local only).

## 3. Users

| User | Interface | Needs |
|---|---|---|
| Human | Web UI (local) | Browse, edit, and search all notes |
| AI agent (opencode) | CLI, guided by `SKILL.md` | Save findings, search past context, read human notes |

## 4. Architecture

```mermaid
flowchart LR
    Human([Human]) --> Web["Web UI<br/>(localhost, server-rendered)"]
    Agent([opencode agent]) --> Skill[SKILL.md] --> CLI[abyss CLI]
    Web --> Core["Core package<br/>notes, search, git sync"]
    CLI --> Core
    Cfg[/"~/.config/abyss/config<br/>remote, API key, author name"/] --> Core
    Core --- Clone["Local clone<br/>~/.local/share/abyss"]
    Core <-->|HTTPS| Remote[(GitHub / GitLab)]
    Clone --- H["human/"]
    Clone --- A["agent/"]
```

The CLI and the web UI share one core package, so behavior stays consistent across both.

## 5. Functional Requirements

### FR1: Storage
- A single git repository holds all notes as markdown files.
- Git is accessed over HTTPS. The username and API key (used as the password) are read from the global config at `~/.config/abyss/config`.
- The local clone lives at `~/.local/share/abyss` by default (overridable in the config).
- Two top-level folders separate authorship: `human/` and `agent/`.
- Notes are organized by date, for example `agent/2026/12/2026-12-12-<slug>.md`.
- Every note has at least one required tag in its frontmatter `tags:` list, so fuzzy search can retrieve all context for a topic.
- GitHub and GitLab are the target providers.

### FR2: Permissions

| Actor | `human/` | `agent/` |
|---|---|---|
| Human (web UI) | read and write | read and write |
| Agent (CLI) | **read only** | read and write |

- The CLI itself refuses agent writes to `human/`. This does not rely on instructions alone.
- The agent may edit a human note only when the human explicitly asks it to, through an explicit approval flag.
- The agent may delete a note only if the note is tracked by git, so it can always be recovered from history. Untracked notes cannot be deleted by the agent.

### FR3: CLI (agent)
- Create, read, update, list, and delete notes in `agent/`, within the rules in FR2.
- Read-only access to `human/`.
- `search <query>`: fuzzy search over the full content of all notes.
- `context <tag>`: return the notes carrying a tag, newest first. This is a convenience over search; manual search remains available.
- `sync`: manual pull and push.
- Output is easy for an agent to parse.

### FR4: Web UI (human)
- Runs locally (for example `abyss serve`), bound to `localhost`, server-rendered by Go, with no login.
- Browse and render markdown notes.
- Create and edit notes, including agent notes.
- Fuzzy search across all notes.
- Manual sync control, in addition to automatic sync.
- Themes from [Catppuccin](https://catppuccin.com/palette/): **Latte** for light mode and **Macchiato** for dark mode.

### FR5: Fuzzy Search
- Searches the full content of every note, human and agent.
- Available in both the CLI and the web UI.

### FR6: Sync
- Every write is committed locally.
- Automatic sync (pull, then push) runs 10 minutes after the last write, but **only while `abyss serve` is running**. The CLI never starts a background process.
- When `abyss serve` is not running, agent writes stay committed locally until the human starts the web UI or someone runs `abyss sync`.
- Manual sync is available in both the CLI and the web UI.
- If a push is rejected because the remote changed, Abyss tries an automatic rebase and then pushes again.
- If the rebase fails, Abyss stops and reports the conflict instead of guessing.
- Commits use the human's name and email from the config file. There is no separate agent identity.

### FR7: Agent Skill
A `SKILL.md` for opencode that instructs the agent to:
- Search by tag (`abyss context <tag>`) or by fuzzy query at the start of a session.
- Save useful project findings into `agent/` as it works, always with at least one tag.
- Treat `human/` as read-only unless the human asks for an edit.
- Run `abyss sync` when it needs its notes on the remote right away, since auto sync only runs while `abyss serve` is running.

## 6. Non-Functional Requirements
- Idiomatic Go; the CLI and web UI share one core package.
- Credentials are never logged or committed to the repo.
- Works against the local clone while offline and syncs when the network is available.

## 7. Open Questions

None at this time.
