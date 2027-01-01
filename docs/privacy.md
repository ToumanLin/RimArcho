English | [&#31616;&#20307;&#20013;&#25991;](privacy.zh-CN.md)

# Privacy and safety

RimArcho is built to respect your files. The full list of what it writes, and how uninstall
reverses each write, is in [02 · File writes and uninstall](../docs/specs/02-file-writes-and-uninstall.md).

**What it touches**

- **`ModsConfig.xml`**, only when you save or launch a list, or uninstall RimArcho (which takes its
  entries out or puts the backup back). The previous file is kept next to it as a backup and the new one
  replaces it atomically.
- **Links in the game's `Mods/` folder**, named `_Archo_…` (for packs `!ArchoPack_…`), to Mods from
  SteamCMD, extra folders and the bundled Archo Monitor. It creates and removes only links with those
  prefixes and never writes into their targets.
- **Small files the game needs to start as you asked:** a missing `steam_appid.txt` in the game folder
  when it starts the game directly, and a missing Mod settings file, copied from the same Mod's
  settings under another folder name.
- **Things you ask for:** a backup version of a Mod, DDS textures next to the PNGs, a Mod settings value
  (after a `.rimarcho.bak` copy of the file), save renames and copies, replacing a Mod copy with another
  version, the Workshop ID in a Mod you publish (`About/PublishedFileId.txt`),
  and RSC repairs (**Verify integrity** overwrites differing files and makes no backup of them).
  **Switch to Steam** and rebuilding Steam's Workshop list also write in Steam's Workshop folder, after
  you confirm.
- **Its own data:** `%APPDATA%\RimArcho\` (database, list history, caches) and the managed folder
  `%LOCALAPPDATA%\RimArcho\` (SteamCMD, tools), or the XDG folders on Linux. Mods it downloads and
  copies go to a `RimArcho\` folder at the root of the game's drive, or to the managed folder.

**What it never does**

- No crash reports. The only statistics are the ones you say yes to: the
  [daily usage count and fallback diagnostics](#daily-usage-count), and
  [Improve network stability](#improve-network-stability). Everything that goes over the network, and
  how to turn it off, is listed below.
- Your Steam password and Steam Guard code go only into SteamCMD's window on your PC. When SteamCMD
  asks for them, you can give them to RimArcho, which types them into that window for you (or you
  type them there yourself). They are never stored, logged, sent over the network by RimArcho or put in
  a feedback report. RSC never asks for the password: you approve its sign-in with a Steam Guard QR
  code. LoversLab signs in only in the site's own page.
- It never permanently deletes your Mods, saves, packs or settings files: what you remove goes to the
  Recycle Bin, and the last 100 edits of a list can be undone. You cannot get back a file that Verify
  integrity overwrote; it says so before it starts. RimArcho does delete its own files for good: automatic
  save backups beyond the newest five (backups you make stay) and the DDS textures it converted.
- An AI agent's list edits reach the game only when a list is saved or launched, as yours do; Mod
  settings it changes are written at once. Agents are told to ask you before anything that writes, but
  whether they do is up to your agent and its settings.
- Feedback reports are sent only when you press send, and you see their content first.

## What goes over the network

With network research enabled, a sampled download or update can include counts of
verified mainland cache and HTTPS blocks, cache misses and HTTPS recoveries,
and an effective speed range. The relay groups these by broad region and network
operator (ASN) at the reporting edge. No chunk identifiers, download permits,
file names or account identifiers are included in these operation statistics.

**Network Beta 5:** For anonymous public Workshop downloads and Network Beta packages,
RimArcho may get encrypted chunks from Steam-assigned mainland caches over HTTP.
The network can see the chunk identifier and a temporary, potentially reusable anonymous
Steam CDN delivery query. These are not Steam account credentials. RimArcho keeps
the manifest on HTTPS and checks the content before accepting it. Game, DLC and
account downloads do not use this path. Leave Network Beta to stop new such requests.

RimArcho sends me only what you send yourself (a feedback report, a report of a suspicious Mod, a +1,
a slow check's timings) and what you said yes to: the [daily usage count](#daily-usage-count) with its
fallback diagnostics, shared Mod facts and [Improve network stability](#improve-network-stability).
Everything it does online is listed here. Most requests carry the header
`RimArcho (+https://github.com/ToumanLin/RimArcho)` and, like any connection, your IP address. Switches
are set in Settings or with `archo config set <key> <value>`.

"The feedback relay" below is my server at `feedback.zixianz.com`, which runs on Cloudflare.

**By itself**, only while the window or `archo tui` is open (never the command line or
`archo mcp`): the automatic checks, starting 20 seconds after start, each once a day unless noted
(by default; `updates.interval` can halve or double the wait). `updates.auto off`
(Settings › About, "Automatically check for updates") stops all of them, except change notes and
replies, which have their own switches.

| What | Where | What is sent | Also turned off by |
| --- | --- | --- | --- |
| RimArcho update check | `api.github.com`; on Windows also `api.steampowered.com` (the Archo Monitor item's description) and the Lanzou share (`rimarcho.lanzn.com`, `apifile.woozooo.com`, `developer4.lanrar.com`) | nothing of yours | `updates.source github` keeps GitHub only |
| Known-bad list (with the update check, at most once a day) | `github.com` (release `known-bad`); without it, Archo Monitor's copy from the Workshop, if installed | nothing of yours | — |
| Mod update check | `api.steampowered.com`, or Steam through RSC once it is installed; the Git hosts, download pages and LoversLab pages of Mods you subscribed to there | the Workshop IDs of Mods RimArcho downloaded with SteamCMD or RSC; to LoversLab, your LoversLab session if you connected an account | — |
| Change notes of the newest updates (after that check and after a scan) | `steamcommunity.com`; `api.github.com` or `gitlab.com` for Git Mods | the Workshop IDs or repository names | `workshop.fetch off` (`updates.auto off` stops it only after the check) |
| LoversLab session renewal (every 4 hours, sooner when it is about to expire) | `www.loverslab.com` | your LoversLab session, only if you connected an account | disconnecting the account |
| Tool versions (weekly; only tools RimArcho installed) | Valve's SteamCMD update server, `api.github.com` (todds) | nothing of yours | — |
| Community data: sort rules, Steam database, replacements, Mods known to work on newer game versions, the translation map; suggested names if you turned them on | `raw.githubusercontent.com`, `github.com` | nothing of yours (for suggested names, the file of your language is asked for) | `data.rules.url`, `data.steamdb.url`, `data.replacements.url`, `data.noversionwarning.url` set to a local file; `modtext.show off` (off unless you turn it on) |
| Archo Monitor update | `api.steampowered.com`, then SteamCMD signed in anonymously | nothing of yours | — |
| [Daily usage count](#daily-usage-count), only if you turned it on (one record per UTC day, replaceable) | the feedback relay | a random ID made on your PC, RimArcho's version, window or TUI, Windows version, Linux or macOS, interface and system language, your games' versions; with Improve network stability on, the Network Beta setting and upgrade outcomes | `network.fallback off` |
| [Shared Mod facts](#daily-usage-count), only if you turned them on (once a UTC day, at most 5) | the feedback relay | under the same random ID: a Workshop item's ID and the packageId it declares, where the community database lacks it; a translation pack's Workshop ID, the Mod's it translates and the language | `facts.share off` (off unless you turn it on) |
| Connection tests of [Improve network stability](#improve-network-stability), only if you turned it on (at most once in 7 days) | the feedback relay, my server in Beijing, `gitgud.io` | see below | `network.research off` (off unless you turn it on) |
| Replies to feedback and suspicious Mod reports you sent (at window start, every 3 hours and on the Feedback page) | the feedback relay | the report's number and its reply token | `feedback.replies off` |

**When you look at or do something**, in the window, the TUI, the command line or through an agent:

| What | Where | What is sent | Turned off by |
| --- | --- | --- | --- |
| Reporting a suspicious Mod, only when you press send | the feedback relay | the Mod's Workshop ID, RimArcho's version, what the security scan found, its DLLs' SHA-256 and your note, all shown before sending (on the command line, `archo security report` shows it and `--send` sends it at once); includes the local Workshop update time and warning files’ types, sizes, rules and hashes (numbered placeholders instead of paths unless you attach files; attaching also sends Mod-relative paths to the relay), not absolute paths, your Mod list or accounts. Only if you choose: those files (20 MiB total), encrypted for the maintainer and sent directly to the relay, not through Beijing. Contents can include personal information. The relay retains attachments for up to 30 days; interrupted uploads can be retried in memory for 30 minutes in this session | not sent unless you send it |
| A Mod's Workshop description, when you select the Mod | `api.steampowered.com`; `steamcommunity.com` for the page in your language | its Workshop ID and the interface language | `workshop.fetch off` |
| A Mod's change notes | `steamcommunity.com`; `api.github.com` or `gitlab.com` for Git Mods | its Workshop ID or repository name | `workshop.fetch off` |
| Translation packs for a Mod that lacks your language, when you select the Mod | `api.steampowered.com`; `steamcommunity.com` (a Workshop search, if the translation map knows none) | the packs' Workshop IDs; for the search, the Mod's name and the word for your language | `workshop.fetch off` |
| Pictures in descriptions, pages and READMEs | the image hosts the author used | an ordinary image request | `workshop.images off` (or `workshop.fetch off`) for Workshop descriptions |
| Collections: importing one, and re-reading those your lists follow when you open All lists | `api.steampowered.com` | the collection IDs | no switch (unfollow the collection) |
| Preview of a page or Git repository you paste into Add a subscription | that site; a README comes from `raw.githubusercontent.com`, `gitlab.com`, `gitgud.io` or `codeberg.org` | the address; to LoversLab, your session | you paste it |
| Downloading a Mod from a Git host or download page | that site, and the file hosts it sends RimArcho to | the address; to LoversLab, your session (never to another host) | you start each one |
| LoversLab sign-in, and on Windows downloads through its own page | the site, in a browser window inside RimArcho, with whatever that page loads | what you enter there; RimArcho keeps the session encrypted on your PC | you open it |
| RSC (RimArcho Steam Connector): background preparation, Workshop reads, downloads, verification and version history | GitHub, fallback mirrors, Lanzou, Steam or the release service (first helper install), Steam and its content servers, signed in anonymously | Workshop IDs, manifest and chunk requests | select the SteamCMD engine to disable RSC |
| RSC account downloads and collection edits | Steam | login token, item IDs and requested collection action | approve each action; optional Windows user-encrypted login, cleared locally by `archo workshop forget-login` |
| Subscribing, downloading Mods or the game | SteamCMD and the Steam client, which talk to Valve themselves; `api.steampowered.com` | Workshop IDs; your Steam account name if you use one (the password only goes into SteamCMD's window on your PC; RimArcho sends nothing of it) | you start each one |
| Workshop votes and Steam favorites: showing them, voting, adding or removing | the running Steam client, with the account signed in there | the Workshop ID and your choice | you open them |
| Publishing your Mod to the Workshop | the running Steam client, with the account signed in there | the Mod's files, its preview picture and the page's details; a new item is private unless you choose otherwise | you confirm each one |
| Installing SteamCMD, todds or a RimArcho update | Valve's SteamCMD download, GitHub (and Lanzou for updates) | nothing of yours | you start each one; only if you chose Network Beta, RimArcho updates (and the way back to the regular version) are downloaded by the automatic checks and installed when you close it: `updates.auto off` |
| Diagnostics when GitHub needed a [second way](#daily-usage-count), only if you turned Fallback network on | the feedback relay | which kind of GitHub address, the ways tried and how each ended; no ID, no address | `network.fallback off` |
| Samples of ordinary page, file and Mod downloads, only if you turned [Improve network stability](#improve-network-stability) on | the feedback relay | see below | `network.research off` |
| Timings of a slow Diagnostics › Checks run (over 30 s), when you click send, or at most once a day without asking if you chose always send for the kinds of data this version sends (if a version sends new ones, it asks again) | the feedback relay, which adds them as a comment to one **public** GitHub issue | RimArcho's version, the OS, the game version, active and installed Mod counts, how long each step took (including starting the check's process and what the window did after it), how many files and bytes of game data (Defs) it read and how long that took (the slowest file's time and size, not its name), its CPU time, how long the computer slept and whether RimWorld was running during the check, whether it was the first check or a repeat, the 10 slowest patch operations and 5 slowest DLLs with their Mod's packageId and Workshop ID, the operation's class, XPath and patch file inside the Mod's folder, the CPU model and thread count, RAM, SSD or HDD; no local paths, user names or accounts (when it asks, the exact text is shown under "what is sent") | `feedback.timings off` |
| A feedback report, or a follow-up to one | the feedback relay, which files it as a **public** GitHub issue (a follow-up as a comment) | your text, a contact if you give one (kept out of the issue), and only the details you tick: versions, OS, enabled Mods, log errors, paths with your user name replaced; for a follow-up also the report's number and reply token | you press Send, after seeing it |
| The open feature requests, while you write one, and a +1 you give | the feedback relay | nothing of yours; for a +1, the request's number | no switch; you click +1 |
| Asking what the relay holds under your ID, or deleting it | the feedback relay | your random ID | you start it |
| Importing a Rentry list | `rentry.co` | the page ID | you start it |

RSC is the preferred way to download Workshop Mods on Windows x64. It works only with Improve network
stability on and the proxy set to System; it turns neither on for you. Otherwise, and for what it could
not finish, RimArcho uses SteamCMD.

With RSC and Workshop fetching enabled, the window can download and verify the helper in the background
at startup or when enabled. It opens an anonymous Steam connection without requesting a Mod or using a
saved account. A slow Workshop lookup may also ask the Steam web service before the first reply arrives.
Recent route preferences stay in memory for two minutes.

### Daily usage count

So I know how many people use RimArcho, which versions and languages, and whether they come back,
RimArcho sends a small daily record while the window or `archo tui` is open. You choose on or off
in the first-run guide (or on a card that asks later) before anything is sent; the command line and
`archo mcp` never send the count, and an AI agent cannot turn it on.

- **The switch** is **Fallback network** (Settings › Accounts and network › Network, or
  `archo config set network.fallback on` or `off`). On means three things together: when GitHub cannot
  be reached, RimArcho tries other ways to it; it sends diagnostics when that happens; and it sends the
  daily count. Off stops all three. There is no separate switch for the count.
- **If you come from an earlier version**, your answer stays. On stays on, off stays off. If you never
  answered, RimArcho still tries other ways to GitHub but sends no diagnostics, and the count goes on
  only if you had said yes to it before; until you choose, `usage.ping off` still turns that count off.
- **The ID** is a random number made on your PC the first time. It is not your Steam account, your
  computer's or your own name. It lets one install count once a day and be recognised the next time.
  Shared Mod facts use the same ID, and so do the connection tests of Improve network stability while
  the count is on. Nothing else sends it.
- **What is sent:** that ID, RimArcho's version and whether it is a prerelease, window or TUI, Windows
  10, 11, Linux or macOS, the interface language (and whether it follows the system) and your system's
  language, and the game versions of your Game Configs. No Mods, lists, paths, saves, accounts or
  hardware. "What is sent" under Fallback network shows the exact next record.
- **Network Beta:** if Improve network stability is also on, that same record under your ID includes
  whether you chose Network Beta (even if off) and counts of successful and failed Beta upgrades.
  Success means the expected version started. Failed checks and cancelled downloads don't count.
  Results count on the UTC day they're reported. A change of version or settings can replace that
  day's record, not add another. With Improve network stability off, the record omits these fields.
- **What the relay keeps:** one row per ID and day for 180 days; after that, only totals without IDs.
  It sees your IP address, as any connection does, and uses it only to allow at most 50 records a day
  from one address; neither the address nor a hash of it is stored with the count.
- **Fallback diagnostics** are sent only after a GitHub request needed a second way, by any RimArcho
  program, the command line and `archo mcp` included. They hold the kind of GitHub address (such as API
  or download), the kind of request, which ways were tried (direct, a proxy, which mirror), where each
  one stopped and roughly how long it took, and whether your system language is Simplified Chinese. No
  ID, no web address and no file name. The relay keeps daily totals for 30 days, including totals by
  country, region in mainland China and network operator derived from the connection's IP address.
- **Your controls** (Settings › Accounts and network › Privacy, "Your ID", or `archo usage`): see the
  counts and the number of Mod facts the relay holds under your ID (`archo usage held`), delete all of it at once,
  connection tests included (`archo usage forget`), or start over with a new ID (`archo usage reset-id`);
  what is stored under the old one then expires. With automatic checks off (`updates.auto off`) no count
  is sent either.
- **Shared Mod facts** are a separate choice, off until you turn them on (Settings › Accounts and
  network › Privacy, "Share public Mod facts"). They fill gaps in the community database for other
  players: which packageId a Workshop item declares, and which Mod a translation pack translates. Only
  Workshop IDs, packageIds and a language, at most 5 a day, under the same ID, so the relay learns which
  of these items your copy has. They are kept 180 days and deleted with the rest by `archo usage forget`.
  Before anything enters RimArcho's data, I check each fact against the Workshop myself.

### Improve network stability

Network Beta 5 also reports which fixed groups were drawn, whether the time budget expired, which server groups were unavailable, the category of a manifest certificate error (not the hostname or certificate), and separate outcomes and time ranges for the Steam directory, connection and anonymous login. A detected network change stops the round. Route preferences are local to the process.

**Network Beta only:** with both settings on and no proxy, an extra idle round can run once per 24 hours, separately from the weekly checks. It samples up to two fixed groups: Steam anonymous connection, delivery servers (64 KiB file prefixes), Workshop public details, GitHub release checksums and signed backup, raw text, or Beijing health. No Steam account, subscriptions or personal files. Signed plans can change weights only. Each round has 30 seconds and 2 MB of socket I/O including plan and upload (not DNS or packet overhead). Separate totals cover test results and time bands by language group, build and plan counts, and paired results by country, mainland region and network provider. No raw address or installation ID is stored for these trials. Destinations see the connecting address.

An update or first Steam Connector download can include stage outcomes and time ranges. For Steam delivery we distinguish two server groups (listed mainland providers and other Steam servers), not individual hosts. Repeated requests within a stage contribute one outcome and the slowest time range. No server address or download URL is included.

This helps me find out where connections fail and what works better, above all in mainland China. It is
off until you turn it on (Settings › Accounts and network › Privacy, or `network.research`); an AI agent
cannot turn it on. If you turned it on in an earlier version, it stays on and now measures more: the
page and file samples, the GitGud test and, with daily counting on, the Beta fields described above.

It measures three things:

- **Connection tests**, only while the window or `archo tui` is open and no proxy is in use. Once a day
  RimArcho draws a lot: 1 in 10, or 1 in 2 on a day GitHub needed a second way. After a test there is none
  for 7 days. It tries several ways to connect to the feedback relay and my server in Beijing,
  and asks once whether `gitgud.io` answers. This check is separate from the samples below.
- **Samples of what you do anyway**, also from the command line and `archo mcp`: each ordinary page,
  file, picture or Workshop request and Git version check has a one-in-five chance. Final install
  and update results, RSC transfers, reachability checks, Git clones and Git updates skip that draw.
  Both groups share a limit of 6 samples per UTC day, at least a minute apart. Each site gets at most
  two ordinary samples and two final delivery or RSC samples; Workshop reads share a separate limit
  of two within the six. Each says RimArcho's version, which site it was (GitHub, GitLab,
  GitGud, LoversLab or Steam), what kind of action, how it ended, and roughly how long it took, how much
  came and how fast. For RSC also how long signing in took and how often it changed servers.
  Workshop samples can also say whether a Steam connection was reused, whether a page
  request started but Steam supplied the answer, and which service signaled a limit or was
  cooling down. These samples contain no item, account or session identifiers.
- **SteamCMD downloads**, also from the command line and `archo mcp`: at most 6 a day. Each says whether
  SteamCMD signed in anonymously or with an account (not which one), roughly how many Mods and how much
  data, how long each step took, how it ended, and which kind of Steam content server it used and in
  which place.

**What is sent** is always in rough steps, such as "under 3 seconds", with the connection type (IPv4 or
IPv6, HTTP version) and whether your system language is Simplified Chinese. Connection tests also say
which way the result was sent and how many earlier results were not. No Mod, file name, web
address, account or IP address is in it. The samples and SteamCMD records carry no ID.

**Your ID and location.** Of these three kinds of reports, only connection tests can carry your ID,
and only with daily counting on. The GitGud test never carries it. For identified tests the relay
also records country, region and network operator. **Even with counting off**, the relay groups some
ID-free samples (including Workshop reads, RSC transfers and completed downloads) by country, region
in mainland China and network operator. It derives these from the connection's IP address, which may
belong to a proxy, and does not save the address.

**What the relay keeps:** daily totals for 30 days and, for tests with an ID, one row per test for 30
days. `archo usage held` lists those tests; `archo usage forget` deletes the rows, not anonymous totals.

**To stop it**, turn it off; a test under way stops too. `updates.auto off` also stops all of it. RSC
needs this switch, so Workshop downloads then use SteamCMD. `archo network research <file>` runs one
test by hand and only saves it; `archo network research send <file>` sends that file, without an ID.

**How it connects.** Through the Windows proxy by default (`network.proxy`: `system`, `off` or a
proxy URL). A GitHub request that fails is retried through public GitHub mirrors (`gh-proxy.com`,
`gh.monlor.com`, `ghm.078465.xyz`), which then see the GitHub address. The checksum and details of a
RimArcho update never come from them; at most, when GitHub cannot be reached, a mirror tells RimArcho
the number of the newest version. `network.github_mirror off` stops the mirrors, and so does
`network.fallback off`, unless you set a mirror yourself. After a failed request with no proxy set,
RimArcho tries the usual proxy ports on your own PC (127.0.0.1).

When the feedback relay cannot be reached, a feedback report is tried in several ways. That can include
asking `cloudflare-dns.com` or `dns.google` for the relay's address; they see only its name. If that fails
too, feedback reports, suspicious Mod reports, Mod facts and connection tests go through my server in
Beijing, which passes them on and keeps no copy or log. `network.fallback off` stops this.

The Lanzou share is read directly, not through the proxy; RimArcho answers its simple bot check (a fixed
calculation, no page scripts run) and, like for download pages you subscribe to, sends a browser's user
agent. SteamCMD, the Steam client and browser windows use their own network settings. Links you open go
to your browser.

[Archo Monitor](../README.md#archo-monitor), the in-game Mod, has no network code: it writes its log next to
your saves. RimArcho changes no Windows settings; it only reads the registry (the proxy settings,
Steam's folder).

**Uninstall** (Settings, or `archo uninstall`) shows what it will remove and asks once. It takes away its
links, tools, data and program files, the DDS textures it made, and its own entries in `ModsConfig.xml`.
Backup versions of Mods go to the Recycle Bin unless you keep them; packs, saves and downloaded games are
kept unless you choose otherwise. Your game, the Mods you subscribed to and the game's own saves stay.
What the relay holds is not deleted by it; use `archo usage forget` first.
