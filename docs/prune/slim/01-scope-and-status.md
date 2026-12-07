# 01 · Scope and status

Each feature's own specification governs its details; `CHANGELOG.md` lists releases.

## 1. Version scope

- 1.1 (what have I not played): the content catalog (12 §2), untouched content (12 §3) and built-in Archo (15).
- 1.2: subscribe to and unsubscribe from Workshop collections in one action (07 §7); playthrough themes and content conflicts (12 §5).
- Long term (what is worth playing): player-shared packs (the sharing website is a separate project) and recommendations (12 §6).
- 1.x: runtime-only `Harmony.Patch` targets; conditional compatibility patches as facts; AllComps, icon and material audits; cross-references from Def field types; full Linux and macOS support.

## 3. Exclusions

- No general Workshop browser or search: worth playing starts from Mods the player owns and validated packs.
- No Mod acquisition hub; Mods arrive through Steam, Git and download-page subscriptions, and SteamCMD (which gets only the account name).
- No update without the player's confirmation (17 §5.1) and no resident background process.
- No network port: MCP uses only stdio (`TestArchNetwork`).
- No sleep screen and no recommendation list export.
- No code-signing certificate; README explains the SmartScreen prompt.
- RimArcho does not approve external agents' permissions: their harness decides; built-in Archo uses RimArcho's own confirmation.

## 4. Open work and validation

### 4.1 Open work

- 1.1: map Defs a save references back to their Mods (12 §1.4, §1.5); the content catalog; unused content and its page (12 §3, 16 §2.11); built-in Archo.
- Environments sharing a game installation, VM phase: Player.log with `-savedatafolder` on 1.6 and 1.7, two environments of one game, packs, test runs, the upgrade.
- Undecided: a test run compares with the newest Player.log even from an unrelated older list (20 §2); compare only with the same plan's log, or state its age.
- Operation log (13 §1.3) does not yet record: Mod settings writes, packs, lock library, environment, folder and plan removal, downloads, texture optimisation, Steam client updates, `config set`.
- Workshop favorites: showing favorite state needs a paged query of the player's favorites.
- Mod security scan (05 §5.7): uploader traits as context; call paths between two DLLs of one Mod.
- Undecided work lives on the ToDo board (project `rimarcho`) and in docs/research/.

### 4.2 Implemented, not yet validated

- T4: a new player enables, sorts and launches within 5 minutes.
- I4: a real diagnosis in Claude Code or Codex following README (14 §5).
- `_steam` rule: a local and a Workshop copy sharing a package ID both register in game, the Workshop one as `<package-id>_steam` (17 §6 item 3).
- Native-window keys (`ctrl+w`, menu key / `shift+F10`) and TUI keys in a real terminal.
- Cold-cache first scan after a reboot within 60 s; missing WebView2 in a VM.
- Pack Player.log redirection and rotation, including Waylith ignoring `-logfile` (03 §6.3, 10 §3).
- Real community data download (`archo data update`, about 50 MB).
- DDS textures look right in game on 1.6 and 1.7 (10 §2).
- GUI accessibility with Narrator and the A13/A17 branches of 16 §11.
- The rows still open in the release VM tests.

### 4.3 Limits of implemented features

- Mod settings: lists, dictionaries and nested values are read only (16 §2.9).
- 1.6 memory estimates on discrete GPUs are inferred from a VM calibration; a real-hardware run only if false warnings are reported (16 §2.17).
- Minimized-window WebView2 memory lowering calls the WebView2 API directly (17 §7.3); recheck it when upgrading Wails.
