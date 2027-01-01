English | [&#31616;&#20307;&#20013;&#25991;](README.zh-CN.md)

<div align="center">

<img src="https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/archo_ponder.gif" width="200" alt="Archo, RimArcho's mascot, drawn in crayon">

# RimArcho

**A RimWorld launcher and Mod manager that looks past your current list.**<br>
Game versions, playthroughs and saves, one click apart. When something breaks, your AI agent launches the game and finds the culprit: no more halving your Mod list for hours.

[![Latest release](https://img.shields.io/github/v/release/ToumanLin/RimArcho?label=release&color=a5b4fc)](https://github.com/ToumanLin/RimArcho/releases/latest)
[![Downloads](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2FToumanLin%2FRimArcho%2Fbadges%2Fdownloads.json)](https://github.com/ToumanLin/RimArcho/releases)
[![License: MIT](https://img.shields.io/github/license/ToumanLin/RimArcho?color=blue)](LICENSE)
[![Go version](https://img.shields.io/github/go-mod/go-version/ToumanLin/RimArcho?logo=go)](go.mod)
<br>
[![Platform: Windows | Linux | macOS (experimental)](https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20macOS%20(experimental)-0078d4)](#install)
[![RimWorld 1.5 (Testing) | 1.6 | 1.7](https://img.shields.io/badge/RimWorld-1.6%20%7C%201.7-c8a24a)](https://rimworldgame.com/)
[![Languages: English, Simplified Chinese, Traditional Chinese, Japanese, Russian, Korean](https://img.shields.io/badge/languages-English%20%7C%20%E7%AE%80%E4%BD%93%E4%B8%AD%E6%96%87%20%7C%20%E7%B9%81%E9%AB%94%E4%B8%AD%E6%96%87%20%7C%20%E6%97%A5%E6%9C%AC%E8%AA%9E%20%7C%20%D0%A0%D1%83%D1%81%D1%81%D0%BA%D0%B8%D0%B9%20%7C%20%ED%95%9C%EA%B5%AD%EC%96%B4-555)](internal/l10ndata/locale)
[![MCP: 55 tools](https://img.shields.io/badge/MCP-55%20tools-7c6cf0)](#ai-agents)
[![Discord](https://img.shields.io/badge/Discord-join-5865f2?logo=discord&logoColor=white)](https://discord.gg/HF2GVyurQs)

[Download](https://github.com/ToumanLin/RimArcho/releases/latest) ·
[User guide](UserGuide/user-guide.md) ·
[Changelog](CHANGELOG.md) ·
[Discord](https://discord.gg/HF2GVyurQs)

</div>

![RimArcho's start page: pick a game, pick a list, launch](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/01-home.webp)

I've played RimWorld for 1,600 hours, and too many evenings went into sorting Mods, relaunching and
chasing errors. RimArcho exists to give that time back. It is free and open source.

## What makes it different

Any Mod manager can sort a list and start the game. RimArcho also looks inside your Mods, your saves
and your game, and tells you what it found **before** you wait through a loading screen.

### It checks your Mods' code for danger

RimArcho reads every Mod's DLLs without running them and warns when a Mod combines abilities that
harmful Mods use: downloading a file and then running it, reading saved logins and sending them away,
unpacking a hidden program in memory. Mods confirmed malicious are on a signed list that updates
itself. Found a suspicious Mod? Please click **Report suspicious mod**: I am collecting
malware samples, and your report makes the community better.

![A Mod that can download files and start programs, with the calls found in its code](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/10-security.webp)

### It tells you whether the list will run

**Diagnostics › Checks** merges Defs and simulates XML patches the way the game does, reads Harmony patches from
the DLLs, checks dependencies and load order, and estimates whether your RAM and VRAM are enough.
What it calls serious comes from **45,700 error logs** shared by players, with new ones added every
week. After a crash it groups the log and names the Mod behind each error.

![Diagnostics › Checks: what breaks the game, what is worth knowing, and the last run's errors](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/02-can-it-run.webp)

### It opens your saves

See the colony, the Mods a save uses and what each of them left in it. Before you remove a Mod, RimArcho
says whether the save should still load and what would be lost: "3 colonists, 1 faction, 3 things".

![A save: whether it loads with the current list, and which Mods it needs](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/03-saves.webp)

### It shows which Mods slow your game down

**Game performance** plays your save in the background and shows where the time goes: each Mod's share,
stutters, garbage collection and loading time. Needs RimWorld 1.7.

![Game performance: speed reached, frame times, and the time each Mod takes](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/11-performance.webp)

### Change Mod options without starting the game

Edit your Mods' settings in RimArcho, record every Mod's settings window with one click, and keep a
separate set of options for each playthrough.

![Mod options: a Mod's own settings window, changed in RimArcho](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/12-mod-options.webp)

### Many lists, many games, one set of Mods

Keep a list per playthrough, with history you can go back to. Keep RimWorld 1.6 and 1.7 side by
side, sharing the same downloaded Mods, and play one at a time. **Packs** freeze a list with its Mod files, so a Workshop update
can't break a long colony.

![All lists: when each was played, its game versions and estimated memory](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/15-lists.webp)

### Your AI can do all of this too

Connect Claude, Codex or another agent and ask "which Mod causes this error?" or "tag all my weapon
Mods". It can even start the game to test its own fix. [More below](#ai-agents).

**And it stays light:** about 100 MB of memory at rest with 6,574 Mod copies and 601 Mods enabled.

## Install

| System | Download from [Releases](https://github.com/ToumanLin/RimArcho/releases/latest) | Then |
|---|---|---|
| **Windows** 10, 11 | `archo-<version>-windows-amd64.zip` ([Lanzou mirror](https://rimarcho.lanzn.com/b01i608qja), password `ctot`) | Unzip it into a folder of its own and open `RimArcho.exe`. |
| **Linux** x86-64 | `RimArcho-<version>-x86_64.AppImage` | `chmod +x` it and open it. |
| **macOS** 13+, Apple silicon (experimental) | `archo-<version>-darwin-arm64.zip` | Move `RimArcho.app` to Applications, then right-click › **Open** the first time. |

RimWorld 1.6 and 1.7 are supported, from Steam or DRM-free. The first-run guide finds your game and can
bring your lists over from RimSort, RimCrow, RimPy or RimStack; it never changes their files.
RimArcho updates itself, except the AppImage and Nix versions.

"Windows protected your PC", or it won't start? See the [FAQ](UserGuide/faq.md).

<details>
<summary><b>Linux tarball, Nix, macOS notes, building from source</b></summary>

**Linux tarball** (terminal, or a system that already has WebKitGTK): extract
`archo-<version>-linux-amd64.tar.gz` and run `./archo` (terminal UI, needs nothing installed) or
`./rimarcho` (window, needs GTK 3 and WebKitGTK 4.1: Ubuntu 22.04, Debian 12, Fedora 40 or newer).
Texture optimisation downloads todds on Ubuntu 24.04, Debian 13, Fedora 39 or newer; on older systems
put a native `todds` on `PATH`. Native, Proton and Flatpak Steam games are found. For Chinese,
Japanese and Korean text, install a CJK font such as Noto Sans CJK.

**Nix:** `nix run github:ToumanLin/RimArcho` opens the window, `nix run github:ToumanLin/RimArcho#archo`
the terminal UI. Archo Monitor is not included: set `RIMARCHO_MONITOR` to a Monitor folder.

**macOS:** the app is not notarized by Apple. If right-click › Open is refused, run
`xattr -dr com.apple.quarantine /Applications/RimArcho.app` once.

**From source** (Go 1.27 or newer): `go build -o archo.exe ./cmd/archo`, or
`pwsh scripts/release.ps1 -Version x.y.z` for a release zip. The design is in [docs/](docs/README.md).

**Optional:** [ilspycmd](https://github.com/icsharpcode/ILSpy) (needs the .NET SDK) to read Mods' C# code.

</details>

## AI agents

RimArcho works fully without AI. If you use an agent, connect it in one of two ways:

- **In the window:** Settings › Tools › AI clients (MCP) › **Copy MCP config**, then paste it into your AI app.
- **Let the agent do it:** give it this README.

![Settings, Tools: Copy MCP config](https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/readme/en/16-mcp-config.webp)

<details>
<summary><b>For the agent: how to set this up</b></summary>

1. Find `archo` (Windows: `archo.exe`, beside `RimArcho.exe`; macOS:
   `RimArcho.app/Contents/MacOS/archo`). If RimArcho is not installed, ask the player before downloading
   it from [Releases](https://github.com/ToumanLin/RimArcho/releases/latest) and check the file against its `.sha256`.
2. Run `archo status`. If no game is set up: `archo env detect`, then `archo env add main --detected`
   and `archo scan`.
3. Run `archo mcp config`: it prints the exact setup for each client. For Claude Code:
   `claude mcp add rimarcho -- <path to archo> mcp --tools grouped`.
4. You then see three tools. `catalog` lists the other 55 by group, `run_read` runs one that only reads,
   `run_change` one that changes something. Start with `run_read {"tool":"status"}`; for an error,
   `run_read {"tool":"guide","args":{"topic":"diagnose"}}`.
5. List edits can be undone and reach the game only when the list is saved or launched. Ask the player
   before anything that writes files, starts the game or removes something.

Every option, client and command: [Command line and AI agents](UserGuide/command-line.md). To write and
run small test Mods in the game, use the [RimWorld Probe skill](skills/rimworld-probe/SKILL.md).

</details>

**Does it help?** I broke a real 35-Mod game in five ways and let the same model repair it, three times
each. With RimArcho it fixed **15 of 15**; without, 10 of 15, using more tokens. [The test](UserGuide/command-line.md#the-troubleshooting-test)

## Archo Monitor

<img src="https://cdn.jsdelivr.net/gh/ToumanLin/RimArcho@readme-images/docs/assets/release-post/workshop-preview.gif" width="320" align="right" alt="Archo Monitor's preview: Archo watches the log and finds the Mod behind an error">

The small companion Mod that comes with RimArcho. It records what the game's own log leaves out, such
as which Mod's code was running when an error happened, and measures performance. It doesn't change
gameplay, has no network code, and can be added or removed at any time. RimWorld 1.5 to 1.7; needs Harmony.

<br clear="right">

## Privacy and safety

- List edits reach the game only when you save or launch; Mod options are written when you change them. List edits can be undone, and the Mods and saves you remove go to the Recycle Bin.
- No crash reports are sent by themselves. A small daily usage count is sent only if you leave it on, and you are asked first.
- Passwords are never stored, logged or put in a report.

Every file RimArcho writes, every address it contacts and every switch: [Privacy and safety](docs/privacy.md).

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

<details>
<summary><b>Who builds, approves and signs a release</b></summary>

- Windows releases are built from this repository by GitHub Actions
  ([`windows-release`](.github/workflows/ci.yml)), and only those builds are sent for signing.
  Each release is signed only after a manual approval. `archo.exe`, `RimArcho.exe` and Archo
  Monitor's `ArchoMonitor.dll` are signed, with SignPath Foundation as the publisher. Releases from
  before signing was set up are unsigned.
- Committers and reviewers: [ToumanLin](https://github.com/ToumanLin)
- Approvers: [ToumanLin](https://github.com/ToumanLin)
- Privacy: [What goes over the network](docs/privacy.md#what-goes-over-the-network). This program will not
  transfer any information to other networked systems unless specifically requested by the user or
  the person installing or operating it, except the automatic requests listed there,
  with how to turn each one off.

</details>

## Help and links

[User guide](UserGuide/user-guide.md) · [FAQ](UserGuide/faq.md) · [Changelog](CHANGELOG.md) ·
[Discord](https://discord.gg/HF2GVyurQs) · [Issues](https://github.com/ToumanLin/RimArcho/issues)

If RimArcho saves you an evening, a star on GitHub helps other players find it. Thank you!

## License

[MIT](LICENSE) © Touman Lin. RimArcho is a fan-made tool and is not affiliated with Ludeon Studios.

The startup hook that keeps 1.7 test runs off Steam adapts code from [RimWorld-AutoTest-Harness](https://github.com/xyzf2023/RimWorld-AutoTest-Harness) (MIT; its notice is in `internal/gametest/testhook`).
