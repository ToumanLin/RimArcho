# 16 · Interface · Visual design, motion, interface wording (§7)

> Part of 16 · Interface. Slim draft: only the rules no test guards. The rest lives in the tests named in `docs/prune/rules/16-7.tsv`.

## 7. Visual design

The look follows the refined minimalism of magpie and Linear. The user cares about looks: when in doubt, keep it quiet.

- The TUI has no borders: blank space, two-cell indentation and muted subheadings separate areas. The GUI uses magpie cards: a quiet base, hairline borders, 12px corners.
- One accent marks what the player is operating (cursor, selected name, focused heading, prompt); the rest of the palette is success green, error red and warning amber. Amber stays apart from red: a possible problem is not a failure.
- Most text is gray; only the object being operated is bright. Bold marks identity only; no inverted colours.
- The cursor is a faint background with an accent name when focused (TUI also ▸); selection is a faint accent background; solid backgrounds only for pills.
- Keep the interface still: the TUI has no animations or spinners (… for work); GUI motion only explains what changed, briefly. Archo's idle is the one thing that moves at rest.
- Draw quantities (bar, meter, icon, mark) instead of sentences about them, in the existing styles; never delete the words: the sentence stays as the visual's accessible name and tooltip, and CLI/MCP are unchanged. No fact by colour alone.
- Memory bars: `[in use][estimate][free]` on the capacity, past the capacity in red, `—` when the capacity is unknown.
- Small visuals: Can it run's summary shows counts as icons with the list's name as a pill; the Saves needs-bar is focusable with a tooltip; done or failed tasks show ✓ or ✕ with the word kept for assistive technology.
- In 16 colours, selected and selected-cursor rows share one background and ▸ marks the cursor.
- The splitter gap stays visibly 4px with the resize cursor and an accent hairline on hover; the sidebar's right-edge hit area is 6px inside it.
- The TUI uses the player's terminal font.
- Wording: the Chinese interface uses short sentences that start with a verb; subheadings are short and muted; an empty state is one sentence naming the key to use.
- USER (CONFLICT): an unknown value should be a faint —, but the game page and settings show the word unknown for an unknown game version.
- No new icons unless the user asks; an icon that needs explaining carries nothing.
- On Can it run the warning icon is filled for handle before launch and a half-muted outline for may cause errors; ⓘ is grey for worth knowing; a muted clock marks version-only rows.
- The app icon is the player-supplied `internal/icon/portrait.svg`; it is also Archo's image.
- The bow mark (`bowMark`): three wings and a knot, brand colours whatever the accent, 14px before the Archo name in log analysis and on the ask-Archo button; the sidebar has none.
- Choice controls: the selected segment uses `--seg-thumb` and `--seg-edge`; a single-choice button has a right arrow; its menu names the field and checks the current option.

### 7.1 Motion (GUI)

- USER (CONFLICT): a page replacing its loading placeholder should enter too; the Game Config page clears the screen first, so it does not.
- The sidebar highlight slides (position only); children expand their row and fade in, the arrow turns 90°; collapsed children leave the tab order.
- Numbers pulse softly on change; the status line fades each sentence in place, never sliding; placeholders shimmer without "loading…" text.
- The first-run guide's figure is 176px, behind the step card, and its face follows the guide state.
- The expression pack has 18 expressions.
- Archo's figure framing (40 : 27, head to chest, whole width, 18px headroom) never cuts hair or ribbons; slots are 200, 140 and 176 px.
- About 15 general tips, for easy-to-miss features: the problem, then how to solve it with the real key or label; two lines at 440px in every language; never "only RimArcho can"; never asks to type a command.
- On the pages that have her, no control lies under her head at any window size; a page that moves her keeps it so or turns touch off.
- Placements: five pages keep one figure each across redraws; the expression follows the page state; a figure is never cut (its slot hides until it fits). The per-page placement and state-to-expression lists are a looks decision.
- USER (CONFLICT): continuous animations change only opacity and transform, but the home page's `hm-bar` animates `left` endlessly.
- USER: scrollers whose content comes with data keep `scrollbar-gutter: stable` (see 16-7.tsv 16§7.1#42).
- A filter chip is as wide as its bold label; the list number column holds three digits; placeholders hold their replacement's height; saved sizes are restored before the first drawing.
- Scrolling triggers no animations.

### 7.2 Interface wording

- Both languages use the player's words; code and specs keep internal names (environment, Instance); stable command and protocol keys never change. A plan in a spec is a list in the interface.
- The wording table's preferred words follow `docs/glossary.md`.

### 7.3 Visual rules

- Nested corners within 8px of an edge are concentric (outer radius minus the padding).
- Parallel facts are 12px apart (TUI 2 cells), hint groups 16px (3 cells); commas in sentences, an en dash for ranges, a slash or › for hierarchy.
- Quotes are indented 14px and muted.
- Omit explanatory filler: the page heading holds the status or conclusion and the page actions, not the page's purpose; safety text goes in a confirmation or tooltip.
- Eyebrows only when they add a category the title lacks; heading numbers only where they are focus keys.
- Align optically: icons centred in row-high boxes, numeric columns right-aligned, round icons 1px larger than square ones, the icon side of a button 2px less padding, one edge per column.
- Text never overlaps at any width: it wraps or ellipsizes with the full text on hover; right-side controls wrap below in narrow windows.
- Multi-column pages fill the window with 12px side padding and draggable widths; single-column pages read at 960px; guide, uninstall, build and exchange are 1200px wide. The panes' first cards start on one line.
- USER (CONFLICT): the TUI should draw key text bold; the hint line draws keys plain (brighter than the label).
- Run `go test -count=1 -run 'TestStyleRules|TestUI|TestEndlessAnimations' ./internal/surface/gui/` while working; the edit hook runs it, shell edits skip the hook. A rule that can be checked by reading the source goes into these tests in the same commit.

### 7.4 Accent themes (GUI)

- Known limitation: white on level 9 of some light Radix scales is below 4.5:1.

### 7.5 Colour picker (GUI)

- A popover below its anchor (above when there is no room, 8px inside the window), styled like the other popovers: presets, a hue/saturation wheel, a lightness slider, a before/after preview with the hex field, and "use colour".
