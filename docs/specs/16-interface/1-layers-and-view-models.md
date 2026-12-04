# 16 · Interface · Layers and shared view models (§1)

> Part of [16 · Interface](README.md). Section numbers run through all of 16 and stay unchanged when split across files.

## 1. Layers and shared view models

```
surface/tui   (Bubble Tea)        surface/gui   (Wails services + assets/*.html|css|js)
      │  Only layout, drawing, key/mouse mapping  │  Only serialize view models for the frontend and push events
      └──────────────┬──────────────────────┘
                internal/view     Interface-independent view models
                     │
                internal/app      Business logic
```

- The TUI uses Bubble Tea + Bubbles + Lip Gloss; the GUI uses Wails v3 + native HTML/CSS/JavaScript (§8). The GUI does not render the TUI into a window or run the CLI and parse its text.
- `internal/view` has no dependency on Bubble Tea, Lip Gloss, or Wails. Its input is `*app.App` state; its output is plain Go structs that serialize directly to JSON.

`internal/view` has one file per page or area, named after it (`library.go` for §2.9, `looks.go` for §2.5 and 21 §6, `palette.go` for §3.5…); the section each serves owns its behaviour. Constraints the file names do not show:

- Language selection and lookup live in `text.go` (`view.T`, `view.Tf`); `l10ndata.ResolveLang` detects the language.
- **One-step actions are data** (`Action{Kind, …}` in `needs.go`): the interface chooses the key or button; `view.Do` performs the data mutation (§5).
- The palette's command table holds **command IDs rather than keys** (§3.5).
- Filtering the Mod library belongs to `app.Library`, shared with `archo library`; `view.BuildLibrary` only shapes rows.
- Change history pages are built by `internal/modchanges` (shared with CLI / MCP, given translated text); `view` supplies the interface language.

`internal/app` provides typed interfaces to the surfaces: `SetTags` / `SetAlias` / `SetNote`, identity question answers, log selection, `ChildScan` (scan subprocess without a console window), and per-Mod Def / Patch / Harmony summaries. Surfaces do not assemble CLI arguments for editing. `cmds.Execute` is used only for read-only cases that are text by nature: sort / write / launch previews (CLI `--dry-run` text), "show" actions and Def / patches / Harmony subsections of full-screen details, and archo commands the player enters in the command line input.

Rules:
1. Business rules belong only in `app` or `view`. A surface-level condition such as "if this is a Workshop Mod, then…" is a defect.
2. The same operation in both interfaces calls the same function. Given the same state, TUI and GUI receive identical `Needs`, `Board`, and detail data (G1).
3. Interface translations live in feature JSON files under `internal/l10ndata/locale/<language>/`, embedded with `go:embed`. Add a locale directory to bundle another language. `view` owns selection and lookup; GUI receives the selected base and supplemental tables.
4. Every disk-writing action meets three conditions: it has a preview (`--dry-run`, "preview…" in the interface command panel), can be undone or explains beforehand why it cannot, and reports its result in the status line (02 §1). Only actions beyond RimArcho's undo require confirmation first (§6).
