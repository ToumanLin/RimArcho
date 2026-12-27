# RimArcho's list editor in MyGo's native widgets: memory and smoothness

2026-12-26. Follows [2026-12-26_mygo-for-rimarcho.md](2026-12-26_mygo-for-rimarcho.md), which left the size of a native window's saving as a guess (90–140 MB in all). RimArcho at `78ef00629`; Wails v3.0.0-beta.28 as shipped; MyGo v1.0.0-beta.17 (`a50dce03`). The page is throwaway code outside the repository; `go.mod` is unchanged.

Claims are marked **[M]** measured here, **[R]** read in source, or **[I]** inferred. Memory is the private working set of the whole process tree unless another kind is named.

## Summary

**A native list editor uses 78 MB where today's window uses 242 MB just after start. The saving shrinks to 47–81 MB in the states where RimArcho sits unused, and can reach zero. It is under the 80 MB line only just after start, so it does not change the view that memory alone does not justify a rewrite.**

| 1,354 Mod copies, median MB | Native | Wails | Saved |
|---|---|---|---|
| 11 s after start | 78 | 242 | 164 (68 %) |
| After scrolling, a search and 30 Mods | 141 | 306 | 165 (54 %) |
| Two minutes idle | 97 | 144 | 47 (33 %) |
| Minimised | 98 | 178 | 80 (45 %) |
| Behind other windows, 75 s | 96 | 162 | 66 (41 %) |
| Behind other windows, 150 s | 99 | 146 | 47 (32 %) |

- **The 75 % saving is not reached in any state.** The best medians are 68 % here and 71 % on the 6,574-copy home, right after heavy use.
- **RimArcho's own Go data is now the larger part.** In today's window the Go process alone holds 66 MB at start and 84 MB when idle. The native page is that process plus about 12–13 MB. A total under 80 MB in daily use needs less Go data, and that work would help the Wails window equally.
- **WebView2's low memory level can close the gap.** When it takes full effect, the page process falls to about 9 MB. One of three runs on the small home and two of three on the large one then ended level with native (98 against 99 MB, and 140–142 against 140 MB).
- **Two gains are clear in every state:** private commit is about 330–700 MB lower, and GPU memory is about 38 MB against 94–384 MB.
- **Start is faster:** the native list is painted after 0.34 s. Today's Start page is ready after 0.89 s, and opening the editor takes another 0.04 s after the click.
- **Scrolling is no smoother.** Both hold 60 frames a second; the native page is slightly less even.

## 1. What was compared

Both windows run RimArcho's own Go code (the same `App`, store and view layer) on copies of one synthetic home, offline, in a 1,440 × 880 client area at 150 % scaling on a 60 Hz display. The PC is a fast desktop, so times are better than on players' machines.

The native page has the Enabled and Disabled columns with virtual rows, type icons, names, joined tag strips, source and problem marks, group headings with indent and folding, search while typing, selection, the details pane with the preview picture, both themes, and dragging in Enabled (shown, never saved).

The comparison favours the native page in these ways:

- It has no sidebar, action bar, filter controls, sorting, staging, or details actions. It also has no Archo.
- It opens straight on the list. Wails opens on the Start page and then goes to the editor by a click. The native process makes the same start calls and lets the Start page's data go in the same way.
- It gives its free heap back 10 s or so after a series of pictures. I added this after the first runs, when one of them kept 145 MB through the idle state. In Wails, pictures are decoded in the web engine, so there was no equivalent to add.

**The counterpart of WebView2's low memory level.** The native page follows RimArcho's own `memoryTarget` policy: minimised at once, after one minute behind other windows, after two minutes without input. At that point it returns the free Go heap to Windows. It drops a picture's pixels once they are uploaded, and MyGo itself releases textures after 2 s without a frame. [R]

## 2. Memory

### 1,354 copies

Median, with the lowest and highest in brackets, in MB.

| State | Native | Wails | Saved | of it Wails' Go process | Runs |
|---|---|---|---|---|---|
| 11 s after start | 78 (78–79) | 242 (229–247) | 164 MB, 68 % | 66 (65–70) | 6 |
| After use | 141 (102–144) | 306 (292–344) | 165 MB, 54 % | 87 (67–104) | 6 |
| 2 min idle | 97 (96–98) | 144 (143–171) | 47 MB, 33 % | 83 (82–86) | 6 |
| Minimised, 15 s | 98 (97–99) | 178 (153–186) | 80 MB, 45 % | 84 (82–86) | 6 |
| Minimised, 75 s | 102 (102–103) | 183 (171–187) | 81 MB, 44 % | 83 (82–83) | 3 |
| Restored | 107 (105–110) | 188 (182–199) | 80 MB, 43 % | 84 (82–86) | 6 |
| Behind, 75 s | 96 (95–97) | 162 (126–195) | 66 MB, 41 % | 76 (67–86) | 6 |
| Behind, 150 s | 99 (97–99) | 146 (98–155) | 47 MB, 32 % | 71 (70–71) | 3 |

| State | GPU native | GPU Wails | Commit native | Commit Wails |
|---|---|---|---|---|
| 11 s after start | 37 (37–38) | 94 (81–116) | 182 (181–184) | 690 (654–710) |
| After use | 39 (39–39) | 384 (346–410) | 255 (214–258) | 842 (769–860) |
| 2 min idle | 39 (39–39) | 136 (129–144) | 202 (200–203) | 558 (532–580) |
| Minimised, 15 s | 39 (39–39) | 156 (144–158) | 204 (202–204) | 553 (528–570) |
| Minimised, 75 s | 39 (39–39) | 157 (144–159) | 207 (207–208) | 540 (512–573) |
| Restored | 39 (39–39) | 157 (155–379) | 215 (211–218) | 566 (539–825) |
| Behind, 75 s | 39 (39–39) | 154 (150–183) | 202 (201–203) | 547 (514–584) |
| Behind, 150 s | 39 (39–39) | 181 (153–182) | 204 (202–204) | 551 (513–585) |

The two "75 s" and "150 s" rows with three runs were added after run 3, when the web page turned out to be still shrinking at the first sample.

### 6,574 copies

| State | Native | Wails | Saved | of it Wails' Go process | Runs |
|---|---|---|---|---|---|
| 11 s after start | 120 (120–120) | 292 (290–292) | 171 MB, 59 % | 111 (108–112) | 3 |
| After use | 141 (138–142) | 490 (485–491) | 350 MB, 71 % | 186 (183–191) | 3 |
| 2 min idle | 138 (137–140) | 278 (276–294) | 140 MB, 50 % | 126 (124–127) | 3 |
| Minimised, 15 s | 140 (139–141) | 235 (221–238) | 96 MB, 41 % | 129 (127–131) | 3 |
| Minimised, 75 s | 143 (142–145) | 244 (242–250) | 101 MB, 41 % | 129 (127–131) | 3 |
| Restored | 149 (148–150) | 252 (249–260) | 103 MB, 41 % | 133 (131–135) | 3 |
| Behind, 75 s | 138 (138–140) | 232 (228–233) | 94 MB, 41 % | 113 (111–114) | 3 |
| Behind, 150 s | 140 (140–142) | 142 (140–202) | 1 MB, 1 % | 116 (114–117) | 3 |

| State | GPU native | GPU Wails | Commit native | Commit Wails |
|---|---|---|---|---|
| 11 s after start | 37 (37–37) | 96 (95–96) | 224 (222–225) | 735 (730–740) |
| After use | 38 (38–38) | 358 (309–358) | 252 (252–254) | 956 (922–973) |
| 2 min idle | 38 (38–38) | 158 (157–158) | 242 (242–242) | 590 (589–607) |
| Minimised, 15 s | 38 (38–38) | 151 (151–153) | 243 (243–243) | 592 (591–606) |
| Minimised, 75 s | 38 (38–38) | 158 (158–158) | 247 (247–247) | 599 (595–611) |
| Restored | 38 (38–38) | 158 (157–158) | 254 (254–254) | 602 (598–616) |
| Behind, 75 s | 38 (38–38) | 180 (179–181) | 242 (241–243) | 607 (604–620) |
| Behind, 150 s | 38 (38–38) | 180 (179–181) | 244 (244–244) | 608 (606–622) |

This home has no groups in its list, because its package IDs repeat and the group command refuses them. Both windows used the same home.

### Where it goes

| Part | MB | |
|---|---|---|
| Empty MyGo window with one line of text | 32 (the first start of the new program: 64) | [M], 3 starts |
| Go heap in use, native page, at start / idle | 45 / 54 | [M] |
| Wails: browser, GPU and page processes at start | about 175 | [M] |
| Wails: the same when idle for two minutes | about 60 | [M] |

**Certain:** a native window has no web engine, which is the whole saving.

**Would grow with a full interface:** the native figure. Every further screen adds its data and widgets to the one process, and Archo adds her pictures. Hiding her in Wails saves about 22 MB at start. The other direction is not expected: nothing in a full interface would make the native page smaller. At start it is 2 MB under the line, so I expect a complete native RimArcho to be over 80 MB in every state. [I]

### Two settings RimArcho already has

Three runs each, in Wails, at start only. [M]

| Wails window | 11 s after start, MB | CPU at rest, % of one core |
|---|---|---|
| As shipped | 242 (229–247) | 3.6 (2.4–4.8) |
| `ui.archo.motion off` | 220 (219–223) | 0.7 (0.5–1.9) |
| `ui.gpu off` | 207 (202–213) | 3.7 (3.0–3.7) |

With the GPU off, 4–6 frames in each scroll of Disabled took over 25 ms. The two settings were not tried together or in the idle states.

## 3. Start, scrolling, CPU

Six runs, median with range; the Start page's times are from runs 4–6. [M]

| | Native | Wails |
|---|---|---|
| Window shown, ms | 106 (98–109) | 476 (456–666) |
| First paint, ms | 94 (86–96), empty columns | 503 (502–634), Start page |
| Usable, ms | 342 (310–350), list painted | 888 (883–1,038), Start page ready |
| Opening the editor from there, ms | – | 37 (36–37) |
| Frame time, Enabled: median / p99, ms | 16.6 / 18.8 | 16.7 / 16.8 |
| Frame time, Disabled: median / p99, ms | 16.7 / 18.1 | 16.7 / 16.8 |
| Frames over 25 ms, Enabled / Disabled | 1 (1–3) / 0 | 0 (0–1) / 0 (0–2) |
| CPU at rest, % of one core | 0.1 (0.0–0.1) | 3.6 (2.4–4.8) |

Most of Wails' CPU at rest is Archo's animation. The frame times come from each toolkit's own frame callback, so a frame the web engine's compositor drops would not show.

## 4. Size and code

| | Native | Wails |
|---|---|---|
| Program, MB | 89.1 | 78.8 |
| Code of the page, without blanks and comments | 771 lines of Go | see below |

The native program still contains Wails, because the `gui` package imports it. An empty MyGo program is 10.1 MB. A build without Wails was not made. MyGo's modules also needed newer `golang.org/x` versions than `go.mod` has.

What the 771 lines stand for, in the same count:

- The seven modules that make up the lists, search and details have 3,100 lines. While opening the editor, scrolling, searching and choosing one Mod, 1,333 of them ran.
- Across all modules 3,381 lines ran for those actions, and 551 lines of `style.css` applied.

The native page does much less than those modules, so 771 against 1,333 is the closest comparison, and still generous to it. Script and driver code (117 lines) is not counted.

## 5. By hand

- **Chinese input:** Microsoft Pinyin works in the search field. The letters are underlined in place, the candidate window sits at the caret, and the list filters only once the word is committed. [M]
- **Sharpness:** text is sharp at 150 % and at 100 %. MyGo draws with coloured (ClearType) edges, the web page's captures have grey ones. 100 % was tried by starting the program as unaware of scaling, not by changing the display. Korean names fall back to a lighter, wider font than in Wails, and the cube icons lose the thin lines between their faces.
- **Keyboard:** Tab moves from the search field to Enabled and on to Disabled. Up, Down, Page Down, Home and End move the selection and the details follow. Enter folds a group. Typing letters in a list does not jump to a name.
- **Screen readers:** Windows' accessibility tree has the search field with its name and hint, both lists by name, each visible row as a selectable item, and the window buttons. The mark icons, tag strips and the fact that a group is folded or a heading are missing; the page would have to supply them. No screen reader was run.

## 6. What surprised me

- The page was quick to write, and lists, text input, IME and accessibility came with the toolkit.
- **Fonts need care.** With one font family named, Japanese kana came out narrow; a fallback list fixed that, but not Korean.
- **Pictures land in the Go heap.** Each one is garbage for RimArcho's own collector, so memory rises by about 40 MB while browsing Mods, unless it is returned on purpose.
- **The list's length costs almost nothing to draw.** The large home costs the native page 42 MB more at start, nearly all Go data (85 against 45 MB of heap in use).
- No MyGo fault blocked the page.

## 7. What follows

The study's recommendation stands: stay on Wails. The cheaper ways to less memory, in order of what these runs suggest [I]:

1. Shrink RimArcho's Go data. It is 66–84 MB on this home and 108–191 MB on the large one.
2. Find out why the page process often stays at 45–80 MB at the low level when it can fall to 9 MB.
3. Offer the two settings above more visibly for players short of memory.

## 8. Not tested

- Linux, macOS, other displays, a weak PC, real Mods and real preview pictures.
- A complete native interface; its memory is an inference.
- Installing, updating, drag and drop from other programs, and a real screen reader.
- GPU memory by adapter: the figures are Windows' dedicated counters per process.

## Every run

MB, private working set of all processes. The `d-` runs come first. They were taken from 14:00 to 14:36 while other builds ran on the PC, with the page before two memory fixes (the Start page's data was kept, and free heap was not returned after pictures), and are not in the medians. `warm` is each window's first start on the large home, which still filled its caches. A dash means the state was not sampled.

| Run | Window | 11 s after start | After use | 2 min idle | Minimised, 15 s | Minimised, 75 s | Restored | Behind, 75 s | Behind, 150 s |
|---|---|---|---|---|---|---|---|---|---|
| d-try | native | 77.2 | – | – | – | – | – | – | – |
| d-try | wails | 229.1 | – | – | – | – | – | – | – |
| d-r1 | native | 84.6 | 107.7 | 144.8 | 104.7 | – | 111.7 | 104.6 | – |
| d-r1 | wails | 230.7 | 335.1 | 152.7 | 183 | – | 187.6 | 157.8 | – |
| d-r2 | wails | 242.2 | 290.1 | 179.4 | 183.8 | – | 187.5 | 149.6 | – |
| d-r2 | native | 82.1 | 105.1 | 100.6 | 101.6 | – | 109.5 | 100.6 | – |
| r1 | native | 78 | 101.9 | 96.1 | 97.3 | – | 104.9 | 96.3 | – |
| r1 | wails | 243.4 | 304.9 | 145.3 | 177.8 | – | 181.8 | 195.3 | – |
| r2 | wails | 238.1 | 308 | 144.1 | 186.2 | – | 188.3 | 193 | – |
| r2 | native | 77.8 | 139.9 | 96 | 97.2 | – | 104.8 | 96 | – |
| r3 | native | 78.8 | 140.5 | 96.5 | 97.7 | – | 105.2 | 96.7 | – |
| r3 | wails | 247.2 | 304 | 170.9 | 177.4 | – | 182.3 | 189 | – |
| r4 | wails | 229.4 | 292.2 | 143.6 | 153.3 | 171.2 | 198.7 | 135.4 | 154.8 |
| r4 | native | 79.4 | 144.4 | 97.8 | 99 | 102.6 | 110 | 95.3 | 97.3 |
| r5 | native | 78.3 | 141.6 | 97.1 | 98.1 | 102 | 109.6 | 96.6 | 98.7 |
| r5 | wails | 242 | 308.4 | 142.9 | 177.6 | 183.1 | 186.7 | 126.5 | 146 |
| r6 | wails | 242.4 | 344.3 | 144 | 176.4 | 186.6 | 189.9 | 130.1 | 98 |
| r6 | native | 77.6 | 143.4 | 97.3 | 98.4 | 102.2 | 109.8 | 96.7 | 98.7 |
| big warm | native | 407.9 | – | – | – | – | – | – | – |
| big warm | wails | 490.7 | – | – | – | – | – | – | – |
| big r1 | native | 120.2 | 142.1 | 140.2 | 141.2 | 144.9 | 150.3 | 139.5 | 142 |
| big r1 | wails | 291.9 | 485.2 | 278 | 221.4 | 250.1 | 259.8 | 232.8 | 139.8 |
| big r2 | wails | 291.7 | 490.5 | 294.5 | 238.1 | 244 | 251.8 | 227.9 | 202.1 |
| big r2 | native | 120.5 | 138.3 | 137.4 | 138.6 | 142.3 | 147.9 | 138 | 139.7 |
| big r3 | native | 120.3 | 141 | 138.4 | 139.5 | 143.3 | 148.8 | 137.8 | 140.3 |
| big r3 | wails | 290 | 491.4 | 275.5 | 235.2 | 242.2 | 248.9 | 232.2 | 141.5 |
