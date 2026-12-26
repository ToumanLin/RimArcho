# MyGo instead of Wails for RimArcho's window

2026-12-26. Compared: RimArcho at `19a70e7a1` with Wails v3.0.0-beta.28 (as shipped), the same code with Wails v3.2.0, and MyGo v1.0.0-beta.17 (`a50dce03`). The prototype is throwaway code outside the repository; `go.mod` is unchanged.

Each claim is marked **[M]** measured here, **[R]** read in source or documentation, or **[I]** inferred.

## Summary

**Recommendation: stay on Wails, and upgrade from beta.28 to stable 3.2.x as its own change. Do not move to MyGo now.**

There are two ways to use MyGo:

- **Route (a), MyGo's web window with the present page.** It works: the real Start page and Mod list ran in it. Players would notice almost nothing. Memory was 205 MB against 208 MB, and scrolling was the same. The window appeared about 0.11 s sooner and the page was ready about 0.03 s sooner. [M]
- **Route (b), MyGo's native widgets.** This is the only route with a large memory gain, because the web engine goes away. It means rewriting about 45,000 lines of JavaScript and 5,600 of CSS, plus the test harnesses that read the page. [M for the sizes, I for the gain]

Three facts decide it:

1. Route (a) removes several Windows workarounds, but adds new ones (data folder, browser arguments, shutdown block, page-drawn maximize button).
2. MyGo's current Linux floor would drop Ubuntu 22.04 and Debian 12, both supported today. [R]
3. MyGo went from beta.1 to beta.17 in 20 days, and each of the last three releases lists breaking changes. [R] Wails v3 has been stable since 2026-10-26; RimArcho is simply on an old beta. The same source compiled against 3.2.0 unchanged on Windows. [M]

### Pros and cons of moving

| | For MyGo | Against MyGo |
|---|---|---|
| Players, route (a) | Window shows ~0.11 s sooner; program a few MB smaller | No visible gain in memory or smoothness; Snap Layouts need MyGo's own window buttons |
| Players, route (b) | Large memory cut likely; no WebView2 needed | Whole interface redrawn and relearned; accessibility bugs still open |
| Code | Drop target, virtual-desktop fix, memory target and menu trimming become ordinary API calls | 38 files that import Wails to change; new workarounds for four missing options |
| Linux | No cgo; DMABUF choice built in | Needs GTK 4.14 and WebKitGTK 6.0; the AppImage must be rebuilt around them |
| macOS | No cgo; builds from any system | Not tested; signing and notarising flow must be redone |
| Project health | MIT, very active, thorough documentation | Three months old, one main author, frequent breaking changes |
| Going back | Route (a) keeps the page, so it is reversible | Route (b) is not, in practice |

### When to look again

All of these should hold:

- MyGo 1.0 is final, and three releases in a row need no change to a web-window app.
- RimArcho no longer supports Ubuntu 22.04 and Debian 12, or accepts the AppImage as the only window there.
- MyGo has an option for the WebView2 data folder, and a way to refuse the end of a session.
- There is a reason players would notice: a Wails bug I cannot work around, or a decision to rewrite the interface natively.

## 1. What RimArcho uses from Wails

38 non-test Go files under `cmd/` and `internal/` import Wails (4,535 lines), and 6 test files (1,115 lines). [M] The page imports Wails' runtime in three modules only: `api.js`, `fields.js` and `window-chrome.js`.

Paths are under `internal/surface/gui/` unless they say otherwise. The MyGo column is [R], from its `docs/` and source.

| Function | RimArcho today | MyGo |
|---|---|---|
| Window, options | `gui.go:76-180` | Has it |
| Methods and events | `reply.go` replaces Wails' transport so a nil slice reaches the page as `[]` | Has it; nil slices are `[]` by default (`bindings.md:159`). JSON names are case-sensitive |
| Serving the page | HTTP handler through Wails' asset server | Has it: a scheme served by an `http.Handler` |
| Dialogs, clipboard | `exchange.go:292-329` | Has it |
| Window place | `windowplace.go` (241 lines) | Has it: `StateKey` with a store of the app's own. Whether it matches every rule in 16 §8.2 is unknown |
| Files dropped (Windows) | `drop_windows.go` (264 lines), own OLE target | Has it for files, and leaves the page's own drag and drop working, so links should arrive there [I] |
| Files dropped (Linux, macOS) | `drop_wails.go` | Has it |
| Page-drawn title bar | Page draws the buttons; Wails gives Snap Layouts | Differs: `--app-region: drag`, and Snap Layouts only with MyGo's native buttons |
| WebView2 data folder | `gui.go:78` | **Lacks an option**: `%LOCALAPPDATA%\<name>\WebView2` (`webview2_env.go:219-225`). The `WEBVIEW2_USER_DATA_FOLDER` variable works [M] |
| WebView2 arguments | `gui.go:79` | **Lacks an option**: `WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS` works [M] |
| Refusing shutdown during an uninstall | `gui.go:80`, `uninstall_windows.go` | **Lacks it**: always agrees (`internal/windows/app.go:545`); RimArcho would have to subclass the window |
| Memory target when away | `winmem_windows.go`, through Wails' private fields | Has it: `Page.SetMemoryTarget`, also `Suspend` |
| Response bodies kept by DevTools | `winnet_windows.go` | Not needed, as far as I read [I] |
| DevTools off, menu trimmed | `devtools_windows.go` (215 lines), `webkit_linux.go` | Has it: `DevToolsDisabled`, `Page.OnContextMenu` |
| Mouse side buttons (Linux, macOS) | `sidebuttons_linux.go`, `sidebuttons_darwin.go` | I found nothing for web pages |
| Icons at run time | `winicon_*.go` | Has it |
| LoversLab sign-in | `internal/accounts/browser_windows.go` (516 lines); only Wails' Win32 helpers | Has the parts: temporary sessions, cookies, downloads, navigation control. The separate process stays |
| Single instance, external links | RimArcho's own code | Not a reason either way |

### Workarounds that would go

- **Drop target and invisible popup** (`drop_windows.go`, `vdesk_windows.go`, 417 lines). Both exist because Wails hosts WebView2 in composition mode, which RimArcho needs for Snap Layouts. MyGo uses an ordinary child window for pages. That the popup of #29 cannot occur there is [I].
- **Reflection into Wails** (`winmem_windows.go`, `winnet_windows.go`, 153 lines).
- **DevTools and menus** (`devtools_windows.go`, parts of `webkit_linux.go`).
- **Linux ctrl+z** (`editkeys_linux.go`, 107 lines): likely [I]; not tested.

### Open bugs caused by Wails

I found no open, player-visible bug on the ToDo board or in the specifications that only leaving Wails would fix. #29 and the menu items are already worked around. One limit remains: Wails has no Linux data-folder option (16 §8), and I found none in MyGo either.

## 2. What players would notice

### Measured on Windows, route (a)

The three programs are RimArcho's own code with the offline memprobe host and a synthetic home of 1,354 Mod copies. Runs alternated, on one fast desktop PC, with a warm disk cache. Times count from process creation. Memory is the private working set of the whole process tree, about 11 s after start. Values are the median, with the lowest and highest in brackets.

| Six runs each, existing WebView2 profile | Wails beta.28 | Wails 3.2.0 | MyGo beta.17 |
|---|---|---|---|
| Window shown, ms | 430 (424–450) | 431 (418–440) | 320 (314–356) |
| First paint, ms | 491 (479–500) | 496 (478–506) | 456 (454–497) |
| Page ready, ms | 947 (909–1,001) | 925 (894–969) | 916 (890–951) |
| Memory, all processes, MB | 208 (206–216) | 208 (206–216) | 205 (203–207) |
| of which the Go process, MB | 61 (59–62) | 61 (60–63) | 59 (59–60) |

| Five runs each, new WebView2 profile | Wails beta.28 | MyGo beta.17 |
|---|---|---|
| Window shown, ms | 431 (424–456) | 313 (310–322) |
| First paint, ms | 719 (483–905) | 797 (787–820) |
| Page ready, ms | 952 (926–1,044) | 931 (895–958) |

The page-ready and memory ranges overlap, so those differences are not meaningful. The earlier window is real in these runs, but the two programs decide when to show it by different rules, so part of it may be policy and not speed. [I]

MyGo's page area was 1,426 × 872 against 1,440 × 880, about 2 % smaller, which slightly favours its memory figure.

**Scrolling.** Five runs each: the Mod list, 40 wheel steps, 12,000 px. Median frame 17.3 ms for both; 99th percentile 18.3–18.5 ms for both. Frames over 25 ms: 4 in all five Wails runs together, 1 in MyGo's. Both feel the same. [M]

**Program size.** An empty window with the same build flags is 12.4 MB with Wails beta.28, 12.6 MB with 3.2.0, and 7.7 MB with MyGo. With Wails' `production` tag it is 10.3 MB. RimArcho is 78.8 MB in this build, so moving would save at most about 4.6 MB (6 %). [M] The prototype itself is not a fair size: it contains both.

### The rest

| | Route (a) | Route (b) |
|---|---|---|
| Memory | Same [M] | An earlier small test measured 38–39 MB native against 110–145 MB in Wails. For RimArcho the web engine is about 145 MB of the 208, which is the ceiling of the gain [I] |
| Look, CJK fonts | Same engine, so the same [I]; the Start page looked right in one screenshot | System fonts with fallback [R]; every screen redrawn |
| IME | Worked in the earlier test | Supported [R]; not tested with Chinese input |
| Accessibility | WebView2's, unchanged [I] | Has a screen-reader tree, with open bugs; on Linux most actions are missing (`architecture.md`, "Why GTK 4") |
| Antivirus | No evidence either way | A tag removes the WebView2 strings that "antivirus heuristics flag" [R]. RimArcho would still be an unsigned Go program |

## 3. Costs and risks

**Code, route (a).** The 38 Go files above, the page's three runtime modules, two CSS properties and the drop attribute. Seven files in `testdata` name Wails.

**Code, route (b).** 142 JavaScript files (45,218 lines), `style.css` (5,614 lines), and 145 page tests (26,545 lines). The Go side (671 API methods) could mostly stay.

**Tests and harnesses.** `scripts/shots.mjs`, `scripts/vm/*` and the memprobe tools drive the page through the DevTools port, about 5,500 lines. They keep working in route (a): this study used `scripts/vm/cdp.mjs` on the MyGo window. [M] Route (b) loses all of them.

**Builds and releases.**

- Go 1.27.3 is required; RimArcho pins 1.27.2.
- Windows: no change in kind.
- Linux: the `linux-gui` and `linux-appimage` jobs run on Ubuntu 22.04, which has no suitable GTK. `scripts/release-appimage.sh` bundles GTK 3 and WebKitGTK 4.1 and would have to change to GTK 4 and WebKitGTK 6.0.
- macOS: the C toolchain is no longer needed; packaging is unchanged in outline. [I]

**Maturity.** [R]

| | MyGo | Wails v3 |
|---|---|---|
| Started | 2026-09-26 | Stable 3.0.0 on 2026-10-26 |
| Releases | beta.1 on 2026-12-07, beta.17 on 2026-12-26 | 3.1.0 on 2026-11-01, 3.2.0 on 2026-12-23 |
| Breaking changes | In beta.15, 16 and 17; mostly native widgets, but beta.15 moved the package route (a) uses | 3.x is the stable line |
| Open issues | About 110, and 122 pull requests | 467 |
| People | One author with 2,466 commits; the next has 385 | Larger, older project |

The Linux backend has already changed from GTK 3 to GTK 4 once.

**Alma as a warning.** Alma ships on MyGo's native widgets, but on v0.7.4 with its own patch of about 50,000 lines. It shows route (b) can carry a real product. It also shows the price: Alma has not followed MyGo to 1.0.

**Licences.** MyGo is MIT. Its dependencies are permissive except `go-aac` (LGPL-2.1), which only its audio package uses; it is not linked into the prototype. [M]

**Going back.** Route (a) could be reverted while both windows are kept behind one small interface. Route (b) could not, once screens exist only natively.

## 4. The better next step: Wails 3.2.x

RimArcho compiled against 3.2.0 on Windows with no source change, and started and used memory the same. [M] The tests of `internal/surface/gui` and `internal/accounts` pass with 3.2.0 on Windows, except three page tests in `testdata/guide.mjs` that fail with beta.28 too at this commit. [M]

What it brings since beta.28 [R]: fixes for WebView2 reference-count crashes, for a hang after a panic on the main thread, and for keyboard focus trapped in the page; correct WebView2 interface layouts; the Linux dark style read from the desktop portal; and experimental builds without cgo, which keep a GTK 3 variant.

What to check in that change:

- The private fields that `winmem_windows.go` and `winnet_windows.go` read still exist by name in 3.2.0. [R] Measure both effects again, as `internal/archlint/gomod_test.go` asks.
- `drop_windows.go`, `uninstall_windows.go` and `vdesk_windows.go` are still needed. [R]
- `editkeys_linux.go` and the dark-style part of `webkit_linux.go` may no longer be. This needs Linux.

**Done the same day** on Wails 3.2.0. Both private-field effects are as large as with beta.28 (17 §7.3). On Windows the window behaved as before in every check but one: Wails now gives the focus to its native window when Tab leaves the page's last control, so the page's keys went dead; `winfocus_windows.go` takes that back. On Linux `editkeys_linux.go` stays (without it, holding ctrl+z undoes one step, with it 15 in 0.9 s), and so does the dark-style part of `webkit_linux.go`: Wails reads the portal's scheme but never sets GTK's dark preference. macOS was not tested.

## 5. Worth borrowing without moving

1. **Snap Layouts from a small overlay window** (`internal/windows/titlebar.go`, `SetMaximizeButton`). MyGo lays a transparent child window over a drawn maximize button and answers `HTMAXBUTTON` there. With this, RimArcho might use ordinary WebView2 hosting and delete both `drop_windows.go` and `vdesk_windows.go`. It depends on Wails allowing that hosting with a page-drawn title bar. Not tested; the most useful idea here.
2. **`Suspend` for a hidden page**, a step beyond the low memory target.
3. **The DMABUF rule on Linux**: MyGo's Auto mode turns it on where the system is known to draw with it (`app.md:475-495`), while RimArcho turns it off for everyone (`platform_linux.go:37-39`).
4. **Builds without cgo**, now also in Wails as an experiment.

## Not tested

- Linux and macOS, in any form.
- Weak PCs, a cold disk cache, battery use and long sessions.
- In the MyGo window: dragging it, its native buttons over the page, Snap Layouts, dropping files, IME, screen readers, dialogs, the LoversLab sign-in, several displays, and the popup of #29. The prototype does not wire up dragging or the page's own window buttons.
- Route (b) for any RimArcho screen; its figures come from an earlier small test.
- Antivirus results for either program.
- The effect of the memory target and the response-body limit on Wails 3.2.0.
