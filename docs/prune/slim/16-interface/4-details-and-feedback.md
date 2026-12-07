# 16 · Interface · Details and descriptions, Can it run wording, confirmation and feedback (§4–6)

> Part of 16 · Interface. Slim draft: only the rules no test guards. The rest lives in the tests named in `docs/prune/rules/16-4.tsv`.

## 4. Details and descriptions

### 4.1 Structure

- The details run: title (name, author, source, versions), alias, version notice, note, action area, Can it run, fields, latest update notes, description, history, technical information (folded).
- The thumbs are 14px icons in buttons as high as the line's text buttons, in `--ctl-fg`.
- Full-screen details put the thumbs after the Workshop and Steam page buttons; the TUI has none.
- Library details add state, used in and last played in the middle of the shared field list. Field order after Archo ID and package ID: location, Workshop, size, can do, tags, Mod settings, languages, dependencies, conflicts.
- The can do row shows an icon by level and capabilities as chips; there is no row for a Mod never scanned. A stand-in reads as enabled "(in place of <original>)".
- The full-screen Fields card keeps each row's buttons. Mod options sit on action line 1, and the vote is last on it.
- Technical content is absent until expanded; the TUI loads the mod command output only then. A details part arriving after the swap fills in place.
- Only the copy icon copies an address field; it turns into a check for a moment and the text stays selectable. Archo ID, package ID, path, Workshop ID and subscription addresses carry it.
- Fields have no background or border; long values wrap in full; the copy icon follows its value; a path too long for the pane is shortened in the middle.
- No action of the details hides behind a ⋯ menu; a line with nothing to show is left out.
- The version notice is one quiet block with its ignore button inside; version, source and size under the name are not repeated in it.
- Focused details show the whole description; after scrolling the first line is the accent ▲ name; `i`, `ctrl+w`, `r`, `g`, `enter` act on the shown Mod, other keys return to the list.
- Alias: a one-line field under the author; Enter saves, Esc cancels, an empty value restores the name. Note: a text area under the title; Shift+Enter is a line break. Both edits are outside plan undo.
- Rereading the shown Mod keeps an open field and its focus; `ctrl+k` from a note leaves it open and unsaved.
- Compact editor details list every installed copy; clicking one only browses it; "use this one in the current list" swaps it in place, undoable, and is disabled for copies the game cannot load.
- Compact details have no Can it run section; Enter ↵ by the heading opens full details of the browsed copy.

### 4.2 Full-screen details

- GUI only. Breadcrumbs: library / lists / <plan> / <Mod>, or library / mod library / all mods / <Mod>; no heading text.
- The right side has open folder, Workshop page and Steam page for the selected copy, then the vote.
- A wide Mod card on the left; Copies, Used in, Fields, History on the right; Technical across the bottom; one column under 900px; cards numbered 1–6.
- Used in lists the plans and packs using each copy, with space to add, remove or swap.
- Left/right moves to the previous/next Mod of the source list (the editor skips uninstalled ones); esc or backspace returns with the cursor on the last Mod viewed.
- `[` `]` pick another copy; F10 opens its menu; the library's copy keys act on it; the hint line shows the keys.
- Manual Harmony.Patch calls get one line with resolved and unresolved counts.

### 4.3 Description source and rendering

- Workshop pacing and cooldown are shared with 11 §2.1; during a cooldown the note names it and the cached text shows.
- OCR is not part of the interface (15 §5).
- Workshop requests carry the RimArcho User-Agent and go only to the public Steam endpoint, Workshop pages and image URLs.
- BBCode rendering: tables truncate; the TUI shows a url as a muted domain; i and u stay plain.
- External fact: `GetPublishedFileDetails` returns only the default text; the localized API needs a Web API key, so translations come from the Workshop page, which shows the default text when there is no translation.

### 4.4 Images

- A GIF shows its first frame; WebP and undecodable pictures show placeholders.
- The GUI uses `<img>` with proportional scaling; description images load lazily through `/img/`; galleries and enlarged images are GUI-only; the TUI draws no picture.
- GUI compact details show one muted [images ×N enter …] line instead of the images.

### 4.5 Report a suspicious Mod

- Reports are private leads the maintainer reads and confirms by hand; nothing is automatic. It is a Feedback kind, never a dialog.
- After a report nothing changes locally: no finding, no record.
- `archo security report` and TUI `:security report` exist; there is no MCP tool for it. The note is capped at 500 characters and the report is shown whole before sending.

## 5. Can it run wording

- `pkg.duplicate-active`: Space chooses the copy to keep (handle before launch). `mod.unloadable`: Space disables it. A list saved for an older version: `w` saves it.
- Nearly every item has ignore and dismiss (§2.4); a new item kind names its ignore or why it has none.
- Mod-name links take focus and keys like links. Clicking a row icon pins its popover; scrolling closes it.
- Stand-in candidates: same name once tags, version numbers and words like Continued are dropped, then one name inside the other, then a shared distinctive packageId part; never a Mod that itself requires the package.
- The version list keeps its panel and scroll position after an action; Tab moves among controls, Enter/Space act, Esc closes.
- GUI buttons: the first action on the item's line, every action on the cursor's item, no ⋯; first primary; equal buttons for choose-disable and identity answers; Space focuses the first option.
- The editor's problem panel is a layer: the list's keys do not reach the list behind it; Tab, Enter/Space, `p`, esc and the window's keys work; two actions as buttons, the rest under ⋯.
- Inline confirmation on Can it run: the button row becomes the warning and OK / Cancel with Enter / Esc; no dialog. The same action in the editor panel or a popover uses a dialog.
- Completed items: decided by the reread after an action on this page; a vanished item stays as a muted ✓ row with the result; run errors never become ✓ rows; only the latest undoable row offers undo; cleared on leaving the page or changing the game.
- Not on Can it run: information-level Def overrides, patch contention, shared Harmony targets, and Harmony warnings without log evidence; old or other-version logs collapse into one muted row.

## 6. Confirmation and feedback

- A GUI sort still running after 200 ms turns its button and says "sorting…"; `S` while it runs does nothing. (CONFLICT: the code uses 180 ms, `press.js` PENDING_MS.)
- Preview never gates an action; command-panel previews are read-only with no continue button.
- Dialogs are modal and start on the button with the enter cap (the RAM warning and uninstall on Cancel; prompts in their field); esc cancels; the page behind is inert; focus returns to the opener.
- Confirmed (cannot be undone): deleting a plan, identity answers, unhide, unpin, trash, recycling a pack, deleting an unfinished build's files, forgetting a folder, downloading community data, gc.
- TUI: an action that cannot be undone needs the same key twice (✗ press R again); another key cancels. Can it run confirms inline.
- Unhide, unpin and trash show a `--dry-run` preview before the confirmation; uninstall shows a preview then one confirmation.
- Long work never blocks the window; queued library and Steam actions go on past a failure and report per item.
- Changes never open dialogs: scan results and new game errors update only the status line and counts.

### 6.1 Sort outcome and completion API

- Steps-after-sort look: a strip of chips is the title (done green with a check, current accented, skipped dashed and struck through); one row per Mod with its position and, muted, what requires it; no row icons; buttons name the action without a count.
- The subscribe step offers SteamCMD on its own button and enables the added IDs once installed, as one undoable edit. Stop (esc) closes the steps; the download step has no undo.
