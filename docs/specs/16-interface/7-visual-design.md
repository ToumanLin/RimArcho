# 16 · Interface · Visual design, motion, interface wording (§7)

> Part of 16 · Interface. Only the rules no test guards. The rest lives in the tests named in `docs/prune/rules/16-7.tsv`.

## 7. Visual design

The look follows the refined minimalism of magpie and Linear. The user cares about looks: when in doubt, keep it quiet.

- Keep breadcrumbs. Put scope, status and actions on the card they describe. Avoid a separate row repeating sidebar destinations; keep page-level controls only for work that spans cards or has no other home.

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
- An unknown game version shows the word unknown (game page, settings).
- No new icons unless the user asks; an icon that needs explaining carries nothing.
- Row marks (list editor, `js/rowmarks.js`; rules in `TestRule16RowMarkKinds`, `TestRule167RowMarks`): the kind of problem is the mark's shape, from icons that already mean it (broken chain, sort arrows, no-entry, two sheets, swap, the game log's page, shut eye, clock), the severity its colour and weight: an error red on a soft red tile, a warning amber and bare; a reminder keeps its muted status icon (ⓘ, clock, dashed circle) and never stacks. Several marks share the one slot, the worst at its right edge so the column reads the worst of each row; the tile is the non-colour cue.
- The Mod library's state cell draws its state's mark before the words, in the words' colour.
- On Can it run the warning icon is filled for handle before launch and a half-muted outline for may cause errors; ⓘ is grey for worth knowing; a muted clock marks version-only rows.
- The app icon is the chibi Archo thinking, only her head and the hand at her chin, which comes in from the bottom edge, with a large question mark on a black tile, with a thin white rim and her silhouette in violet (#4F46E5) 6% up and to the left (`internal/icon/archo.png`, closer below 48 px: `archo-small.png`; the user's call, 2026-12-31). The earlier portrait is kept as `docs/assets/portrait.svg`.
- The small mark (`pearlMark`, pearl.js): Pearl at rest drawn once (the idle figure, the pearl just left of the crossing with her tail up to the top lobe), in her greys whatever the accent, 14px before the Archo name in log analysis and on the Archo row of the settings and the guide; the sidebar has none. It replaced the bow from the portrait (2026-12-16, the player's call).
- Choice controls: the selected segment uses `--seg-thumb` and `--seg-edge`; a single-choice button has a right arrow; its menu names the field and checks the current option.

### 7.1 Motion (GUI)

- A page replacing its loading placeholder enters too, except the Game Config page, which clears the screen first.
- The sidebar highlight slides (position only); children expand their row and fade in, the arrow turns 90°; collapsed children leave the tab order.
- Numbers pulse softly on change; the status line fades each sentence in place, never sliding; placeholders shimmer without "loading…" text.
- The status line's state mark is Pearl (the player's "Pearl Motion", `js/pearl.js`; rules in `TestRule16StatusPearl`): a 16 px canvas leading the bar, before the position line and the sentence, the orbit in the theme's greys, the done / error / warn marks in green / red / amber. Warn (!) is RimArcho's own addition to her states (2026-12-15). She also turns for running background tasks when the line is at rest or its mark is 2 s old (2026-12-16). At rest she turns once when the window's watcher sees a change (04 §1.6) and her hover says what it watches; no endless idle motion, for the CPU target (2026-12-16, the player's call).
- The first-run guide's figure is 176px, behind the step card, and its face follows the guide state.
- The expression pack has 18 expressions.
- Archo's figure framing (40 : 27, head to chest, whole width, 18px headroom) never cuts hair or ribbons; slots are 200, 176, 140 and 112 px (the sidebar's).
- About 15 general tips, for easy-to-miss features: the problem, then how to solve it with the real key or label; two lines at 440px in every language; never "only RimArcho can"; never asks to type a command.
- On the pages that have her, no control lies under her head at any window size; a page that moves her keeps it so or turns touch off.
- Quick buttons (GitHub #62, #64; decided 2026-12-12): a 112 px figure under the sidebar's navigation, only while every navigation row still fits above her; else (a short window, the navigation on top, a sidebar under 136 px) a 30×26 head, a still, at the status bar's left end, thinking while the list is read, ponder or skeptic with problems, smug without. Neither while another figure is shown (one Archo at a time), with Archo off, or with ui.archo.side off. She peeks, each figure in its own area: where a page shows its own figure, the sidebar's sinks below her box's bottom edge (behind Feedback, 220 ms), then the page's rises from its own bottom edge (320 ms); back on a page without one, the sidebar's rises. She never crosses from the sidebar into the content (a flight across was tried and dropped 2026-12-13: it read as a flying head and mixed the two areas). Not with Archo animation still or motion reduced.
- Quick buttons open on a right click, a touch held still for 1 s (at 0.5 s her head is pressed down first, as before), q, or Menu / shift+F10 / Enter on her; a left click still pats and pokes her. They are round icon buttons (34 px, 44 px for a coarse pointer) in a band that arcs close over her head, left to right in the order of ui.archo.quick; only icons RimArcho has, save as its key cap `w`; the name and key of the button pointed at or focused show above the arc; numbers 1–6 show when opened from the keyboard; the arc turns away from a window edge and becomes a quarter circle at a corner. Esc, a click elsewhere, the window losing focus or a resize close them.
- A quick button runs the action's own command, as its key does, and she answers with an expression (sort smug, rescan think, check again ponder, undo shake, problems skeptic, export thumbsup, save and launch salute). Open work: new frames for a head tilt (sort) and a pinched cheek (rescan).
- Archo off (ui.archo.motion off; decided 2026-12-15): no figure anywhere (sidebar, status bar head, start-up screen, loading cards, guide, page placements) and each box that held one closes up, with no reserved width, height or gap; the window's icon is Pearl (§8.6). Text that names Archo (log analysis "Archo", Archo Monitor, the bow mark) stays.
- Holiday look (`js/holiday.js`, `TestRule16HolidayLook`; the user's idea, 2026-12-24): a Santa hat in her crayon style, 11 December to 8 January, wherever she is shown, low on the crown and flopped to the left so that her bow, her face and the stickers at her right stay visible. It is one picture over the baked clips, moved by `hat.json` (`scripts/archopack/hat.mjs`), never a second set of clips. From 25 December to 7 January the first visit to Diagnostics since the start opens with the year change (the user, 2026-12-24): one clip of its own (`year.webp`, `scripts/archopack/year.mjs`) in which she weighs the old digit against the new one, drops the old one, throws the new one into its place and ends on yum, not a laugh (the user). Her hands are as small as in her master drawing, palms up, fingers outward and thumbs inward, as far from her on either side; her shoulders carry the arms and her eyes go before the hands. The digits are gold, the new ones red, drawn as strokes from the date on her palms, never in a picture. No setting of its own: the Archo row stills or removes it with her. The app icon and the TUI stay as they are.
- Placements: five pages keep one figure each across redraws; the expression follows the page state; a figure is never cut (its slot hides until it fits). The per-page placement and state-to-expression lists are a looks decision.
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
- The TUI hint line draws keys plain (brighter than the label); only the context row's page actions are bold.
- Run `go test -count=1 -run 'TestStyleRules|TestUI|TestEndlessAnimations' ./internal/surface/gui/` while working; the edit hook runs it, shell edits skip the hook. A rule that can be checked by reading the source goes into these tests in the same commit.

### 7.4 Accent themes (GUI)

- Known limitation: white on level 9 of some light Radix scales is below 4.5:1.

### 7.5 Colour picker (GUI)

- A popover below its anchor (above when there is no room, 8px inside the window), styled like the other popovers: presets, a hue/saturation wheel, a lightness slider, a before/after preview with the hex field, and "use colour".

## Kept until their guard is checked

A mutation check of these rules' tests was not done; the rule stays here until it is (docs/prune/rules.tsv).

- §7: Dates and counts use the locale's @date.short/@date.long/@plural; Russian counts as label and number; view.Plural nouns carry three East Slavic forms
- §7: English keys are written for many; english-one.json rewrites the whole sentence for 1, applied by Go Tf, view.Text and the window's Tf; every counting key has rules
- §7: CLI or app text the window shows goes through view.Text / view.CLILine; English left in the Chinese interface is flagged
- §7: TUI icons: compatibility glyphs by default, Nerd Font FA4 range with ui.icons nerd
- §7: Status icon appears only for a finding or hint; hover explains, click pins; popover --pop-bg, hairline, shadow, selectable text
- §7: Both icon sets are one cell wide with EastAsianWidth off; ambiguous terminals should use compatibility mode
- §7.1: Five motion tokens (--t-press 120, --t-enter 200, --t-exit 150, --t-layout 250, --t-flash 400 ms); --ease for entry, --ease-in for exits; only tokens used
- §7.1: Press feedback: darker tint in the control's shape with a 2px top shade, at once, no transform or transition; key echo 120 ms; pending/done show spinner or check, same size
- §7.1: Endless loops (spinners, shimmer) run only while work runs (endlessWhileWorking); own-timing animations are listed in the checks
- §7.1: Archo start-up screen: shown from 0.21 s after start until the first page draws, 200px figure with one tip; a start under 0.21 s shows nothing; dialogs remove it
- §7.1: Loading cards appear only after 0.21 s; tips change every 8 s; first-run guide page shows only guide tips; grid placeholders span all columns
- §7.1: First-run guide figure 176px behind the step card; expression follows the guide state; each new expression plays in, three loops, out, then idle
- §7.1: 18 expressions; waits rotate seven calm ones, one per wait, turn kept across starts; long wait moves on every 4 s
- §7.1: Animated means only baked clips joined at seams, never a still or crossfade: loop, in, out, bridge, idle on one 2.4 s clock of 36 phases
- §7.1: A program is spliced clips in one <img>; replaced only at a seam; next fetched and decoded beforehand; a missing clip falls back to the still
- §7.1: Still: motion still, prefers-reduced-motion or settings › motion reduced show only stills; off shows nothing
- §7.1: Touch: only figures at rest with motion allowed; only the head outline (.archo-hit clip-path) takes the pointer; no hit area on start-up/loading or without motion; no text, tooltip or icon
- §7.1: Press takes no focus and no selection; only the first pointer's left button; wheel scrolls the page
- §7.1: A touch starts only in the idle and its bridge; never during in/loop/out or between two expressions of one answer
- §7.1: Pat (sideways 4px/6px touch), hold (0.5 s), poke (≤0.35 s) behaviours with face rotation
- §7.1: Requests wait during a touch or answer; only the latest plays right after; out-of-view requests play on return; errors and runs are always also said in words
- §7.1: Ends: let go, blur, pointercancel, lost button, dialog, language change settle; leaving page/off screen/hidden/motion change stop at once; redraw keeps a pat
- §7.1: Touch files read only under the pointer via one /archo/archo-s/pat/all request; ≤30 MB decoded; all freed when settled; Blob fallback without ImageDecoder; a damaged file ends the touch
- §7.1: Idle cycling every 45 s through each page's calm set in calm states only; state expressions never cycled; motion still/off/reduced stop it
- §7.1: No backdrop-filter blur
- §7.2: TestWording fails on Avoid-column terms in Chinese (@retired. entries) and on retiredEn English words; inconsistent translations of one key fail; exemptions in wordingExempt
- §7.3: Two radii: --r-lg 12px cards/panels/menus, --r-sm 6px small blocks; circles and pills excluded; no third value
- §7.3: No left vertical lines or colour bars; quotes 14px indent muted; sidebar child tree guide allowed
- §7.3: Motion uses ease-out with a 250ms base (see §7.1)
- §7.3: Keys are key caps (kbd via keyCaps), never plain text; several keys separate caps; enter shows ↵; TUI bold key text
- §7.3: TestWording rejects middle dots in translation maps, view.Text and GUI literals; Search files summary and UTF-8 labels are exceptions, and " · " joining two facts in a label-style line ("Ready · 1 to review", decision 2026-12-13, GitHub #78)
- §7.4: Custom accent: one #rrggbb stored lower case; config set rejects other forms and keeps the old value
- §7.4: ui.theme auto follows the OS; light/dark manual ignore OS changes; cached theme applied before styles load; Init.theme syncs; works without localStorage
