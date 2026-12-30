# 16 · Interface · Interaction rules (§3)

## 3. Interaction rules

- These rules hold in full in the plan editor and Mod library › all mods; elsewhere arrows navigate, buttons or verb keys act, and `esc` returns one level.

### 3.1 Rules

- Rule 1: clicks and the wheel never change data either.
- Rule 6: new features get a keyboard path before a mouse one.
- `q` (no modifier, outside a field) opens Archo's quick buttons on any page that has her in the sidebar or the status bar (§7.1 "Quick buttons"); while they are open, keys go to them first.
- Rule 7: dialogs are only for decisions that must be made now; esc-dismissable layers are not dialogs; forms, views, progress and records live on pages.
- Rule 9: every click or key answers visibly within 100 ms (18).
- Rule 9: slow or disk/network work never runs on the UI thread; only conflicting actions are disabled, with a reason.
- Rule 9: long player-started work with a result is a background task (§2.16); incidental work shows progress in place.
- Rule 10: stacked cards whose height follows their content (Can it run's rail, settings groups) have no draggable gaps.
- Rule 11: the Linux window takes the side buttons from GTK (WebKitGTK reports them as button 0).

### 3.2 Position

- The area number shows muted before each heading.
- One brightest place: the focused heading in accent, a faint full-row cursor; with details focused the lists look unfocused.
- The details heading is `4 details`, in accent when focused, its content aligned with the first list row.
- The GUI position line sits left of the status line in the editor and full details. In the editor's lists it is empty: no list name and "row / rows", and the hint line counts a selection (2026-12-16), and the editor's head line has no "N enabled".

### 3.3 Arrows

- GUI: the wheel scrolls the pane under the pointer (the browser's own scrolling); the description shows in full, with no 12-line cut.

### 3.4 Selection

- Selected rows have a faint accent background, deeper at the cursor; never a vertical bar at a row's left.

### 3.5 Verb keys

- The search panel (`ctrl+k`, the sidebar's field) dims the whole window and sits above the status line; its prompt and bottom edge are in accent; results grow upward.
- Opening, the field flies from the sidebar to be the panel's input row, and back on closing: about 200 ms, transform and opacity only, none under reduced motion.
- A result shows its page's sidebar icon, its name, and where it is, muted; no icon of its own.
- A section the search went to is ringed in accent for a moment; a setting's row takes the accent-soft background, as from any deep link.

### 3.6 Position input (`m`)

- Position input candidates: within a match score they keep list order; subsequence matches come after (`view.PosOptions`).

### 3.8 Tags

- A Mod's first tag's colour is a 3 px band in its row; same-colour neighbours join; no legend; presets follow the theme; red and amber are reserved.
- Tags are Lineage player data (07 §6).

### 3.9 Tables

These rules are implemented for the Mod library (`library`), task items (`tasks.items`, §2.16), pack list (packs, §2.7), Mods within a pack (`pack.mods`, §2.7), texture list (textures, §2.13), and the Mod settings page's Config files (`modsettings.files`, §2.9). The editor's Disabled (`plan.disabled`, §2.5) uses the same headers and saved columns when it is wide.
