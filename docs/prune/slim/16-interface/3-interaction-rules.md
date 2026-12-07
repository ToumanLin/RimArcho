# 16 · Interface · Interaction rules (§3)

## 3. Interaction rules

- These rules hold in full in the plan editor and Mod library › all mods; elsewhere arrows navigate, buttons or verb keys act, and `esc` returns one level.

### 3.1 Rules

- Rule 1: arrows, clicks and the wheel never change data; only off / on switches and a focused slider take arrows as values.
- Rule 3: the position line names the focused area, cursor index, selection count and open overlay (§3.2).
- Rule 5: overlays have a title, show in the position line and never nest; GUI `:` and `ctrl+k` share one panel; `r` is an inline form in the editor.
- Rule 6: new features get a keyboard path before a mouse one.
- Rule 7: dialogs are only for decisions that must be made now; esc-dismissable layers are not dialogs; forms, views, progress and records live on pages.
- Rule 8: unused sections collapse to one line; the filter bar collapses when focus leaves it (not into its own dropdown); collapsing never drops typed text.
- Rule 9: every click or key answers visibly within 100 ms (18).
- Rule 9: a key echoes only a button its caps, `aria-keyshortcuts` or tooltip name; two such buttons echo neither; an open dialog keeps the keys.
- Rule 9: slow or disk/network work never runs on the UI thread; only conflicting actions are disabled, with a reason.
- Rule 9: long player-started work with a result is a background task (§2.16); incidental work shows progress in place.
- Rule 10: the filter bar keeps `ctrl+↑↓`; stacked content-height cards have no draggable gaps.
- Rule 11: back during a page load keeps that destination for forward.
- Rule 11: history skips deleted plans or packs and finished guides, and respects the uninstall lock.
- Rule 11: forms leave without an unsaved-changes prompt; navigation never edits, undoes, imports or builds.
- Rule 11: the Linux window takes the side buttons from GTK (WebKitGTK reports them as button 0).
- Rule 12: an editable local address opens the native picker (no typed path); a URL's change… is a one-input dialog that accepts only a full HTTP(S) address.
- Rule 12: the TUI keeps typed addresses; CLI and MCP are unaffected.
- Base state: at most 3 `esc` presses reach it from anywhere: layers, then details → selection → filters.
- A secondary screen returns to its opener; in technical pages `esc` closes the stack and `backspace` goes one level; `esc` never moves between sidebar pages.
- Add Game Config is a page with labelled fields; core refusals show in its footer.

### 3.2 Position

- The editor's areas are `1` Disabled, `2` Enabled, `3` Staging / history, `4` details; the number shows muted before each heading.
- One brightest place: the focused heading in accent, a faint full-row cursor; with details focused the lists look unfocused.
- The details heading is `4 details`, `▲ name` when scrolled.
- The position line sits left of the GUI status line in the editor and full details, and in the TUI when the status line is empty.
- Formats: `Enabled  322 / 488  selected 3` (visible rows; "filtered" with a search); `details  <Mod>  <section> 40%`; layers add `› tags`, `› search`, `› confirm`.
- Other pages use the breadcrumbs as the position line; Launch has none.

### 3.3 Arrows

- Lists: `↑↓` cursor, `←→` area; details: `↑↓` scroll; full details: `←→` previous / next Mod; overlays: all arrows move among options.
- With details focused PgUp / PgDn / Home / End scroll them; the wheel scrolls details and never moves the list cursor.
- From details `←` returns to the list holding the shown Mod; arrows do not wrap; only arrows and `1`–`4` change areas.
- TUI: `j k h l`; `g` opens tags; `G` is unused.
- The description shows 12 lines until scrolled or focused; a PgDn before details load is kept.

### 3.4 Selection

- `shift+↑↓` extends, `ctrl+space` (TUI `v`) toggles, `ctrl+a` takes the displayed rows; arrows keep the selection.
- `esc` or changing list area clears the selection; the hint warns about the latter.
- Selected rows have a faint accent background, deeper at the cursor; never a vertical bar at a row's left.
- After an action `g`, `J`/`K` and `m` keep the selection; space and `t` clear it.

### 3.5 Verb keys

- The shared key table is `view.KeyHelp`; its keys act on the selection, else the cursor row.
- space enables at the suggested place and says "✓ placed at N, m to move"; an immediate `m` moves those Mods.
- `ctrl+o` / `ctrl+w` without an ID say "no Workshop ID: not a Workshop mod"; the GUI stops Wails taking them.
- `Del` runs a dry run before its confirmation (§6).
- `shift+1`–`8` visit the eight sidebar pages (Saves has none); the GUI uses physical keys.
- tab: GUI focus in page order (a search's Tab takes the ghost completion first); TUI sibling subpages.
- `J`/`K` move 1, `alt+J`/`alt+K` 10; filtered moves cross displayed rows.
- `L` in the GUI editor follows the launch button; the TUI's `L` focuses Launch and a second `L` launches.
- `i`/`e` import / export (TUI `i`: technical details); `R`/`A` rescan / check again, but a Can it run item's own `R`, `E`, `P` come first.
- `c`/`C`, `H`, `<` `>` `=`, `r`, `P`, `E`, `v` as `?` lists them; on a tag group's header `F2` `n` `M` `Del` edit the tag.
- Looks view: arrows, `enter` and space never apply or undo a choice (§2.5).
- Global: `c`, `l`, `ctrl+k`, `ctrl+b`, `:`, `?`, `q` (TUI).
- `ctrl+\` numbers every visible control in page order, keeps numbers across restarts (`ui.gui.refnums`), renumbers with `ctrl+shift+\`, and writes `refnums/<prefix>.txt` once the page is still (≤ 1.5 s); it blocks no clicks.
- `1`–`9` focus a page's numbered areas, with an accent border in the GUI.
- The command panel dims the whole window and sits above the status line; closing keeps the draft and output; another layer closes it.
- Panel keys: up/down history, Tab completes and cycles, Enter on a completion only accepts it, `ctrl+n/p`, `ctrl+u` clears, a typed `:` is text.
- Commands still running after one second get a stoppable task row; quicker ones report only in the panel.
- Picking a Mod jumps to its row, clearing a search that hides it.

### 3.6 Position input (`m`)

- For Disabled or Staging objects `m` enables them there; several staged objects are one undo step.

### 3.7 Search (`/`)

- Enter ends input, the filter stays until `esc`; the heading shows `Enabled 12 / 485`; Staging has its own search.
- `content:` / `type:` kinds come from the snapshot's file lists.
- `has:problem` leaves out rows whose only item is a corpus hint or a version reminder; `has:error` is a load failure.
- `lang:` follows the target language (05 §5.8); textures and packs have no value.
- The completion popup's Enter applies and leaves; `esc` closes the popup, then leaves.
- GUI editor arrows follow the physical order details → Enabled → Disabled; `1`–`4` keep the logical IDs.

### 3.8 Tags

- Tag names never show in list rows; find them with `tag:`, the filters or a Tags view.
- A Mod's first tag's colour is a 3 px band in its row; same-colour neighbours join; no legend; presets follow the theme; red and amber are reserved.
- Tag chips reorder by drag or `ctrl+←/→`; a coloured first tag is underlined; a chip opens the Tag manager; a new tag goes last.
- Tags are Lineage player data; tag edits are not undo steps and offer no undo link.
- `g`: arrows move, Enter applies and keeps the selection, `esc` closes; ✎ type… sits before the first candidate and typing jumps there.
- `[✓tag]` on all objects (Enter removes), `[~tag]` on some (Enter applies to all).
- Typing a tag's name in another case applies the existing tag with its spelling.
- The RimWorld tag goes last among a Mod's tags; a DLC installed later gets it on its first scan.
- Without a selection the candidate row replaces the status line.

### 3.9 Tables

These rules are implemented for the Mod library (`library`), task items (`tasks.items`, §2.16), pack list (packs, §2.7), Mods within a pack (`pack.mods`, §2.7), texture list (textures, §2.13), Mod settings (`modsettings`, §2.9), and the Mod settings page's Config files (`modsettings.files`, §2.9).

### 3.10 Choice controls (GUI)

- Outside clicks, lost focus, page scroll, resize, removal or disabling close the menu; scrolling inside keeps it; Back closes it first; one menu at a time.
- The menu floats outside its scroller, opens upward without room below and shifts in from the right edge.
- An unanswered switch is a button without an Off state; settings descriptions are linked to their controls.
