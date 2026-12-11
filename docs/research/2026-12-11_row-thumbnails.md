# Cover pictures on rows (GitHub #20)

> Status: research with a working prototype, 2026-12-11, branch `claude/thumbs-study-051555`, merged into master on 2026-12-11 with the setting off by default (§8). Question: should the list editor and the Mod library show each Mod's preview picture on its row, now that three players asked for it (GitHub #20, its follow-up comment, and a RimCrow player on 2026-12-11)? #20 was turned down for memory. Answer: ship it as a switch, **off by default**. With the setting off nothing changes. With it on, open times and scrolling stay as they are (no long tasks, frame p95 ≤ 24 ms), and the disk cache is small (9 MB for 6,500 pictures). Memory is the cost, and it is what #20 feared, though only while the player browses: WebView2 keeps every picture it has shown, so the window grows with the number of distinct Mods scrolled past, by about 75–85 MB after a pass through 1,354 Mods and 130–165 MB through 6,574 copies. About two minutes after the last input, RimArcho's existing low-memory switch takes that back down to +12–28 MB. Making the first pictures costs one CPU core about 14 ms per Mod (twice that on an i9‑9900K). Smaller pictures and a canvas-based page did not reduce the growth (§4.4).

## 1. Why #20 was turned down, and what players asked

- GitHub #20 (feedback page, 2026-11-24, RimArcho 1.1.1): "add thumbnails and file-type marks before Mod names in the list, like RimCrow". My reply on the issue: not needed, every row already has a source icon; loading thumbnails costs a lot of memory, which goes against RimArcho's design. Labelled `deferred`.
- Follow-up comment on #20 (a player's words, posted by me): make an optional tiny preview in the list, off for those who don't want it; with many English Mod names a non-English player cannot find a Mod without opening each or giving it an alias; a picture speaks every language.
- ToDo board, card on tag groups (2026-12-03): "thumbnail request = GitHub #20, rejected (memory)".
- RimCrow player, 2026-12-11: "I often don't remember a Mod's name but recognise its cover; opening each Mod to see its cover is tedious."
- The specs set the memory targets this has to fit (16 §10, 18 §2): GUI Go idle ≤ 80 MB, GUI total ≤ 200 MB, page switch ≤ 200 ms, a single interaction ≤ 50 ms, CPU at rest ≤ 2 %.

## 2. How pictures are read today

| Where | Request | Made by | Cache | Notes |
| --- | --- | --- | --- | --- |
| Details pane (editor, library), full details | `/preview/<instance>` | `app.PreviewOf`: About/Preview.png (any case), box-scaled to 360 px wide, PNG | `cache/previews/<snapshot hash>.png` | at most 2 full decodes at once (`decodeSlots`); a 4K picture takes 30–45 MB while decoded |
| Play review grid | `/preview/<instance>?w=thumb` | `app.PreviewThumbOf` → `cachedScaledJPEG`: 192 px JPEG, quality 86 | `cache/previews/<sha1(path,size,mtime)>-192.jpg` | one full decode at a time (`bgMu`, shared with the launch backgrounds); Go frees the pixels 2 s after the last decode |
| Workshop description images | `/img?u=<url>` | `app.DescImage`: downloaded once, scaled | `cache/…` | off with `workshop.images off` (Settings › images in descriptions); the switch is about downloads, not about local Preview.png |
| Launch backgrounds | `/bg` | `BackgroundImage` | `cache/backgrounds` | same `cachedScaledJPEG` |

None of these caches has a size cap; they grow with the Mods the player looks at. The page loads nothing remote (16 §8.2); every picture comes from Go's handler.

## 3. The prototype

Branch `claude/thumbs-study-051555`: b8f0e9b5 (prototype), d0cf2de3 (pictures at the screen's scale); later commits tighten the rows (§8).

- **Setting**: Settings › interface › "cover pictures on rows" (`ui.thumbs off|on`, `archo config set ui.thumbs on`), in all six languages. It applies at the next redraw of the rows.
- **Where**: a 40×24 slot before the Mod's name: in the editor between the category glyph and the name (Enabled and Disabled, every installed row), in the library after the open/close chevron on each Mod row (not on its copies, which share the picture). Rows keep their height (28 px editor, 30 px library); see §6 for taller rows.
- **No layout shift**: the slot exists whenever the setting is on, an empty rounded tile in `--pill` until the picture arrives; a Mod without a picture keeps the tile.
- **Only visible rows load**: the rows are virtual already; `thumbs.js` asks for the slots on screen 90 ms after the last redraw, so a fast scroll asks for nothing until it stops. A picture already shown this session is drawn at once on a redraw. A row scrolled away before its picture came empties its `src`, which ends the request; Go checks the request's context before decoding, so an abandoned request costs no decode. Mods without a picture are remembered for the session and not asked again.
- **Decode off the UI thread**: Go decodes the full Preview.png in the HTTP handler's goroutine, one at a time (`bgMu`), and writes a small JPEG; the page gets `decoding="async"` images of 1–4 KB, so the page's main thread never decodes a large picture.
- **Disk cache**: `cache/rowthumbs/<sha1(path,size,mtime)>-<scale>x.jpg`, JPEG quality 86, scaled to cover 40×24 at 100 % (scale 1) or 80×48 above (scale 2; the window's zoom counts), never scaled up. Cap 32 MB; past it the least recently shown files go until 24 MB remain (a shown picture's mtime is touched at most once a day). An updated Mod gets a new file; the old one ages out. Not yet in 02 §1's write list; it would go there with the rest of `cache/` if this ships.
- **Tests**: `TestRule16RowThumbs` (sizes at both scales, cache hit without decode, no picture, abandoned request not decoded, eviction keeps the newest); goldens for `config set` and MCP settings. 16 §2.5 has a "Cover pictures" line; CHANGELOG and a VM-test row (v3 S6) are on the branch.

## 4. Measurements

All data, scripts and raw JSON: `D:\RimArcho-test\day-1211\thumbs\` (`measure.mjs`, `summarize.py`, `results/`); before | after screenshots (zh dark, en light): `shots\index.html` there.

### 4.1 Method

- **Homes**: copies of the two memprobe homes (synthetic 1,354 Mods with 477 enabled; synthetic 5,184 Mods / 6,574 copies). Their own Preview.png files are 4 KB flat pictures, which would make decoding look free, so I replaced every one with a synthetic picture whose dimensions and byte size follow the real Workshop distribution. That distribution came from the headers of the 1,302 Preview.png files in my host's Workshop folder (read only; dimensions and sizes, no content): median 256 KB and 0.26 MP, p90 778 KB and 0.92 MP, p99 2.1 MP, largest 16 MP; 97 % PNG, 1 % JPEG, 2 % GIF. The synthetic set came out at median 248 KB and p90 725 KB (424 MB for the small home, 2.1 GB for the big one).
- **Window**: the memprobe host main (offline `App`, sandboxed AppData), built from master dfa7dcc5 ("before"), and from this branch with the setting off ("off") and on ("on": 80×48 pictures, the first commit; "on1x": 40×24; "canvas": §4.4). 1440×880 at 100 %, GPU on, driven over CDP. "Cold" = a fresh copy of the home (no picture cache, empty WebView2 cache); "warm" = the same home started again right after the cold run.
- **Script**: wait 10 s after start, open the list editor, scroll Enabled and then Disabled from top to bottom (0.8 of a screen every 120 ms), open Mod library › All Mods, scroll it to the bottom, go back to the editor, then stop all input and wait for RimArcho's low-memory switch (winmem_policy.go: two minutes without input). The page reports input every 10 s during the run, so the switch only applies at the end. A step every 120 ms is longer than the 90 ms settle time, so every row asks for its picture: the worst case. A quick flick asks for fewer.
- **Memory** is private working set per process (Go, WebView2 renderer, GPU, browser, utility), summed: the Task Manager figure. I did not use the Go heap numbers: the memprobe host serves them on a fixed port (19348), and another memprobe window running at the same time can answer instead (§7). Runs: before, off, on cold and on warm twice each (medians below); on1x and canvas once each.
- **Frames**: `requestAnimationFrame` intervals during each scroll and `longtask` entries; **requests**: resource timing of `?w=row`.

### 4.2 Memory (MB, total; in brackets Go / renderer / GPU)

Small home, 1,354 Mods:

| | start | editor | editor, both columns scrolled | library | library scrolled | 10 s later | after the low-memory switch |
|---|---|---|---|---|---|---|---|
| before (master) | 175 (51/54/32) | 195 | 228 | 223 | 249 (57/119/36) | 206 | 147 (73/6/33) |
| off | 174 (51/54/32) | 194 | 226 | 219 | 224 (56/96/36) | 202 | 146 (73/5/32) |
| on, cold | 190 (54/61/36) | 211 | 241 | 245 | 297 (63/122/73) | 279 | 162 (81/5/39) |
| on, warm | 190 | 212 | 266 | 277 | 307 (59/122/88) | 284 | 158 (75/6/40) |
| on1x, cold | 191 | 212 | 257 | 267 | 318 (65/143/71) | 274 | 163 |
| canvas, cold | 189 | 214 | 268 | 279 | 345 (64/168/56) | 310 | 182 (81/5/41) |

Big home, 6,574 copies:

| | start | editor | editor, both columns scrolled | library | library scrolled | 10 s later | after the low-memory switch |
|---|---|---|---|---|---|---|---|
| before (master) | 239 (105/64/33) | 258 | 266 | 287 | 351 (133/147/36) | 283 | 239 (167/5/33) |
| off | 235 (99/67/32) | 255 | 263 | 284 | 349 (126/152/36) | 277 | 236 (164/5/32) |
| on, cold | 247 (101/72/35) | 268 | 388 | 411 | 489 (119/237/94) | 441 | 264 (175/6/46) |
| on, warm | 244 | 264 | 365 | 389 | 477 (136/209/94) | 426 | 256 (168/5/46) |
| on1x, cold | 243 | 267 | 358 | 369 | 463 (115/231/79) | 409 | 256 |
| on1x, warm | 242 | 261 | 347 | 379 | 493 (147/229/78) | 408 | 255 |
| canvas, cold | 248 | 277 | 406 | 432 | 571 (118/301/59) | 524 | 297 (154/7/45) |

- **Off costs nothing**: "off" and "before" agree within run-to-run noise (±25 MB on the scrolled samples).
- **On, the first screen costs ~15 MB** (start and editor: +12–17 MB).
- **Scrolling adds with each distinct picture shown**: the renderer keeps the decoded images and the GPU process their textures. After a pass through every row: +75–85 MB on the small home and +130–165 MB on the big one. It does not come back while the window is in use.
- **RimArcho's existing low-memory switch takes most of it back**: two minutes after the last input (one minute when the window is in the background, at once when minimised), the difference is +12–16 MB (small) and +20–28 MB (big). Most of that is the GPU process (+7–14 MB) and Go (+2–11 MB, decoder buffers it has not returned yet).
- For scale: the targets are Go ≤ 80 MB and GUI total ≤ 200 MB (16 §10). These synthetic homes already pass 200 MB with the setting off while browsing (224 / 349 MB after a library scroll). The pictures move that to 297–307 / 477–489 MB.

### 4.3 Time, smoothness, CPU, disk

| | editor rows / pictures on screen, ms after the click (small; big) | library rows, ms (small; big) | frame p95 / p99 / max while scrolling the big library, ms | long tasks | Go CPU over the run, s (small; big) | picture cache, big home |
|---|---|---|---|---|---|---|
| before | 13 / –; 13 / – | 164; 554 | 18.6 / 19.6 / 25 | 0 | 3.9; 8.2 | – |
| off | 12 / –; 10 / – | 186; 541 | 18.6 / 19.3 / 26 | 0 | 4.6; 8.6 | – |
| on, cold | 14 / 139; 12 / 138 | 191; 583 | 23.5 / 28.1 / 37 | 0 | 24.1; 90.4 | 6,066 files, 8.4 MB |
| on, warm | 14 / 143; 10 / 167 | 238; 481 | 20.2 / 22.6 / 28 | 0 | 7.1; 25.5 | 6,542 files, 9.1 MB |
| on1x, cold | 13 / 136; 8 / 137 | 153; 502 | 19.6 / 22.7 / 30 | 0 | 21.8; 86.1 | 6,298 files, 6.0 MB |

- **First open** (16 §10, 18 §2: page switch ≤ 200 ms, library rows ≤ 1 s): unchanged. The rows come first, and the pictures on screen follow 90 ms of settle time plus about 40 ms later, cold or warm. Cold, a picture took a median 80–100 ms from request to arrival while scrolling (p95 ~170–230 ms), because one decode runs at a time and a screen asks for about 30 at once. Warm, 7–10 ms.
- **Smoothness**: no long task in any run. A library scroll with pictures has a slightly higher frame p95 (20–24 ms against 19 ms off). Isolated frames over 50 ms (0–1 per run) also occur in runs with the setting off.
- **CPU**: making a picture takes one decode of the full Preview.png, so Go's CPU follows the number of distinct Mods shown: +20 s for 1,354 and +82 s for ~6,000 pictures on the host (about 14 ms each, one core, one at a time), once. Warm, serving a picture costs Go about 1.5 ms (folder listing, stat, hash, file, and the WebView2 custom-scheme round trip): +17 s over ~11,000 requests in the big run. The renderer and GPU process spend about as much again drawing them.
- **Disk**: 1.4 KB per picture at 80×48 and 1.0 KB at 40×24 on these synthetic pictures, so 9.3 / 6.3 MB for the big library. Real pictures have more detail and will be larger, but a whole 6,500-Mod library still fits in the 32 MB cap. The cap only matters for libraries of tens of thousands of Mods, or after many updates leave stale files behind.

### 4.4 Variants that did not help

- **40×24 pictures at 100 %** (on1x): a quarter of the pixels, but the same memory growth (small home 318 against 297 MB, big 463–493 against 477–489 MB). So the cost is per picture held, not per pixel. I kept it anyway: at 100 % it needs less disk and is just as sharp; at 150–200 % the 80×48 picture is used.
- **Canvas + ImageBitmap**: fetch → `createImageBitmap` (decoded off the main thread) → draw into a canvas per slot, at most 300 bitmaps kept and the rest closed. It was worse: 345 MB (small) and 571 MB (big) after the library scroll, renderer 168 and 301 MB from fetched blobs waiting for collection, and 182 / 297 MB after the low-memory switch. A library redraw also throws away the canvases, which tripled the requests. Not kept; the branch uses `<img>`.

### 4.5 Weak machine

- **mining2** (i9‑9900K, 8 cores, 2018), over SSH: the window cannot run there (an SSH session has no desktop for WebView2), so I measured only the Go side. On a scratch copy of 338 synthetic pictures (every fourth Mod of the small home), with no RimArcho home and nothing else on the machine touched (deleted afterwards): one picture takes a median 13.8 ms (p90 28 ms, p99 52 ms, largest 257 ms), 6.0 s for all 338, heap peak 42 MB. The same test on the host: 6.9 / 17.7 / 33 / 259 ms, 3.4 s. So expect about twice the host's cold CPU on an older desktop: a cold screen of ~30 rows takes ~0.4 s to fill, and a first pass through 6,500 Mods keeps one core busy for ~3 minutes in total, spread over however long the scrolling takes.
- **Not done**: window memory, frames and open times on a weak machine. zesenz-laptop2 has a desktop session but also the user's real Steam account and RimWorld, so an isolated-home window run there needs the user present. No 4-thread or 8 GB machine exists for a real low-end check.

## 5. Recommendation

- **Ship it, off by default**, as on this branch: Settings › interface › cover pictures on rows (`ui.thumbs`). The players who asked can turn it on. Players who don't pay nothing (§4.2 "off").
- **Not on by default.** The memory while browsing (+75–165 MB) goes against what #20 was turned down for and against 16 §10. The first pass also costs a CPU core for one to three minutes on a large library. Both are fine for a player who chose the pictures, and not for every player.
- **Limits, as built**: a 40×24 slot (rows keep 28/30 px); only rows on screen, 90 ms after scrolling stops; a request for a row scrolled away is abandoned before its decode; one full decode at a time (shared with the launch backgrounds); pictures at the screen's scale; cache `cache/rowthumbs` capped at 32 MB, least recently shown out first.
- **If it should be on by default later**, the WebView2 growth must be bounded first. The lead I would test: when pictures are on, ask WebView2 for low memory sooner after scrolling stops (for example 20 s without input instead of two minutes), which §4.2 shows takes the pictures back. The redraw cost after each trim has to be measured. Two smaller items: make pictures in the background after a scan, one core at idle priority, so the first scroll is warm; and remember each Mod's found Preview.png so a warm request skips the folder listing.
- `cache/rowthumbs` is in 02 §1's write list.

## 6. Open questions for the user

1. **Default**: off (recommended), or on?
2. **Row height**: the prototype keeps the rows at 28 px (editor) and 30 px (library), with a 40×24 picture. The brief mentioned 32–40 px rows. Rows of 36 px would allow a 56×32 picture but show 22 % fewer rows per screen, and every row-geometry constant (`ROW_H`, `--row-h`, the library's `ROW`) would follow the setting. Keep the height, or grow the rows when pictures are on?
3. **Where**: the prototype shows them in Enabled, Disabled and the library's Mod rows (not on copies). Disabled only, where players look for a Mod to add? The TUI shows none.
4. **First-run guide**: offer the switch there next to tag colour, or Settings only?
5. **"images in descriptions" (`workshop.images`)**: it switches off downloaded description images. The row pictures are local files, so the prototype ignores it. Should off also mean no row pictures?
6. **#20's second ask**, a "file type" mark per row, is not covered. Every row except in Disabled already has a source icon; Disabled has none by design (16 §2.5).

## 7. Found on the way

- **Databases below schema 38 did not open on master** (`migrate to v38: no such table: main.auto_tag`, from the Suggested tags migration order). Fixed on master in ef3a3b81 while I measured; 55476207 added a test that upgrades a 1.0.0 database to the current schema.
- The memprobe host main listens on the fixed port 127.0.0.1:19348 for its Go statistics. Two memprobe windows at once (two sessions, or a shot during a measurement) share one answer, so a measurement can read another window's Go heap. Once a run of mine failed when that port went away mid-run. Per-process working sets (sample.ps1) are not affected. The harness is frozen tooling, so I only worked around it.

## 8. Decided (2026-12-11, the user)

- Merged with cover pictures off by default (§6 question 1).
- With pictures on, the rows tighten: 4 px gaps, 12 px glyphs, a 36×22 picture, the tag colour band laid in the row's left padding; the editor's default split is 36:36:28 (§6 question 2: row height kept).
- The load-order number before enabled rows is hidden by default for every player (`ui.rowpos`, Settings › interface › load order numbers); screen readers still hear each row's position. The source and type icons got their own switch (`ui.rowicons`, on).
- Memory for the tightened rows was not measured again: the number of pictures and how they are held did not change.
