# 16 · Interface · GUI technology (§8)

> Part of [16 · Interface](../../../specs/16-interface/README.md). Rules not listed here are guarded by tests (see `docs/prune/rules/16-8.tsv`).

## 8. GUI technology

### 8.1 Delivery

- `archo.exe` is a console program (double-click: TUI; CLI, `archo mcp`, `archo tui`; `archo gui` starts the window). `RimArcho.exe` is `-H windowsgui` with no console, accepts `--env <name>`, and runs command arguments as the CLI for its scan and analysis subprocesses.
- Linux: `archo` is static (`CGO_ENABLED=0`, no GTK); `rimarcho` (experimental) is `CGO_ENABLED=1 -tags gtk3` with GTK 3 and WebKitGTK 4.1 and behaves as `RimArcho.exe`. Oldest supported: Ubuntu 22.04, Debian 12, Fedora 40.
- `archo gui` starts an adjacent `RimArcho.exe` / `rimarcho` and returns (on Linux in its own session); otherwise it runs the window in-process. Builds without a window return the localized no-window message.
- On Linux without `DISPLAY` and `WAYLAND_DISPLAY` the window does not start GTK and says it needs a graphical desktop and that `archo` in a terminal is the same manager.
- Any window start error shows a message box in `RimArcho.exe`. Database upgrades over 300 ms show an uncloseable progress window (04 §4).
- `rimarcho` refuses WebKitGTK older than 2.44, naming the package to update and `archo`.

### 8.2 Frontend

- The frontend is plain HTML, CSS and ES modules: no framework, npm dependency or build step.
- The slow-check and SteamCMD corner cards keep the language they came in.
- Virtual scrolling creates only visible rows.
- Switching from one list's editor to another keeps the old lists inert and dims them only after 0.21 s; a failed switch shows the error placeholder.
- While a preview is pending no build starts, even by shortcut; re-estimating an uninstall removes the old confirmation buttons until the full result arrives.
- WebView2 user data is in `<data directory>/webview2`; WebKitGTK keeps `$XDG_DATA_HOME/rimarcho/` and `$XDG_CACHE_HOME/rimarcho/` (moving them is not implemented: Wails has no Linux data folder option).
- Edge resizing, Aero Snap, the maximized work area, shadows and corners are Wails' and Windows'; they need VM verification.
- Linux window: sets `WEBKIT_DISABLE_DMABUF_RENDERER=1` unless set; names the program `rimarcho`; `ui.gpu off` uses `WebviewGpuPolicyNever`; SIGTERM, SIGINT and SIGHUP close through `Window.Close()` (a running uninstall still refuses), a second signal quits; no view transitions off Chromium.

### 8.3 Security

- External descriptions are built with `textContent`, never inserted as HTML; images come only from the local cache through `/img`.
- On Windows Wails intercepts WebView2 resources and opens no TCP port.

### 8.4 Long tasks

- At startup an existing index shows at once, followed by an incremental scan; with no scan ever, scanning starts by itself.
- Go GUI methods do no inline work likely to exceed about 100 ms; longer work runs in goroutines or subprocesses.

### 8.5 Mouse

- Drag gestures: onto an Enabled row places at its number, below the last appends, within Enabled moves, to Staging stages, Enabled → Disabled disables, Staging → Disabled unstages; a selected row drags the selection; `esc` cancels, `u` undoes. Dragging uses mouse events, not HTML drag and drop; a press becomes a drag after 5 px; within 28 px of a list edge it scrolls; leaving the window cancels.
- Context menu groups, in order: plan actions (editor only), organize, open, versions, disk (red unsubscribe / recycle bin last).
- Arrow keys, the wheel and a single click never change data (16 §3.1 rule 1).
- Page history and `alt+←` / `alt+→` are GUI-only; the TUI ignores side buttons.

### 8.6 Icons and Windows resources

- Sizes 48 px and up show the whole portrait; 40 px and below show only the head.
- The window icon comes from the executable's icon group 3 (16, 20, 24, 32, 40, 48, 64, 256 px), else the PNG fallback; version info sets `FileVersion`, `ProductVersion`, `ProductName` RimArcho and `FileDescription` per executable.
- Off Windows the window icon is drawn at 64 px at each start; hicolor icons and a `.desktop` file are not implemented.

### 8.9 Repeated work

- The memory estimate runs when missing or over an hour old; Feedback replies at most once a minute; followed collections when older than ten minutes, once per list a session; the saves index one run at a time.
