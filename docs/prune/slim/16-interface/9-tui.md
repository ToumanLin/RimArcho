# 16 · Interface · TUI (§9)

> Part of [16 · Interface](../../../specs/16-interface/README.md). Rules not listed here are guarded by tests (see `docs/prune/rules/16-9.tsv`).

## 9. TUI

### 9.1 Positioning and page mapping

- A download-page update needs the window or `archo subscribe update --from`; account navigation (LoversLab login) stays in the window. A download page works only with one unique Git repository; a zip, folder or LoversLab file needs the window or `archo subscribe page <url> --from`.
- Mod settings is a text panel: the current list's settings files, each with its window title and up to 10 stored values; `archo mod-settings <ref>` shows the rest.
- The game-log page is not implemented; `l` picks a log and `enter` on a log item opens its technical page.
- Background tasks is a read-only text panel grouped running, queued, today, yesterday, earlier, one row per task with its failure reason; stop, retry and forget are in the window.
- Update RimArcho is a text panel matching the window's settings row (download, verify, extract with phases; Lanzou fallback and `:update --from <zip>`; restart in the same terminal with the same arguments).
- Create a pack, play review, saves and worth playing have no pages (run their commands through `:`); the Archo panel is not supported (15 §6).
- Library copy details have no description (not implemented).
- Russian-layout punctuation that is itself ASCII cannot be told from the US key and needs the US layout.

### 9.2 Which terminal runs it

- The player's terminal sets the font; RimArcho ships no fonts.
- `ui.tui.theme` is auto (default), dark or light; auto asks the terminal once (OSC 11, then `COLORFGBG`) and reads dark when it does not answer (always dark on Windows); `config set ui.tui.theme` takes effect at once.

### 9.3 Icons, links, images

- Links are not clickable; their domain shows in muted text after the link text.

### 9.4 Command line (`:`)

- After running, `config set ui.icons` and `config set ui.tui.theme` take effect at once.

### 9.5 Differences from the GUI

- Intentional: no sidebar (the navigation row stands for it); Can it run and Launch have one column; `h` / `l` are arrows and `i` opens technical information; no click-to-copy (the terminal selects text); updates is three simple lists.
- Not aligned yet: library `enter` opens copy details only; Can it run's bottom links have no keys; no game-log page; packs, textures and tasks are text panels; library columns are fixed (`s` sorts).

### 9.6 Screen layout

- Row 2 is blank; the body starts at row 3 with the focus digit in a two-cell slot, the name bold and counts faint; list rows put ▸, position, source and status icons, then the name.
- Hints that do not fit drop groups from the middle; `? all keys` stays.
- At 80×24 every screen keeps its body, status and hint lines.
