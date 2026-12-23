English | [&#31616;&#20307;&#20013;&#25991;](privacy.zh-CN.md)

# Privacy and safety

RimArcho is built to respect your files. The full list of what it writes, and how uninstall
reverses each write, is in [02 · File writes and uninstall](../docs/specs/02-file-writes-and-uninstall.md).

**What it touches**

- **`ModsConfig.xml`**, only when you save or launch a list. The previous file is kept next to it as a
  backup and the new one replaces it atomically.
- **Links in the game's `Mods/` folder**, named `_Archo_…`, to Mods from SteamCMD, extra folders and
  the bundled Archo Monitor. It creates and removes only links with that prefix and never writes into
  their targets.
- **Things you ask for:** a backup version of a Mod, DDS textures next to the PNGs, a Mod settings value
  (after a `.rimarcho.bak` copy of the file), save renames and copies, RSC repairs (**Verify integrity** overwrites differing files).
- **Its own data:** `%APPDATA%\RimArcho\` (database, list history, caches) and the managed folder
  `%LOCALAPPDATA%\RimArcho\` (SteamCMD, tools, downloaded Mods), or the XDG folders on Linux.

**What it never does**

- No crash reports and no analytics beyond one [daily usage count](#daily-usage-count), which you
  choose on or off before anything is sent. Everything that goes over the network, and how to turn
  it off, is listed below.
- Your Steam password and Steam Guard code go only into SteamCMD's window on your PC. When SteamCMD
  asks for them, you can give them to RimArcho, which types them into that window for you (or you
  type them there yourself). They are never stored, logged, sent over the network or put in a
  feedback report. LoversLab signs in only in the site's own page.
- It never permanently deletes your content: removed Mods, saves, packs and settings files go to the
  Recycle Bin, and every list edit can be undone.
- An AI agent's changes reach the game only when a list is saved or launched, as yours do, and agents
  are told to ask you before anything that writes.
- Feedback reports are sent only when you press send, and you see their content first.

## What goes over the network

RimArcho sends its author only a feedback report you send, a slow check's timings if you agree, and
the [daily usage count](#daily-usage-count) if you leave it on. Everything it does online is listed here. Most requests carry the header `RimArcho (+https://github.com/ToumanLin/RimArcho)`
and, like any connection, your IP address. Switches are set in Settings or with
`archo config set <key> <value>`.

**By itself**, only while the window or `archo tui` is open (never the command line or
`archo mcp`): the automatic checks, starting 20 seconds after start, each at most once a day unless
noted. `updates.auto off` (Settings › About, "automatically check for updates") stops all of them.
They cannot be turned off one by one; `updates.interval` only changes how often.

| What | Where | What is sent | Also turned off by |
| --- | --- | --- | --- |
| RimArcho update check | `api.github.com`; on Windows also `api.steampowered.com` (the Archo Monitor item's description) and the Lanzou share (`rimarcho.lanzn.com`, `apifile.woozooo.com`, `developer4.lanrar.com`) | nothing of yours | `updates.source github` keeps GitHub only |
| Known-bad list (with the update check, at most once a day) | `github.com` (release `known-bad`); without it, Archo Monitor's copy from the Workshop, if installed | nothing of yours | — |
| Mod update check | `api.steampowered.com`; the Git hosts, download pages and LoversLab pages of Mods you subscribed to there | the Workshop IDs of Mods RimArcho downloaded with SteamCMD; to LoversLab, your LoversLab session if you connected an account | — |
| LoversLab session renewal (every 4 hours) | `www.loverslab.com` | your LoversLab session, only if you connected an account | disconnecting the account |
| Tool versions (weekly; only tools RimArcho installed) | Valve's SteamCMD update server, `api.github.com` (todds) | nothing of yours | — |
| Community data: sort rules, Steam database, replacements | `raw.githubusercontent.com` | nothing of yours | `data.rules.url`, `data.steamdb.url`, `data.replacements.url` set to a local file |
| Archo Monitor update | `api.steampowered.com`, then SteamCMD signed in anonymously | nothing of yours | — |
| [Daily usage count](#daily-usage-count) (once a UTC day) | the feedback relay, `rimarcho-feedback.toumanlin.workers.dev` | a random ID made on your PC, RimArcho's version, window or TUI, Windows version, Linux or macOS, interface and system language, your games' versions | `usage.ping off` (Settings › About) |
| [Shared Mod facts](#daily-usage-count), only if you turned them on (once a UTC day, at most 5) | the feedback relay | under the same random ID: a Workshop item's ID and the packageId it declares, where the community database lacks it; a translation pack's Workshop ID, the Mod's it translates and the language | `facts.share off` (off unless you turn it on) |
| Replies to feedback you sent (at window start and on the Feedback page) | the feedback relay, `rimarcho-feedback.toumanlin.workers.dev` | the report's number and its reply token | `feedback.replies off` |

**When you look at or do something:**

| What | Where | What is sent | Turned off by |
| --- | --- | --- | --- |
| Reporting a suspicious Mod, only when you press send | the feedback relay, `rimarcho-feedback.toumanlin.workers.dev` | the Mod's Workshop ID, RimArcho's version, what the security scan found, its DLLs' SHA-256 and your note, all shown before sending; never files, paths, your Mod list or accounts | not sent unless you send it |
| A Mod's Workshop description, when you select the Mod | `api.steampowered.com` | its Workshop ID | `workshop.fetch off` |
| Pictures in that description | the image hosts the Mod's author used | an ordinary image request | `workshop.images off` (or `workshop.fetch off`) |
| Collections: importing one, and re-reading those your lists follow when you open All lists | `api.steampowered.com` | the collection IDs | no switch (unfollow the collection) |
| RSC downloads, verification and history | GitHub (first helper install), Steam and its content servers | Workshop IDs, manifest and chunk requests | select the SteamCMD engine to disable RSC |
| RSC account downloads and collection edits | Steam | login token, item IDs and requested collection action | approve each action; optional Windows user-encrypted login, cleared locally by `archo workshop forget-login` |
| Subscribing, downloading Mods or the game | SteamCMD and the Steam client, which talk to Valve themselves; `api.steampowered.com` | Workshop IDs; your Steam account name if you use one (the password only goes into SteamCMD's window on your PC; RimArcho sends nothing of it) | you start each one |
| Installing SteamCMD, todds or a RimArcho update | Valve's SteamCMD download, GitHub (and Lanzou for updates) | nothing of yours | you start each one |
| Timings of a slow Can it run check (over 30 s), when you click send, or at most once a day without asking if you chose always send for the kinds of data this version sends (if a version sends new ones, it asks again) | the feedback relay, which adds them as a comment to one **public** GitHub issue | RimArcho's version, the OS, the game version, active and installed Mod counts, how long each step took (including starting the check's process and what the window did after it), how many files and bytes of game data (Defs) it read and how long that took (the slowest file's time and size, not its name), its CPU time, how long the computer slept and whether RimWorld was running during the check, whether it was the first check or a repeat, the 10 slowest patch operations and 5 slowest DLLs with their Mod's packageId and Workshop ID, the operation's class, XPath and patch file inside the Mod's folder, the CPU model and thread count, RAM, SSD or HDD; no local paths, user names or accounts (when it asks, the exact text is shown under "what is sent") | `feedback.timings off` |
| A feedback report | the feedback relay, which files it as a **public** GitHub issue | your text, a contact if you give one (kept out of the issue), and only the details you tick: versions, OS, enabled Mods, log errors, paths with your user name replaced | you press Send, after seeing it |
| The open feature requests, while you write one | the feedback relay | nothing of yours | no switch |
| Importing a Rentry list | `rentry.co` | the page ID | you start it |

### Daily usage count

So I know how many people use RimArcho, which versions and languages, and whether they come back,
RimArcho sends one small record a day while the window or `archo tui` is open. You choose on or off
in the first-run guide (or on a one-time card) before anything is sent; the command line and
`archo mcp` never send it, and an AI agent cannot turn it on.

- **The ID** is a random number made on your PC the first time. It is not your Steam account, your
  computer's or your own name, and nothing else in RimArcho knows it. It only lets one install count
  once a day and be recognised the next time.
- **What is sent:** that ID, RimArcho's version and whether it is a prerelease, window or TUI, Windows
  10, 11, Linux or macOS, the interface language and your system's language, and the game versions of your
  Game Configs. No Mods, lists, paths, saves, accounts or hardware. Settings › About › "what is sent"
  shows the exact next record.
- **What the relay keeps:** one row per ID and day for 180 days; after that, only totals without IDs.
  It sees your IP address, as any connection does, and uses it only to allow at most 50 records a day
  from one address; it stores neither the address nor a hash of it.
- **Your controls** (Settings › About, or `archo usage`): turn it off (`usage.ping off`), see what
  the relay holds under your ID (`archo usage held`), delete all of it at once (`archo usage forget`),
  or start over with a new ID (`archo usage reset-id`). With automatic checks off
  (`updates.auto off`) nothing is sent either.
- **Shared Mod facts** are a separate choice, off until you turn them on (Settings › About, "share
  public Mod facts"). They fill gaps in the community database for other players: which packageId
  a Workshop item declares, and which Mod a translation pack translates. Only Workshop IDs,
  packageIds and a language, at most 5 a day, under the same ID, so the relay learns which of these
  items your copy has. They are kept 180 days and deleted with the rest by `archo usage forget`.
  Before anything enters RimArcho's data, I check each fact against the Workshop myself.

**How it connects.** Through the Windows proxy by default (`network.proxy`: `system`, `off` or a
proxy URL). A GitHub request that fails is retried through public GitHub mirrors (`gh-proxy.com`,
`gh.monlor.com`, `ghm.078465.xyz`), which then see the GitHub address; RimArcho's own update metadata and
checksums never go through them. `network.github_mirror off` stops this. After a failed request
with no proxy set, RimArcho tries the usual proxy ports on your own PC (127.0.0.1). The Lanzou share
is read directly, not through the proxy; RimArcho answers its simple bot check (a fixed calculation,
no page scripts run) and, like for download pages you subscribe to, sends a browser's user agent.
Checks of Mods subscribed from Git do not use the proxy setting. Links you open go to your browser.

[Archo Monitor](../README.md#archo-monitor), the in-game Mod, has no network code: it writes its log next to
your saves. RimArcho changes no Windows settings; it only reads the registry (the proxy settings,
Steam's folder).

**Uninstall** (Settings, or `archo uninstall`) shows what it will remove, takes away its links and
data, and leaves your game, Mods and saves as they were.
