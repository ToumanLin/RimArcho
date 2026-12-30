# 16 · Interface · GUI technology (§8)

> Part of [16 · Interface](../../../specs/16-interface/README.md). Rules not listed here are guarded by tests (see `docs/prune/rules/16-8.tsv`).

## 8. GUI technology

### 8.1 Delivery

- `archo.exe` is a console program (double-click: TUI; CLI, `archo mcp`, `archo tui`; `archo gui` starts the window). `RimArcho.exe` is `-H windowsgui` with no console, accepts `--env <name>`, and runs command arguments as the CLI for its scan and analysis subprocesses.
- A second start on the same data folder shows the open window (`internal/onewindow`, `TestRule16SecondStartShowsTheWindow`); on Wayland the desktop may only mark the window as wanting attention.
- Linux: `archo` is static (`CGO_ENABLED=0`, no GTK); `rimarcho` is `CGO_ENABLED=1 -tags gtk3` with GTK 3 and WebKitGTK 4.1 and behaves as `RimArcho.exe`. Oldest supported: Ubuntu 22.04, Debian 12, Fedora 40.
- Any window start error shows a message box in `RimArcho.exe`. In `RimArcho.exe` a database upgrade over 300 ms shows an uncloseable progress window (04 §4).
- `rimarcho` refuses WebKitGTK older than 2.44, naming the package to update and `archo`.
- Linux without WebKitGTK: the AppImage (`RimArcho-<v>-x86_64.AppImage`, `chmod +x`, open) carries GTK 3 and WebKitGTK 4.1 and opens the window; NixOS: `nix run github:ToumanLin/RimArcho` (the window) or `#archo`; the tarball stays for terminal use and systems with WebKitGTK (17 §5).

### 8.2 Frontend

- WebView2 user data is in `<data directory>/webview2`; WebKitGTK keeps `$XDG_DATA_HOME/rimarcho/` and `$XDG_CACHE_HOME/rimarcho/` (moving them is not implemented: Wails has no Linux data folder option).
- Linux without a saved place: at most 90% of the work area, centred; maximised where that covers over 80% of it (`TestRule16SmallLinuxScreenMaximised`).
- Edge resizing, Aero Snap, the maximized work area, shadows and corners are Wails' and Windows'; they need VM verification.
- The window comes back where it was left (`TestRule16WindowComesBackWhereLeft`): it starts hidden on every system and is placed before it is shown, since Wails knows the screens only once it runs, mutter maximises a large window a program moves after mapping (and drops a maximise asked before mapping: Linux maximises once shown), and on macOS Wails' start size is the content while its frame setters are exact. On Wayland only the size and maximised state come back; the desktop places the window.
- Linux window: sets `WEBKIT_DISABLE_DMABUF_RENDERER=1` unless set; names the program `rimarcho`; `ui.gpu off` uses `WebviewGpuPolicyNever`; SIGTERM, SIGINT and SIGHUP close through `Window.Close()` (a running uninstall still refuses), a second signal quits; no view transitions off Chromium.
- Linux: when WebKitGTK's page process ends (it crashes now and then while a screen reader or another accessibility client reads the window), the window loads the page again and opens the page it was on, at most three times in five minutes, then asks (`TestRule16LinuxPageLoadedAgain`, `testdata/pagerestore.mjs`). Unsaved text in a field is lost.
- Linux window extras: a running uninstall blocks shutdown and sleep through a systemd-logind inhibitor (polkit allows it for local sessions, not over SSH) and logging out through the GNOME session manager, with Windows' reason text. WebView2's memory target, response-body limits and virtual-desktop popup fix have no WebKitGTK counterpart: memory-pressure settings apply only before Wails creates the web context, WebKit frees caches under system memory pressure itself, Wails opens no inspector session, and WebKitGTK opens no top-level window of its own.
- macOS window extras: Wails' drag destination (EnableFileDrop) for dropped files; the mouse side buttons (NSEvent buttons 3 and 4) are read by an NSEvent local monitor through purego's Objective-C runtime and swallowed before WKWebView; a running uninstall holds an IOKit PreventUserIdleSystemSleep assertion with Windows' reason text, and logout, restart and shutdown are refused through ShouldQuit (macOS names RimArcho as the app that cancelled). The upgrade progress window and the startup error box are AppKit windows run by `osascript -l JavaScript` (no cgo, nothing to install). WKWebView has no memory target or memory-pressure setting, frees caches under macOS's memory-pressure notifications itself, gets no inspector session from Wails and opens no top-level window of its own, so WebView2's memory, response-body and virtual-desktop fixes have no counterpart.

### 8.3 Security

- On Windows Wails intercepts WebView2 resources and opens no TCP port.

### 8.4 Long tasks

- Go GUI methods do no inline work likely to exceed about 100 ms; longer work runs in goroutines or subprocesses.

### 8.5 Mouse

- macOS: WebKit's inspector is off once the page runs (`noDevTools`), so a text field's menu has no Inspect Element (checked on the MacBook, 2026-12-29).
- Linux: a tooltip GTK drew goes when the window loses the focus and when the page changes; the web view says it has none first, or GTK draws it again on alt+tab's own pointer events.
- Arrow keys, the wheel and a single click never change data (16 §3.1 rule 1).

### 8.6 Icons and Windows resources

- A release executable's window icon comes from its icon group 3 (no rendering at start).
- Off Windows the window icon is drawn at 64 px at each start; hicolor icons and a `.desktop` file are not implemented.
- With Archo off (ui.archo.motion off, decided 2026-12-15) the icon is the player's Pearl design (`internal/icon/pearl.svg`, a dark bow on a pearl tile): on Windows WM_SETICON (small and big) as the window shows and at once on a change; macOS the Dock's icon at once; Linux the X11 window's icon at once (gtk_window_set_icon); GNOME Shell (46, seen 2026-12-22) and every Wayland desktop ignore it and take the icon from a desktop entry. The exe's embedded icon, shortcuts, a pinned taskbar button, the .app in Finder and the AppImage's desktop file keep Archo: they cannot change at run time, and RimArcho makes no shortcuts.
