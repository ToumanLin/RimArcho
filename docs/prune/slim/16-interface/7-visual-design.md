# 16 · Interface · Visual design, motion, interface wording (§7)

> Part of 16 · Interface. Slim draft: only the rules no test guards. The rest lives in the tests named in `docs/prune/rules/16-7.tsv`.

## 7. Visual design

The look follows the refined minimalism of magpie and Linear. The user cares about looks: when in doubt, keep it quiet.

- The TUI has no borders: blank space, two-cell indentation and muted subheadings separate areas. The GUI uses magpie cards: a quiet base, hairline borders, 12px corners.
- One accent marks what the player is operating (cursor, selected name, focused heading, prompt); the rest of the palette is success green, error red and warning amber. Amber stays apart from red: a possible problem is not a failure.
- Most text is gray; only the object being operated is bright. Bold marks identity only; no inverted colours.
- Finding codes, #ids, decl and lineage stay out of every page outside technical info. A TUI row's overflow is ellipsized with a hidden count; detail text wraps.
- The cursor is a faint background with an accent name when focused (TUI also ▸); selection is a faint accent background; solid backgrounds only for pills. Never a left line or colour strip for selection, cursor or emphasis.
- Keep the interface still: the TUI has no animations or spinners (… for work); GUI motion only explains what changed, briefly. Archo's idle is the one thing that moves at rest.
- Draw quantities (bar, meter, icon, mark) instead of sentences about them, in the existing styles; never delete the words: the sentence stays as the visual's accessible name and tooltip, and CLI/MCP are unchanged. No fact by colour alone; reasons, actions and names stay text.
- Memory bars: `[in use][estimate][free]` on the capacity, estimate hatched over its range, past the capacity in red, `—` when the capacity is unknown.
- Small visuals: Can it run's summary shows counts as icons and numbers with the list's name as a pill; done or failed tasks show ✓ or ✕ alone with the word kept for assistive technology.
- In 16 colours, selected and selected-cursor rows share one background and ▸ marks the cursor.
- The splitter gap stays visibly 4px with the resize cursor and an accent hairline on hover; the sidebar's right-edge hit area is 6px inside it.
- The TUI uses the player's terminal font. A tag chip never breaks inside its name.
- Wording: the Chinese interface uses short sentences that start with a verb; subheadings are short and muted; an empty state is one sentence naming the key to use; an unknown value is a faint —, not the word unknown.
- Every noun counted with `view.Plural` has its three East Slavic forms in the Russian locale.
- No new icons unless the user asks; an icon that needs explaining carries nothing (use a word, a position or nothing).
- On Can it run the warning icon is filled for handle before launch and a half-muted outline for may cause errors; ⓘ is grey for worth knowing; a muted clock marks version-only rows.
- Aliased Mods carry a small pencil by the name; the original name is on hover and in the row's accessible description.
- The lock icon is not shown; `official.order` says where Core goes. Clicking a status icon pins its popover.
- A terminal that draws ambiguous-width characters 2 cells wide misaligns Nerd icons; use compatibility icons there.
- The app icon is the player-supplied `internal/icon/portrait.svg`; it is also Archo's image.
- The bow mark (`bowMark`) stands in where the portrait would be too small: brand colours whatever the accent, 14px before the Archo name in log analysis and on the ask-Archo button; the sidebar has none.
- Choice controls: the selected segment uses `--seg-thumb` and `--seg-edge`; a single-choice button has a right arrow; its menu names the field and checks the current option.

### 7.1 Motion (GUI)

- A redraw of the same page has no motion; a page replacing its loading placeholder enters the same way.
- The sidebar highlight slides (position only); children expand their row and fade in, the arrow turns 90°; collapsed children leave the tab order.
- List changes move surviving rows from their old places (FLIP, only the rendered rows) and flash the affected rows softly.
- Numbers pulse softly on change; the status line fades each sentence in place, never sliding; placeholders shimmer without "loading…" text.
- Loading cards appear only after 0.21 s; grid placeholders span all columns.
- Archo's figure framing (head to chest, whole width, room above) never cuts hair or ribbons; slots are 200, 140 and 176 px. The guide's figure sits behind the step card and its face follows the guide state.
- Dialogs remove the start-up screen; it shows one tip and lasts until the first page draws. The pack has 18 expressions; the stored wait turn is read at start. Opening a dialog and changing the language end a touch (archoLetGo).
- The idle also pauses after 60 s with the window in the background (at its next seam); waits never pause.
- About 15 general tips, for easy-to-miss features: the problem, then how to solve it with the real key or label; two lines at 440px in every language; never "only RimArcho can"; never asks to type a command.
- Touch: on the pages that have her, no control lies under her head at any window size; a page that moves her keeps it so or turns touch off. The touch counts are never stored, logged or sent. Her face is never the only sign of an error or a run.
- Placements: five pages keep one figure each across redraws; a figure is never cut (its slot hides until it fits). Can it run hides her under 900px. The state-to-expression lists and calm sets per page are a looks decision: Can it run (think, surprised, skeptic, ponder, thumbsup, neutral), Feedback, Import, Uninstall, Background tasks.
- Continuous animations change only opacity and transform: a flash is a fading overlay, shimmer and progress move gradient layers (exceptions: 120ms hover colours, sidebar rows expanding once). USER: the home page's `hm-bar` animates `left` endlessly (CONFLICT).
- Nothing moves after it is drawn without a reason: scrollers whose content comes with data keep their scrollbar's room (`scrollbar-gutter: stable`: the editor lists, details, Mod library, pages, Can it run, tasks, updates, saves, Mod options, All lists). A filter chip is as wide as its bold label; the list number column holds three digits; placeholders hold their replacement's height; saved sizes are restored before the first drawing.
- Scrolling triggers no animations.

### 7.2 Interface wording

- Both languages use the player's words; code and specs keep internal names (environment, Instance); stable command and protocol keys never change. A plan in a spec is a list in the interface.
- The wording table's preferred words follow `docs/glossary.md`: list, Enabled, areas, enable/disable, stage/put back, save, go back to this version, use the outside change, Game Config, game folder, copies of the same mod, backup this version, rescan / check again, move into the backup library, switch version…, unhide, move to the recycle bin, mod library, game versions, follow a Steam collection, create a pack.

### 7.3 Visual rules

- Nested corners within 8px of an edge are concentric (outer radius minus the padding).
- Quotes are indented 14px and muted. The TUI draws key text bold.
- Parallel facts are 12px apart (TUI 2 cells), hint groups 16px (3 cells); commas in sentences, an en dash for ranges, a slash or › for hierarchy.
- Omit explanatory filler: the page heading holds the status or conclusion and the page actions, not the page's purpose; safety text goes in a confirmation or tooltip.
- Eyebrows only when they add a category the title lacks; heading numbers only where they are focus keys.
- Align optically: icons centred in row-high boxes, numeric columns right-aligned, round icons 1px larger than square ones, the icon side of a button 2px less padding, one edge per column.
- Text never overlaps at any width: it wraps or ellipsizes with the full text on hover; right-side controls wrap below in narrow windows.
- Multi-column pages fill the window with 12px side padding and draggable widths; single-column pages (game, texture optimisation) read at 960px; guide, uninstall, build and exchange are 1200px wide. The panes' first cards start on one line.
- Run `go test -count=1 -run 'TestStyleRules|TestUI|TestEndlessAnimations' ./internal/surface/gui/` while working; the edit hook runs it, shell edits skip the hook. A rule that can be checked by reading the source goes into these tests in the same commit.

### 7.4 Accent themes (GUI)

- Known limitation: white on level 9 of some light Radix scales is below 4.5:1.

### 7.5 Colour picker (GUI)

- A popover below its anchor (above when there is no room, 8px inside the window), styled like the other popovers: presets, a hue/saturation wheel, a lightness slider, a before/after preview with the hex field, and "use colour".
- Back and a page change close the picker unchanged.
