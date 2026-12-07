# 16 · Interface · Interaction rules (§3)

## 3. Interaction rules

- These rules hold in full in the plan editor and Mod library › all mods; elsewhere arrows navigate, buttons or verb keys act, and `esc` returns one level.

### 3.1 Rules

- Rule 1: clicks and the wheel never change data either.
- Rule 5: `r`'s rule input is an inline form in the editor's sorting rules.
- Rule 6: new features get a keyboard path before a mouse one.
- Rule 7: dialogs are only for decisions that must be made now; esc-dismissable layers are not dialogs; forms, views, progress and records live on pages.
- Rule 8: unused sections collapse to one line; the filter bar collapses when focus leaves it (not into its own dropdown); collapsing never drops typed text.
- Rule 9: every click or key answers visibly within 100 ms (18).
- Rule 9: slow or disk/network work never runs on the UI thread; only conflicting actions are disabled, with a reason.
- Rule 9: long player-started work with a result is a background task (§2.16); incidental work shows progress in place.
- Rule 10: the filter bar keeps `ctrl+↑↓`; stacked content-height cards have no draggable gaps.
- Rule 11: list details and the new-list view are separate history entries; navigation never edits, undoes, imports or builds.
- Rule 11: the Linux window takes the side buttons from GTK (WebKitGTK reports them as button 0).
- Rule 12: an editable local address opens the native picker (no typed path); a URL's change… is a one-input dialog that accepts only a full HTTP(S) address.
- Rule 12: the TUI keeps typed addresses; CLI and MCP are unaffected.
- In technical pages `esc` closes the stack and `backspace` goes one level.
- Add Game Config is a page with labelled fields; core refusals show in its footer.

### 3.2 Position

- The area number shows muted before each heading.
- One brightest place: the focused heading in accent, a faint full-row cursor; with details focused the lists look unfocused.
- The details heading is `4 details`, in accent when focused.
- The position line sits left of the GUI status line in the editor and full details; in TUI full details and technical pages it is on the context row.

### 3.3 Arrows

- The wheel scrolls details wherever the pointer is and never moves the list cursor.
- The description shows 12 lines until scrolled or focused; a PgDn before details load is kept.

### 3.4 Selection

- The hint warns that changing lists clears the selection.
- Selected rows have a faint accent background, deeper at the cursor; never a vertical bar at a row's left.

### 3.5 Verb keys

- An immediate `m` after space moves the Mods it placed.
- The TUI's `L` focuses Launch and a second `L` launches.
- A Can it run item's own `R`, `E`, `P` come before the global ones.
- Looks view: arrows, `enter` and space never apply or undo a choice (§2.5).
- `ctrl+\` numbers every visible control in page order, keeps numbers across restarts (`ui.gui.refnums`), renumbers with `ctrl+shift+\`, and writes `refnums/<prefix>.txt` once the page is still (≤ 1.5 s); it blocks no clicks.
- `1`–`9` focus a page's numbered areas, with an accent border in the GUI.
- The command panel dims the whole window and sits above the status line; another layer closes it.
- Panel: Esc or `ctrl+k` closes it and restores focus; a typed `:` is text.
- Commands still running after one second get a stoppable task row; quicker ones report only in the panel.
- Picking a Mod jumps to its row, clearing a search that hides it.

### 3.6 Position input (`m`)

- Several staged objects enabled together are one undo step.

### 3.7 Search (`/`)

- The heading shows `Enabled 12 / 485` with a search.
- `content:` / `type:` kinds come from the snapshot's file lists.
- `has:problem` leaves out rows whose only item is a corpus hint or a version reminder; `has:error` is a load failure.
- `lang:` follows the target language (05 §5.8); textures and packs have no value.
- The completion popup's Enter applies and leaves; `esc` closes the popup, then leaves.

### 3.8 Tags

- Tag names never show in list rows; find them with `tag:`, the filters or a Tags view.
- A Mod's first tag's colour is a 3 px band in its row; same-colour neighbours join; no legend; presets follow the theme; red and amber are reserved.
- Tag chips reorder by drag or `ctrl+←/→`; a coloured first tag is underlined; a chip opens the Tag manager; a new tag goes last.
- Tags are Lineage player data (07 §6).
- Typing a tag's name in another case applies the existing tag with its spelling.
- Without a selection the candidate row replaces the status line.

### 3.9 Tables

These rules are implemented for the Mod library (`library`), task items (`tasks.items`, §2.16), pack list (packs, §2.7), Mods within a pack (`pack.mods`, §2.7), texture list (textures, §2.13), Mod settings (`modsettings`, §2.9), and the Mod settings page's Config files (`modsettings.files`, §2.9).

### 3.10 Choice controls (GUI)

- Outside clicks, lost focus, page scroll, resize, removal or disabling close the menu; scrolling inside keeps it; Back closes it first; one menu at a time.
- The menu floats outside its scroller, opens upward without room below and shifts in from the right edge.
- An unanswered switch is a button without an Off state; settings descriptions are linked to their controls.
