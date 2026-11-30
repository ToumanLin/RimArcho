# 16 · Interface · Visual design, motion, interface wording (§7)

> Part of [16 · Interface](README.md). Section numbers run through all of 16 and stay unchanged when split across files.

## 7. Visual design

**Principles** follow the refined minimalism of magpie and Linear:
1. **The TUI has no borders.** Blank space, two-cell indentation, and muted subheadings separate areas; there are no boxes or rules. The GUI uses magpie cards: a quiet base with hairline borders (`--hairline`, §7.3) and 12px corners.
2. **Use one accent.** The palette has an accent, success green, error red, and warning amber. The accent marks what the player is operating: the cursor, selected name, focused heading, or input prompt.
3. **Most text is gray.** Most characters use the secondary or faint color; only the object being operated is bright.
4. **The cursor uses a faint background and a changed text color; selection uses a faint accent background.** The cursor row has a faint background, and its name becomes accent-colored when focused; the TUI also adds ▸. Selected rows use a faint accent background. Solid backgrounds are reserved for pills, such as the current Game Config or focused filter. **Do not add a left vertical line or color strip to any box, row, or card to indicate selection, the cursor, or emphasis.** The TUI follows the same rule: selected rows have a full-row accent tint, with a deeper tint for the selected cursor row.
5. **Bold indicates identity only**, such as Mod names and headings. Do not use italics, underlining, or inverted colors. A link may underline on hover or keyboard focus. The exceptions underlined at rest are the coloured first tag (§3.8), Mod-name links inside Can it run text, and the identity question's text-styled answers. A Mod log keeps its own `<i>` markup.
6. **Hide developer terms.** Finding codes, #id, decl, and lineage belong only in technical information, the CLI, or MCP. The exception is the package ID, shown in details by default. See §7.2 for interface names.
7. **Keep the interface still.** The TUI has no animations or spinners; the status line uses … for work in progress. GUI motion only explains what changed or where something went (§7.1). It is brief and is disabled under `prefers-reduced-motion`. The one exception is Archo's figure (§7.1 "Archo figure"): while she is on screen she stays alive with a cheap calm idle (about 2 % of a core, §10 "Nothing moves at rest"), which stops while the window is hidden or long in the background or she is off screen; she is a still under `prefers-reduced-motion` or when the player chooses still or off.
8. **Each TUI row occupies one line**, with no line spacing. Ellipsize overflow and state the hidden count, for example 12 more. Detail text wraps (§4.1).
9. **Show quantities, not sentences about them; keep the sentence underneath.** A count, proportion, progress, state, comparison or change that can be read at a glance is drawn: a bar, stacked bar, meter, status icon, + − ↕ mark or small timeline, in the styles that exist (`.prog`, `.sv-nbar`, `.rv-meter`, `.sv-chart`, the §7 icons). The words are never deleted. The view model keeps the full sentence (§1), the visual carries it as its accessible name or description (§11 A10) and as a tooltip on hover and keyboard focus, and CLI and MCP output (13, 14) is unchanged. A visual does not carry a fact by colour alone: a hatch, an icon's shape or a printed number carries it too. Reasons, actions and names stay text. The TUI keeps text unless its row has room for a block bar.
   - In the GUI a visual is an element with `role="img"`, `"meter"` or `"progressbar"` and a non-empty accessible name (`aria-label` or `aria-labelledby`); `visTip` (`membar.js`) sets the role, the name and the tooltip together, and makes the visual focusable when it carries a number that is not printed beside it. `TestUIRules` fails on such a role set without a name.
   - **Memory bars** (V1): RAM and VRAM are one stacked bar each, `[in use][estimate][free]` on the computer's capacity, the capacity printed after the bar and the graphics card's name small after VRAM's. In use is grey, the estimate the accent with its low–high range hatched, free the track. An estimate past the capacity runs beyond the track's end in red and the capacity turns red; with the capacity unknown the estimate is drawn alone and `—` is printed; with no estimate yet only in use and free are drawn. Can it run's RAM / VRAM item (§2.4), All lists' loaded memory (§2.17, the estimate split into the game and DLC, lighter, and Mods) and the launch warning (§2.3) use it; each bar's name is the sentence it replaces (`view.MemoryBar.Text`).
   - **Smaller visuals**: Can it run's heading (§2.4), when something is to handle, is the list's name as a pill (amber when it is only open here, not current) and the conclusion as one icon in its colour with a few words (§2.4 "The conclusion"); the heading's sentence names it (V2). Saves' "what this save needs" bar (§2.11) takes keyboard focus and shows its counts as its tooltip, with no tooltip per segment (V9). Background tasks (§2.16) show a done or failed task or item as its ✓ or ✕ alone, the word kept for assistive technology and as the tooltip; other states keep their word (V11).

**The TUI palettes** use the following colors; `ui.tui.theme` picks dark or light (§9.2):

| Role | Dark | Light | Use |
| --- | --- | --- | --- |
| Text | `#E6E6E6` | `#1C1C21` | Names, values, keys |
| Secondary | `#858B99` | `#5F5F68` | Explanations, hints, authors, area headings |
| Faint | `#5C6270` | `#8E8E97` | Numbers, digits, unfocused content |
| Accent | `#A5B4FC` | `#4F46E5` | Cursor, selected names, focused headings, prompt |
| Pill | `#2C2E4A` | `#E4E3FB` | Current page on the navigation row, focused filter |
| Focused row | `#1A1C24` | `#F0F0F4` | Cursor in the focused area; current subpage on the context row |
| Selected row | `#232539` | `#ECEBFB` | The whole selected row, including wrapped continuation lines |
| Selected cursor | `#303450` | `#DCDAF8` | The whole selected cursor row in the focused area, including continuation lines |
| Success | `#7EE2A8` | `#188A50` | ✓ result |
| Warning | `#F2C46D` | `#B45309` | Warning icons and counts; magpie has no warning color, but Mod management must distinguish a failure from a possible problem |
| Error | `#FF8A80` | `#D64545` | Error icons and failed results |

Both palettes draw text on the terminal's own background. Each role also names an xterm-256 and a 16-colour stand-in (`theme.go`), chosen by hand for terminals without 24-bit colour, such as a plain xterm on Linux: the nearest matches would put faint text on a same-grey selected cursor row in 256 colours, and turn the light pill magenta and warnings red in 16. In 16 colours selected and selected-cursor rows share one background; ▸ marks the cursor. Secondary and faint are lighter than in earlier versions so that they stay readable on common dark terminal backgrounds; area headings use bold secondary rather than faint.

**Log colors** (§2.10) are an exception to gray text. Raw log rows use the game's log-window colors: Error red `#ff6666`, Warning yellow `#ffeb04`, and Message white. A Mod message's `<color>` is retained. The light theme adjusts contrast without changing the hue. Interface text and icons retain the palette above.

**The GUI palette** comes from magpie's `app.css`, under MIT, with the copyright notice at the top of `style.css`. CSS variables define the colors. **The day/night control in settings > interface determines the effective theme** (§7.4). The dark values are background `--bg #1a1a1e`, card `--card #232327`, pill `--pill #2d2d33`, line `--line #333339`, text `--fg #ededf1`, secondary `--fg-2 #b9b9c1`, `--muted #8b8b94`, faint `--faint #56565f`, accent `--accent #a5b4fc`, soft accent `--accent-soft #2b2c47`, selection `--sel #33345a`, success `--green #6fd99b`, error `--red #f28b82`, warning `--amber #f2b544`, and log `--log #f5a97f`. The light values are in `style.css` :root, with accent #4f46e5. Rows are 28px high with 13px text.

**Card spacing:** all horizontal and vertical gaps between rounded cards use `--card-gap`, 4px, with no other value. This covers the editor columns; details, staging, and history in the third column; left filters and the list or details below them; Mod library filters and table; log and change-history columns; task columns and right-side cards; and All lists columns. **Gaps between cards sharing a fixed space are draggable** (§3.1 rule 10). Double-clicking resets them, and sizes persist in `ui.gui.<page>.*`. New cards of this kind must include splitters (`TestUISplitGrids`, below). Gaps between content-height cards stacked down the page are not draggable: Can it run sections, settings groups, and the six full-detail sections. A draggable gap remains visibly 4px wide, but its hit area extends `--grab`, 3px, into each card, for about 10px total. The resize cursor, the accent hairline on hover (§7.3), and double-click reset still apply. The sidebar's right-edge hit area is 6px, inside the sidebar.

**Fonts:** see §7.3 for sizes. The TUI uses the player's terminal font (§9.2). The GUI uses the system fonts Segoe UI Variable Text, Segoe UI, and Microsoft YaHei UI, with tabular numbers and Cascadia Mono for code. In Japanese (`<html lang="ja">`) Yu Gothic UI and Meiryo UI take YaHei's place, so kanji are drawn in their Japanese shapes. In Korean (`lang="ko"`) Malgun Gothic takes YaHei's place, since Segoe UI has no Hangul. Segoe UI and Cascadia Mono draw Cyrillic themselves. Russian runs about a third longer than English, so layouts make room instead of cutting a word: the details' field names (`.frow .k`) get a wider column in Russian (`--field-k`) and wrap between words, and a tag chip never breaks inside its name.

**Wording** follows these rules:
- The Chinese UI uses short sentences beginning with a verb, for example enable Vehicle Framework rather than perform enable operation.
- Subheadings are short and muted, such as Enabled 485, description, and needs.
- An empty state has one sentence that identifies the key to use, for example staging is empty; t stages selected mods.
- Do not use middle-dot separators (§7.3).
- An unknown value appears as a faint — rather than the word unknown.
- Every UI string has a Chinese translation; GUI tests check every string used by the pages. Chinese is the reference locale: every other bundled locale (Japanese, Russian and Korean: `locale/ja/`, `locale/ru/`, `locale/ko/`) has exactly its keys with the same placeholders (`l10ndata.TestLocalesMatchChinese`), so a new string needs its Japanese, Russian and Korean text in the same commit. A translation that puts the arguments in another order than the English key indexes them (`%[2]s`; Go and the GUI's `Tf` both read the index); `l10ndata.TestLocaleArgumentOrder` formats every text with the key's argument kinds. Dates and counts use the locale's `@date.short`, `@date.long` and `@plural` from `_extra.json` when it has them, English formats otherwise. Russian nouns change with the number, so Russian counts are written as a label and number (`модов: 485`), and the nouns the interface counts (`view.Plural`: mod, class, colonist, faction) carry their three forms in `@plural.<noun>` (`%d мод|%d мода|%d модов`, chosen by the East Slavic rule); only these keys may exist outside Chinese.

**Icons:** the TUI defaults to the compatibility Unicode characters below. With ui.icons nerd, it uses Nerd Font's Font Awesome 4 range, U+F000–U+F2E0, which all Nerd Fonts include (§9.3). The GUI uses simple custom SVGs in `js/icons.js`, with the same meanings. **No new icons without a request:** a screen or mock-up uses only the icons that exist here and in `js/icons.js`; a new one is added only when the user asks for it. An icon that needs an explanation to be understood carries nothing: use a word, a position or nothing.

| Meaning | Nerd Font | Compatibility | Color |
| --- | --- | --- | --- |
| Official source: Core and DLC | shield `U+F132` | `⬥` U+2B25 | Faint |
| Workshop including SteamCMD | steam `U+F1B6` | `◉` U+25C9 | Faint |
| Local | folder `U+F07B` | `▢` U+25A2 | Faint |
| Locked Workshop copy | clone `U+F24D` | `⬦` U+2B26 | Faint |
| Git | git `U+F1D3` | `∆` U+2206 | Faint |
| Error causing load failure | times-circle `U+F057` | `⨯` U+2A2F | Error red |
| Warning of a possible issue | exclamation-triangle `U+F071` | `!` | Amber |
| Corpus hint; counting follows §5 | info-circle `U+F05A` | `ⓘ` U+24D8 | Secondary; a circled i in the GUI |
| Only the game's version is not declared (`StatusVersion`, §5) | clock-o `U+F017` | `◷` U+25F7 | Muted; a clock in the GUI |
| Last-run error | bug `U+F188` | `◍` U+25CD | Error red |
| Unloadable disabled residue | ban `U+F05E` | `◌` U+25CC | Faint |
| No problem | Hidden | Hidden | — |
| Different from the game's list | circle `U+F111` | `⬤` U+2B24 | Accent |
| Locked, Core immovable | lock `U+F023` | Hidden | Faint |
| Update or change | refresh `U+F021` | `⇣` U+21E3 | Secondary |
| Dependency | link `U+F0C1` | `›` U+203A | Secondary |
| Staging | inbox `U+F01C` | `◫` U+25EB | Secondary |
| Launch | play `U+F04B` | `►` U+25BA | Text |
| Save | floppy `U+F0C7` | `↲` U+21B2 | Text |
| Automatic sort | sort-amount-asc `U+F160` | `↨` U+21A8 | Text |
| Search | search `U+F002` | `/` | Secondary |

- The source and status icons sit in dedicated row slots. A status icon appears for a finding or corpus hint and is absent otherwise. In the GUI, hovering explains it and clicking pins the explanation (§5). The popover uses `--pop-bg`, a hairline, and `--shadow`; its text is selectable (§3.1 rule 13).
- Aliased Mods in the window carry a small pencil beside the name or copy label. The original About.xml name is available on hover and in the row's accessible description (§4.1).
- The lock icon is not shown; the `official.order` finding expresses Core's position.
- Both modes share the cursor ▸, success ✓, prompt ❯, and progress … markers, all drawn in one cell. Failure uses times-circle in full mode and ⨯ in compatibility mode; Cascadia Mono lacks ✗.
- Compatibility glyphs have East Asian Neutral width N. Their width is 1 with either value of runewidth's EastAsianWidth, and default Cascadia Mono has a one-cell glyph for each. Nerd private-use icons and … have Ambiguous width A, so RimArcho must disable EastAsianWidth when measuring. A terminal that renders ambiguous characters in 2 cells, such as WezTerm with treat_east_asian_ambiguous_width_as_wide or some CJK consoles, will misalign Nerd icons; use compatibility mode there. `TestIconWidths` verifies that both icon sets occupy one cell.

**The app icon** is the player-supplied `internal/icon/portrait.svg`, a 1024×1024 vector with a #4f46e5 outline glow. It is also Archo's image (§8.6).

**The bow mark** uses the portrait's upper-left bow where the portrait would be too small to recognize. The GUI draws a simplified version through bowMark in `js/icons.js`: three wings and a knot, with a lower-left glow matching the portrait's lighting. bowMark(24) adds a light face to each wing; bowMark(16) uses solid shapes. The brand colors are fixed regardless of the chosen accent. In the light theme the glow is #4f46e5; in the dark theme it is #a5b4fc with a #4a4d5c gray outline so the black wings remain visible. It appears as a 14px mark, using the 16px drawing, before the Archo name in the game log's Archo log analysis card and on the ask Archo to analyze button. Archo task rows will use it too (§2.11). The portrait is reserved for larger displays such as the Archo panel. The sidebar has no mark (§2.1).

**Choice controls** follow §3.10. A selected segment uses `--seg-thumb` and `--seg-edge`, and unselected text uses `--ctl-fg`. A single-choice button has a right-side arrow. Its menu shows the field name at the top, a check to the left of the current option, and a rounded highlight. Keyboard focus has a separate background. The panel uses card colors, a hairline, and the menu shadow; both themes share the existing variables.

### 7.1 Motion (GUI)

Five durations are defined in `style.css` :root. Entry and movement use the ease-out curve `--ease`, cubic-bezier(.2, .8, .2, 1), with a 250ms base. Exits are faster and use `--ease-in`, cubic-bezier(.4, 0, 1, 1).

| Variable | Duration | Use |
| --- | --- | --- |
| `--t-press` | 120ms | Hover, press, color fades |
| `--t-enter` | 200ms | Page, menu, and status entry |
| `--t-exit` | 150ms | Menu close and card collapse, with ease-in |
| `--t-layout` | 250ms | Row movement, sidebar highlight, expansion, number pulse |
| `--t-flash` | 400ms | The fading flash on changed rows and Launch's arrival |

A delay after the duration is free, for staggered entries. Endless loops (spinners, shimmer) set their own period and follow `endlessWhileWorking`. A few animations keep their own timing by design, such as a Can it run item's 1.6s highlight after a jump and Launch's fill; the checks list each one.

Menu closing and card-content collapse use the exit duration and ease-in curve. Layout movement and FLIP in `motion.js` share the 250ms timing.

The motions are implemented in `js/motion.js` and the motion section of `style.css`:
- **Page entry** fades in and rises 4px. A redraw of the same page after an action or subview switch has no motion. A page that replaces its loading placeholder also enters this way (`screens.js` `page`); the editor's lists and head do the same when they replace theirs (`lists.js` `openEditor`). A fast read therefore fades in from the emptied page in one step.
- **The sidebar highlight** slides from the old entry to the new one. Its size changes immediately; only its position is animated. Children have their own highlight that slides within the same entry.
- **Sidebar children** expand their grid row from 0fr to 1fr using the layout duration, fade in using the entry duration, and rotate the arrow 90°. The old children collapse while the new children expand, and following entries move smoothly. The highlight slides directly to the final destination that motion.js computes from the expanding and collapsing children. Collapsed children are excluded from the tab order.
- **List changes** include enabling, disabling, moving, sorting, undoing, and dragging. Before an action, the visible Mod rows' positions are recorded. After redraw, surviving rows move from their old positions using FLIP. Affected rows flash a soft accent and fade over `--t-flash`; if the affected rows are unknown, moved or new rows flash. Only the rendered virtual rows, a few dozen, are processed, with one style calculation per batch.
- **Numbers** softly pulse on change: sidebar badges and counts, list headings, Can it run section counts, and the unsaved count.
- **The status line** fades each new sentence in, in place; it does not slide (sliding moved the bar on every message).
- **Loading placeholders** shimmer in lazily loaded game logs, log details, and full-detail pages without loading… text. Screen readers retain the original text.
- **Cards and overlays** retain their existing slight scale and fade.
- **Archo figure** (`js/archo.js`, `js/boot.js`, assets in `assets/archo/`): Archo's chibi figure keeps the player company in three places while the player waits, and on five pages (Placements below).
  - **Start-up screen.** From 0.21 s after the page starts until the first page or the first-run guide has drawn, the window shows the figure centred, 200 px wide, with one usage tip below it. A start that finishes within 0.21 s shows nothing. `boot.js` chooses the expression before `Init` from the cached setting and shows its loop (its still with motion still or reduced); the tip follows `Init`, and the figure stays the same image unless `Init`'s setting differs from the cache. A dialog at start (the Workshop install offer, the managed-folder question) removes the screen first.
  - **Loading cards.** `beginPageRead`'s placeholder card holds a 140 px slot on the left and, on the right, a tip line above three shimmer lines. The whole card, with the figure and the tip, appears only after the read has taken 0.21 s (`style.css` `.page-loading`); a faster read shows no placeholder, so the page does not flash a small card before its content. The card stays in the page from the start for `pageLoading()` and screen readers. The tip changes every 8 s in a long wait. On the first-run guide's page, the tips are the ones about the guide itself (`first`). The general ones stay out: that card shows only while the guide opens, usually one tip long, and they name pages a player without a game cannot use yet; the start-up screen shows them first at every start. On a grid page (home, file search) the placeholder and a read error span every column at their own height.
  - **First-run guide.** A 176 px figure at the right end of the step bar, standing behind the step's card, whose top edge hides her below the shoulders (16 §2.15); shown at once. Its expression follows the guide: wink at step 1, ponder on the download way, neutral once a managed folder is set, think while a download or scan runs, salute when it is done, surprised at an error. Shown at rest, each new expression plays in, three loops (7.1 s) and out, and she idles (below).
  - The pack has 18 expressions: cry, derp, dizzy, laugh, neutral, ponder, salute, shake, skeptic, sleepy, smirk, smug, spiral, surprised, think, thumbsup, wink and yum. Waits rotate the calm expressions neutral, smug, laugh, wink, think, ponder and yum, one per wait in turn (the turn is kept across starts), and a long wait moves to the next one every 4 s.
  - Every figure uses one framing (aspect 40 : 27): head to chest, the baked frame's whole width, because her hair swings to both edges, and 18 px (of 400) above the old top of the bake, so hair, ribbons and gestures are never cut at the top or the sides; she ends only at the bottom, by a fade (start-up screen, loading cards) or behind a card (the guide). crayon-rig bakes 20 rows above that edge (`--top 59`), so the ribbon tip is drawn whole, with at least 4 px clear above it; before, it was cut at the bake's top row in 12 of the 18 expressions. The framing is wider than the puppet's was, so the slots are wider (200, 140 and 176 px instead of 176, 120 and 156) at no more height than before.
  - **Animated means only baked clips, joined where they meet.** With `ui.archo.motion` live (§2.14) and motion allowed, a figure never shows a still and never crossfades. crayon-rig bakes every clip on one 2.4 s clock of 36 phases (`engine/bake/bake_clips.mjs`; the pack plays 66 ms a frame, a 2.376 s loop), so the end of one clip is one step before the start of the next:
    - `<e>`: the expression's loop, phases 0–35 (300 × 202 px, 36 frames, about 450 KB).
    - `<e>-in` and `<e>-out`: from the calm idle to the expression (phases 24–35, ending where the loop starts) and back (phases 0–11, starting where the loop ends), 12 frames (0.8 s), about 140 KB each. A transition is a blend of the two loops' parameters at the same phase, each parameter on its own share of the clip (eyes and mouth first, head and body last, as the live rig moves), with the effect stickers fading; it follows the path the rig itself takes when the expression changes, and both ends meet the loops exactly, so no 18 × 17 pair clips are needed.
    - `bridge`: the idle's phases 12–23, between an out and the next in.
    - `idle`: the calm idle, neutral with half the head sway, breathing, hair moving; two passes from phase 24 (4.75 s), the first with a blink. It shows every second frame except during the blink (8.4 frames a second), so it costs less than a loop.
    A figure plays a *program*: clips spliced in the page into one animated WebP (each clip starts with a key frame over the whole canvas; `archo.js` `splice`), in one `<img>`. A new program replaces the shown image only at a *seam*: the end of a loop pass (the next program then starts with that expression's out and the bridge) or the end of an idle pass or of the bridge (it then starts with an in). The next program is fetched, spliced and decoded beforehand, and a request waits for the first seam at least 0.3 s away, so a change of expression starts within one loop. A figure at rest (the guide, placements) plays a new expression as in, three loops, out and bridge (9.5 s), then idles for ever: she stays alive and never freezes on a frame. Waits (start-up screen, loading cards) loop their expression for ever, and a new one comes in through out, bridge and in. If a clip cannot be read, the still stands in.
  - **Pause.** The idle stops on its own first frame (`stills/idle@360.webp`, the frame the idle starts again from, so stopping and starting are seamless) while the window is hidden or minimised or the figure is off screen (`IntersectionObserver`; at once, as nobody sees it), or once the window has been in the background for 60 s (at the idle's next seam). Focus, visibility or scrolling her back into view start the idle again. Waits do not pause.
  - **Still.** With motion still, `prefers-reduced-motion` or settings › motion reduced, figures show stills (one WebP, 360 × 243 px, about 20 KB, frame 0 of the loop) and nothing else.
  - **Smooth loops.** The loops keep every frame crayon-rig bakes at 15 fps, all with the same delay. The first pack halved them to 8.3 fps (120 ms, a delay that is not a whole number of 60 Hz frames, so Edge showed them for 6 to 9 vsyncs) and played them 10 % fast (GIF stores centiseconds, so crayon-rig's 67 ms read back as 60 ms); the talking mouth flapped at 3 Hz, which 7.5 samples per second turned into jerks. The bake now has no talking (`--no-talk`: RimArcho has no chat, so Archo does not talk; each expression keeps its own mouth shape). A uniform 66 ms measured steadier in headless Edge than mixing 67 and 66 ms to hit 2.4 s exactly.
  - Figures need no GPU features; removing a figure's image frees its frames and revokes its blob. The pack is 14.5 MB for 18 expressions: loops 8.2 MB, in and out clips 5.2 MB (quality 60; quality 40 saved only 14 %), idle 0.5 MB, bridge 0.14 MB, stills 0.4 MB. It was 8.8 MB with loops only, 4.6 MB at half the frames, and the WebGL2 puppet before it 0.5 MB: the crayon texture redraws about a quarter of the pixels every frame, so clips compress little. `scripts/archopack/build.py` builds it from crayon-rig's clips baked with `bake_clips.mjs --no-talk --top 59` (`characters/archo/build/clips-notalk`, full-alpha PNG frames; crayon-rig `engine/bake/README.md` "Clips").
  - Figures fade in with `--t-enter` and out with `--t-exit`. Tips come from `view.Tips` (`Tips`), read once per window and language, the first time after the first wait and again at once when the language changes. An answer asked for before the change is dropped. A tip on screen becomes the same tip in the new language (lines keep a tip's place, not its text), or goes if the tips cannot be read. There are about 15 general ones (`any`), for features that are easy to miss, not basics such as undo, search or dragging; every start-up screen and other loading card goes through them in turn. Each starts with the problem, then says how to solve it, in one short sentence or two, with the real key or label. It fits two lines at 440 px in every language, never says that only RimArcho can do something, and never asks the player to type a command (§3.1 rule 14); it may say what `:` opens.
  - **Placements** (`archoSpot`): five pages keep one figure each across redraws, its expression following the page's state. A new expression plays in, three loops and out, and she idles; with motion still or off, or reduced motion, it behaves as the other figures (a still, or nothing and no extra space). Two ways to stand:
    - *Peek*: she hangs from the element before a card, at the card's right end (24 px in), and the card's top edge hides her last 12 px, below the chin. Where the page has less room above the card than her head needs, that element gets the missing height as top padding, only while she is shown: about 50 px on Uninstall. (Import and Feedback no longer peek, below.)
    - *Stand*: she closes a column, right-aligned under its last card, fading at the bottom.
    - She is never cut: if a box would clip her (the scroller's top, a pane's bottom) or a peek's card is narrower than four times her width, the slot is hidden until she fits again (`ResizeObserver`).
    - **Can it run**: stands at the bottom right of the rail's blank space, 176 px, or after its last block when the blocks reach down to her; under 900px, where the rail is a strip above the list, she is not shown. Clicks pass through her (`pointer-events: none` on every figure). A redraw (every live poll while the game runs) puts her where she stood and decides her place before the page is painted (`needsArcho` returns the check that `drawNeeds` runs once the page is in the document), so she never shows in the other place for a frame; she goes back to the corner only with 24 px of room to spare (`NEEDS_ROOM`), so blocks that end near her line do not move her to and fro. (Until 2026-11-30 she stood in front of the last-save card in the left column; earlier placements were compared in docs/design/2026-11-20_can-it-run-archo-spot.md.) Think while the files are checked; surprised when the game cannot start; skeptic at other things to fix before you start; ponder at last run's errors; thumbsup when there is nothing to handle; neutral before the first check.
    - **Feedback**: stands at the right end of the right card's head, the problems and buttons to her left, over the form (and over My reports), 176 px (`ARCHO_PAGE` in archo.js, as on Can it run, Import and Tasks; 128 px and above the card until 2026-11-22). She has the head's last column, so she covers no control; at a 1,050 px window the buttons wrap to two lines beside her. Neutral; think once a problem has a title or an answer; ponder while sending; salute once sent; cry when sending failed; wink when the page opened at an unseen reply.
    - **Import**: in the middle of the empty right pane, 176 px, over the words that say a file can be dropped (the user's sketch, 2026-11-20); with a result she stands at the right end of the result card's head, at the same size (§2.18). Neutral; think while a list is read, a pack added or another manager's data moved in; smug at a preview; think while an import runs; thumbsup when a pack is added or a move-in finished without failures; skeptic when some parts failed; shake at an error or a refused drop.
    - **Uninstall**: peeks over the plan card, 140 px, and over the progress card while it runs. Cry at the plan; skeptic when uninstalling is blocked; think while it runs; salute when done; dizzy when it failed.
    - **Background tasks**: stands at the foot of the "every item" pane when the selected task has no per-item list, 176 px. Think while it runs or waits; thumbsup when done; skeptic when partly done; cry when failed; neutral when stopped; sleepy with no task selected.
    - **Idle cycling.** While a page is in a calm state and nothing changes, she moves to the next of the page's calm expressions every 45 s: from the idle's next seam, in, three loops, out, and back to the idle. A state expression (an error, a run, a sent report) is never cycled away; a redraw in the same calm state keeps her turn. Motion still or off and reduced motion stop it. Calm states and sets:

      | Page | Calm states | Calm expressions, in turn |
      | --- | --- | --- |
      | Can it run | nothing to handle (thumbsup), not checked yet (neutral) | neutral, smug, wink, smirk, sleepy |
      | Feedback | the empty form | neutral, ponder, think, wink, smirk |
      | Import | nothing read or running | neutral, ponder, think, smirk, yum |
      | Uninstall | the plan, not run and not blocked | cry, ponder, sleepy, neutral |
      | Background tasks | no task selected, a task done or stopped | sleepy, neutral, ponder, wink, yum |
      Cost (16 §10, 2026-11-20, headless Edge at 150 %, process tree, one 200 px figure, rounds 2 to 4 of four 15 s rounds; round 1 holds Edge's own start-up work; noise on this host about ±1 %): a blank page 0.07 % of a core, the idle 2.2 % (1.5–2.5), a playing 15 fps loop 3.5 %. A 5.5 fps idle measured 1.8 %, within the noise of the 8.4 fps one, so the idle keeps the smoother rate. The idle stops when nobody sees it (Pause); the native WebView2 figure is a VM check (release-vm-tests S6).

The following rules apply:
- Continuous or moving animations change only opacity and transform so WebView2 can composite without relayout or repaint. A flash uses a fading overlay instead of animating the background color; shimmer and progress use moving gradient layers. The exceptions are one-off 120ms hover-color transitions and the few sidebar grid rows expanding once over 250ms.
- Do not use `backdrop-filter` blur; WebView2 repaints it on every frame.
- Under `prefers-reduced-motion: reduce`, or with settings › motion: reduced (`ui.motion`, §2.14; the root's `data-motion="reduced"`), CSS sets all animation and transition durations to 0; `motion.js` skips FLIP, flashing, pulsing, and sliding. Every reduced-motion rule in `style.css` has a twin for `:root[data-motion="reduced"]`.
- **Nothing moves after it is drawn without a reason.** Scrollers whose content comes with data keep their scrollbar's room (`scrollbar-gutter: stable`: the editor lists, details, Mod library, pages, Can it run, tasks, updates, saves, Mod options, All lists). A filter chip is as wide as its bold label. The editor's list number column holds three digits. Placeholders hold the height of what replaces them (All lists' memory estimate keeps the last estimate's height). Sizes and the navigation layout saved as settings are restored before the first drawing from a copy in localStorage (`separator.js`, `shell.js`); the saved setting follows and wins.
- Scrolling triggers no animations.

### 7.2 Interface wording

Both languages of the GUI and TUI use the player's wording. Code and specifications keep internal names such as environment and Instance; CLI/MCP prose says Game Config. Stable command and protocol keys do not change. A plan in the specification is therefore a list in the UI.

English UI text is the translation lookup key, so changing it also requires changing the callers. Keys that app and modchanges supply in CLI wording, such as the current plan, keep that wording; `view.enText` overrides how the UI shows them. History operation names such as checkout, swap, and restore come from app operation codes and are mapped to player wording by stepWords.

`TestWording` in `internal/surface/cli` (`view.WordingProblems`) checks the language resources and command names. It fails if a Chinese text contains a term from the Avoid column below (its Chinese forms are the `@retired.` entries in the zh language resources, each with its replacement), or if the English contains plan, upstream, workspace, swap, pinned, checkout, not written, light pack, or full pack (`retiredEn`). A key translated differently within one JSON file or across files also fails, including supplemental resources; identical duplicates are allowed. English interface overrides live in `view.enText`. Necessary exceptions are listed in `wordingExempt`, for example decompilation.

| Domain concept | UI wording | English | Avoid |
| --- | --- | --- | --- |
| Plan / loadout | Current / new list, list history | list | plan, workspace |
| Enabled portion | Enabled | Enabled | enabled list |
| Three editor lists | Areas: Enabled, Disabled, Staging | areas | list, ambiguous with plan |
| Add or remove a plan entry, the same in the editor and library | Enable / disable, disable in every list | enable / disable; disable in every list | add to current plan, take out, remove from plan |
| Staging / stage restore | Stage / put back | stage / put back | — |
| save | Save; the editor button says Save changes / no changes, the count says N unsaved, and versions are saved versions | save; save changes / no changes; N unsaved; saved versions | write to game, unwritten, not yet written, written versions |
| checkout | Go back to this version; history step go back | go back to this version | load version, load list |
| External ModsConfig changes | Use outside change | use the outside change | load into list |
| Reset question (07 §4.3 "Reset") | Keep my list / use the game's list | keep my list; use the game's list | saying that the game did it |
| Environment (internal) | A play context with its own user data and current list | Game Config everywhere: the sidebar, Launch (01 Game Config), the switcher; remove Game Config. Its own page explains it with the line “Game Config = game version + Mod options; RimWorld starts from it”; an installation is a game version (“game versions on this computer”, §2.8; Chinese and Japanese: see glossary) | environment; game for this context |
| Game installation (internal only) | The physical installed game | game folder | showing an installation layer or grouping |
| Source | Mod folders in settings, source in filters and details, such as Workshop or local | mod folders; source | — |
| Instance | This one, another copy, N copies | this one, another copy | instance, Instance |
| Lineage | Copies of same Mod | copies of the same mod | Lineage |
| Copy | Only copies made by RimArcho in the backup library or a pack | copy | calling original Workshop installation a copy |
| pin / unpin; its copy (locked version) and folder (lock library) | Backup this version / stop using this backup; backup version, also as the source, for copies other managers pinned too; backup library | backup this version / stop using this backup (in a sentence: back up); backup version; backup library. CLI and MCP output and specs keep locked version and lock library | keep this version, pin, lock, locked version, lock library, including other tools' pins |
| scan / analyze | Re-read the Mod folders / check the list's problems again | rescan / check again; nothing else | scan again, read the mods, check the files again, rescan the mod folders |
| Upstream changed after lock | Newer version, use Workshop version | a newer version is out | upstream, original updated, use original; original means Core and DLC |
| library move-to-locked | Move into the backup library; always a move | move into the backup library | collect into the library, back up (it moves the folder) |
| swap | Switch version… | switch version… | replace with another copy, replace instance |
| unhide | Unhide | unhide | restore to game |
| trash | Recycle | move to the recycle bin | delete, reserved for real deletion: lists, DDS, uninstall |
| Installed Mods | Mod library | mod library | inventory |
| Allowed game versions (07 §1.6) | Game versions / reset default | game versions; reset to default | allowed / compatible versions |
| plan follow / unfollow / sync (07 §7.6) | Follow collection, unlink, catch up; add new only / also disable removed | follow a Steam collection / unlink / catch up with the collection; add new only / also disable removed | subscribe collection, subscription only for Steam Mods; sync |
| Build pack | Create / recreate / unfinished pack | create a pack | compile |
| Full / light pack | A pack always includes files; list-only sharing exports a RimArcho list, an export format also available through the pack page's export list action | pack; RimArcho list | full pack, light pack |

### 7.3 Visual rules

These rules are for the GUI; each rule states any TUI exception. The checks are listed below.

Launch (§2.3) is an exception: its sizes, rules, and radii follow its own design and are exempt from rules 1, 3, and 4. It still has four font sizes: 12px, 17px, 26px, and a responsive headline.

1. **Use two radii.** --r-lg is 12px for cards, panels, and menus. --r-sm is 6px for buttons, inputs, chips, thumbnails, and other small blocks. Single-choice buttons and segmented outer frames use the large radius. Circles and pills using 50% or 999px are excluded. There is no third value; the stylesheet uses the radius variables throughout.
2. **Nested corners are concentric.** When an inner element is within 8px of an outer edge, its radius equals the outer radius minus the padding. This also applies to switch thumbs and menu options. A card-edge block has a 6px gap, so 12−6=6, consistent with rule 1. Blocks farther from the edge are exempt.
3. **Use hairlines only.** All borders, separators, and menu-group rules use --hairline: 0.5px at `resolution >= 2dppx`, or 1px at 100% and 150% scaling, in a color lighter than --line. At those scales, 0.5px would blur or disappear. Do not use lines of 2px or more. Splitter hover lines use an accent hairline; quotes use indentation and muted text without a line.
4. **Use four font sizes, with a minimum of 12px.**

   | Size | Use |
   | --- | --- |
   | 12px | Secondary text, tables, subheadings, sidebar groups and children, badges, chips |
   | 13px | Body text, rows, buttons, sidebar entries |
   | 15px | Breadcrumbs, page names, summary titles |
   | 32px | Launch headline only |

   Add hierarchy through weight, color, or spacing, without extra sizes. This rule does not apply to the TUI, which has one terminal font size.
5. **Do not use middle-dot separators.** Space parallel facts apart by 12px in the GUI or 2 cells in the TUI. Use commas in sentences, an en dash for ranges, and a slash or › for hierarchy. Hint groups have wider spacing: 16px in the GUI or 3 cells in the TUI. Specification titles are exempt because they are not UI text; UI examples in the specifications use two spaces to represent spacing.
6. **Do not add left vertical lines or color bars** (§7 principle 4). Quotes use 14px indentation and muted text without a line. The sidebar child tree guide remains because it does not indicate selection (§2.1).
7. **Omit explanatory filler.** Keep a sentence only if removing it would lose information the player needs now. The page heading (§2.2) contains the current status or conclusion, such as Main colony not ready: fix these 2 problems, and page actions. It does not explain the page's purpose. Safety text, such as no game-file writes, belongs in a confirmation or tooltip. An empty state remains one sentence (§7 wording).
8. **Use eyebrows only when informative.** Text above the main title supplies a category or context absent from that title. Launch has no type or game eyebrow, because its 01 and 02 areas already name them (§2.3). Do not add uppercase English labels. Heading numbers are useful only as the focus keys 1–9 (§3.5); omit numbers that have no corresponding key.
9. **Align optically.**
   - Center icons visually with the text in boxes as high as the row, rather than aligning to the baseline.
   - All numbers use `tabular-nums`; numeric columns are right-aligned.
   - Round icons are 1px larger than square icons on the same row.
   - Button padding is equal on both sides, except that the icon side has 2px less to center the combined icon and text visually.
   - Align icons, names, and right-side counts to the same edges throughout a column, as in the sidebar (§2.1).
10. **Motion** uses ease-out for entry and movement, with a 250ms base. See §7.1 for the values.
11. **Text must not overlap.** At any width, text stays in its own column, wrapping or ellipsizing with the full text on hover. Addresses follow §3.1 rule 12 and never cover adjacent text, inputs, or buttons. In narrow windows, right-side controls wrap below the explanation. The TUI truncates to the terminal width and likewise prevents overlap.
12. **Page width follows the page's shape.** Pages with multiple list and detail columns fill the window with 12px side padding and draggable widths that reset on double-click, like the editor's 38% / 31% / 31% split. These include the Mod library, game log (list 62%), can it run (list 62%, 2026-11-30), All lists (list 38%), Search files (left 38%), Mod settings (table 55%), Feedback (templates 38%, as All lists: a list beside what it opens; 2026-11-22), Settings (groups 30%, as Feedback; 2026-11-27, until then the 960px column), packs, subscriptions, and tasks. **The panes' cards start on one line** (and, where the panes fill the window's height, end on one): whatever a pane shows over its content (a result's counts and buttons, a form's buttons, Archo) is the head of that pane's card, inside it, never a bar standing above the card, so the first card of each column has the same top (the user, 2026-11-22, of Feedback and Import). A lead or page heading over the whole page sits above both panes alike. The single-column game and texture optimisation pages share a centered 960px reading width, so labels and values stay close. The guide, uninstall, build, and exchange pages are 1200px wide. Two `.page:is(...)` stylesheet rules implement these widths.
13. **Keys are key caps.** A key shown in a button, a dialog button or the hint line is a cap (`kbd`: code font, hairline frame, small radius), never plain text beside its label: confirm [enter ↵], not confirm enter. Several keys for one action are separate caps; enter shows ↵. Every GUI key label goes through `keyCaps` (state.js). The TUI keeps its bold key text.

**Checks** enforce the rules:
- The GUI TestStyleRules reads `style.css`. It permits only var(--r-lg), var(--r-sm), 50%, 999px, inherit, and the calculated inner choice radii; only the table's font sizes; and only var(--hairline), with 0 or none to remove a line. It reports the source line and invalid value. It prohibits border-left, border-right, or `box-shadow: inset` accent bars.
- The GUI TestUIRules reads `style.css` and every page script. It also checks the interaction rules listed in §3.1 "Checks". For visual design it enforces these rules:
  - no `text-transform: uppercase` (rule 8)
  - no italics, and underline only on `:hover` or `:focus-visible` (§7 principle 5)
  - no `backdrop-filter` (§7.1)
  - transition and animation durations only as the `--t-*` tokens, and easing only as `var(--ease)` or `var(--ease-in)` (§7.1)
  - no literal colours outside `:root` token definitions and `:root[…]` theme overrides (§7)
  - no hand-made `<kbd>` outside `keyCaps` (rule 13)
  - no native `<select>`; use `choiceControl` (§3.10)
  - no `window.alert`, `confirm` or `prompt` (§3.1 rule 7)

- The GUI TestUISplitGrids (`split_grid_test.go`) reads `style.css` and the page scripts: a grid that puts cards side by side with a `var(--card-gap)` column is a multi-pane page, and the script that builds it must wire its gap with `wireSeparator` (§3.1 rule 10, Card spacing above); a plain spacer there fails, naming the grid and the script. That the panes' first cards start on one line (rule 12) needs the page's structure, so the node suites check it per page (`testdata/feedback.mjs`, `testdata/exchange.mjs`: each column of the grid starts with a card).

  Each failure names the rule's section. Exceptions sit in maps in `ui_rules_test.go`, each with its reason, and a listed exception that no longer matches fails. To add one, the specification must allow the exception first.
- **Run them while working:** `go test -count=1 -run 'TestStyleRules|TestUI|TestEndlessAnimations' ./internal/surface/gui/` takes a few seconds. In Claude Code, `.claude/settings.json` runs it after every Edit or Write under `internal/surface/gui/assets/` (`scripts/lint-hook.mjs`) and hands any failure back to the agent. Edits made through a shell skip the hook, so run the command yourself. The other static checks are in 17 §4 "Static checks".
- A rule that can be checked by reading the source belongs in these tests, not only in prose. When a new visual or interaction rule is added here, add its check in the same commit if it can be expressed as one.
- The `TestUI*` contract checks (§3.1 "Checks" lists the interaction ones) also require: the scrollers §7.1 names keep `scrollbar-gutter: stable` (the test maps each name to its selector); every Go `T` / `Tf` literal in view, the TUI and the GUI has Chinese text (pure formats and names listed apart); each `Tf` in JS and Go gets one value per placeholder (or up to its highest `%[n]`); page scripts call only `gui.API` methods, with uncalled methods listed and why; every event the page listens to has a Go sender.
- TestWording (§7.2) also rejects middle dots in translation maps and `view.Text` (`view.WordingTextProblems`), including GUI literals. The approved Search files summary and UTF-8 file-type labels (§2.9) are narrow exceptions.

### 7.4 Accent themes (GUI)

- Settings > interface > accent (`ui.accent`, §2.14) offers default, which leaves the existing indigo values unchanged without overriding variables, and 15 Radix Colors 3.0.0 scales: indigo, blue, cyan, teal, green, grass, orange, amber, red, crimson, pink, plum, purple, violet, and iris. Each has 12 light <name> levels and 12 dark <name>Dark levels. The original values are in assets/js/accent.js with the MIT notice.
- **A custom accent** is one `#rrggbb` colour (`ui.accent` stores it in lower case; `config set` rejects other forms and keeps the old value). `customScales` in accent.js derives a light and a dark 12-level scale from it in OKLCH: the named scale nearest in hue gives each level's lightness and relative chroma, the colour's own hue runs through all levels, and level 9 is the colour itself in both themes. Level 10 is level 9 slightly darker (light) or lighter (dark). Level 11, the text level, moves away from the surface until it reaches 4.5:1 on both `--card` and `--pill` of its theme. Colours outside sRGB lose chroma, not lightness. The variables below then follow the same table; `--accent-fg` on the light fill is white when that reaches 3:1, as the named scales' white does, otherwise level 12. `<html data-accent>` is `custom`.
- **Only four accent variables change.** Success green, error red, warning amber, and grays retain their values, following §7 principle 2:

  | Variable | Light | Dark |
  | --- | --- | --- |
  | --accent, fill, border, and cursor | 9 | 11 |
  | --accent-soft, pills and cursor tint | 3 | 3 |
  | --sel, selection | 4 | 5 |
  | --accent-fg, text on fill | White; level 12 for amber | 1 |

  All 12 levels are also exposed as `--accent-1` … `--accent-12`. Accent text uses level 11, `var(--accent-11, var(--accent))`, which is clearer on white than level 9.
- **Day/night selection** uses `ui.theme`: auto is the default and follows the OS; light and dark are manual choices. Grays, log colors, and accents use the same effective theme. A manual theme ignores system changes. The local cached theme is restored before styles load to avoid a flash, then `Init.theme` synchronizes the database value. If local storage is disabled, startup data still supplies the theme.
- **Changes apply immediately.** Init includes accent, and the root inline variables are set before first paint. Changing a setting refetches and applies the values without reloading the page. Manual light or dark selection switches immediately; OS changes apply only with `ui.theme=auto`. Swatches show the actual effective --accent color. A ring and ✓ mark the selection, and hover and adjacent text show the name. Default removes the inline variables. The TUI retains the §7 palette for every accent, a custom one included: it never reads `ui.accent`.
- A known limitation is that white on level 9 in some light scales has contrast below 4.5:1, a Radix tradeoff. Buttons keep 13px medium text.
- `internal/surface/gui/accent_test.go` verifies that each choice has 12+12 valid colors in accent.js and that a custom accent reaches Init; `internal/cmds/config_accent_test.go` checks the `#rrggbb` validation. New CSS rules also pass TestStyleRules.

### 7.5 Colour picker (GUI)

`openColorPicker(anchor, { value, presets, onPick, onClose, label })` in `js/colorpicker.js` is the shared control for choosing a colour; Settings' custom accent (§2.14) uses it. `value` is a preset name, `#rrggbb` or `""`; `presets` are `{ name, color, label?, ink? }`; `onPick` receives a preset name or a lower-case `#rrggbb`.

- **Layout**: a floating popover below the anchor (above it when there is no room, kept 8px inside the window), styled like the other popovers: `--pop-bg`, `--shadow`, `--r-lg`, a hairline frame. From top to bottom: the preset swatches, a hue/saturation wheel (hue is the angle, 0° red at the top, clockwise; saturation the distance from the centre), a lightness slider whose track runs black → the hue → white, then a preview (the colour before, striped for none, and the new one) beside the hex field, and “use colour” with its enter cap. The wheel is drawn on a canvas at the current lightness.
- **Picking**: a preset swatch picks at once. The wheel, slider and hex field change only the preview; Enter (anywhere but on a button) or “use colour” picks the wheel's colour. An invalid hex field is marked invalid and Enter does nothing. Esc, a click outside, scrolling the page, resizing the window, back (§3.1 rule 11), entering another page or the anchor leaving the page close it without a change. Clicking the anchor again closes it. Only one picker is open; it never opens over another overlay of its own kind.
- **Keyboard**: the picker opens with the focus on the wheel. On the wheel, ←/→ turn the hue by 2° and ↑/↓ change the saturation by 2 (shift: 10); the slider takes its native keys. These change only the preview, as a native slider would (§3.1 rule 1). Tab and shift+Tab cycle inside the picker. When it closes, the focus returns to the anchor.
- **Accessibility**: a dialog named by `label`; the presets are a named group of toggle buttons (`aria-pressed` on the current one); the wheel is a slider with the role description “colour wheel”, its value the hue and its value text the hue and saturation; the slider, the hex field (`aria-invalid`) and the preview (an image named by the new hex) are labelled. The anchor gets `aria-haspopup="dialog"` and `aria-expanded`.
