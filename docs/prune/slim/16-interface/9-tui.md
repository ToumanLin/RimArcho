# 16 · Interface · TUI (§9)

> Part of [16 · Interface](../../../specs/16-interface/README.md). Rules not listed here are guarded by tests (see `docs/prune/rules/16-9.tsv`).

## 9. TUI

### 9.1 Positioning and page mapping

- Account navigation (LoversLab login) stays in the window.
- The game-log page is not implemented in the TUI.
- Create a pack, play review, saves and worth playing have no pages (run their commands through `:`); the Archo panel is not supported (15 §6).
- Library copy details have no description (not implemented).
- Russian-layout punctuation that is itself ASCII cannot be told from the US key and needs the US layout.

### 9.2 Which terminal runs it

- The player's terminal sets the font; RimArcho ships no fonts.
- `ui.tui.theme` auto asks the terminal once (OSC 11, then `COLORFGBG`) and reads dark when it does not answer (always dark on Windows).

### 9.5 Differences from the GUI

- Intentional: no sidebar (the navigation row stands for it); Can it run and Launch have one column; `h` / `l` are arrows and `i` opens technical information; no click-to-copy (the terminal selects text); updates is three simple lists.
- Not aligned yet: library `enter` opens copy details only; Can it run's bottom links have no keys; no game-log page; packs, textures and tasks are text panels; library columns are fixed (`s` sorts).

### 9.6 Screen layout

- Area headings have the focus digit in a two-cell slot, the name bold and counts faint, the focused heading accent; list rows put ▸, position, source and status icons, then the name.
