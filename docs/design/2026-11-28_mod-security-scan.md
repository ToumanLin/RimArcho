# Mod security scan

2026-11-28. Status: built on branch `claude/mod-security-scan-57050d`, not merged.
Specifications: 05 §4.3 "Security layer", §5.7; 09 §2; 16 §4.1, §5; 14 §2; 18 §2.

## The problem

Malicious Workshop Mods are real. In May 2026 the RimWorld Discord named two:
modified copies of other creators' Mods, uploaded from new, private,
one-item accounts, that pushed malware downloads. Other games had obfuscated Workshop Mods that
dropped files and stole Discord accounts. A Mod can also show a fake red letter or dialog that
sends the player to a "fix" download or an invite. In-game scanners (RimGuard, Workshop
3847310082) run after the game has started, when every Mod's code has already run.

## Decisions

1. **Report what a Mod can do, with evidence, not a verdict.** RimArcho is not an antivirus.
   Every output says so, and "can" is not "did".
2. **Rate by combinations.** One capability alone is information: the network (update checks),
   opening web pages, starting a program (opening a folder), reflection. A finding needs a
   combination that one action needs: a download written to a file and a start, bytes
   downloaded and loaded as code, login stores and the network, a letter whose button opens a
   download, a webhook address, writes into other programs' memory.
3. **Scan before the game starts.** The scan reads the files; nothing is run. That is the
   advantage over in-game scanners.
4. **Combinations follow the Mod's own calls, two calls deep.** Download in A and start in B,
   both called by C, combine. A longer path through a Mod's interface (a settings window that
   reaches an update check and an "open folder" button) says nothing about one action: on the
   host's Workshop Mods, a three-call reach gave eleven false High findings and two calls none.
5. **A letter's link is judged by the letter.** What a letter or dialog's buttons do comes from
   the delegates the method that builds it passes; what it says comes only from the strings of
   that method and of its buttons. A link to the Mod's Workshop page or repository is not a lure
   on its own; download paths on those hosts are not trusted (anyone can upload a release).
6. **An incomplete scan never reads as "nothing found".** Native code, unreadable or very large
   DLLs and DLLs inside DLLs that are not read leave the level "not fully read".
7. **Libraries by SHA-256 only** (`internal/modsec/libraries.json`), never by file or Mod name:
   a changed copy of 0Harmony is scanned like any DLL. The list ships empty; Harmony itself
   meets no rule (its emit, reflection and memory protection calls are information).
8. **What the game never loads is capped.** A DLL outside an `Assemblies` folder runs only when
   loaded code loads it: at most medium, unless a loaded DLL of the Mod loads DLLs. A Mod's copy
   of `Assembly-CSharp` or another game assembly is never loaded (05 §5.3) and not rated.
9. **Cache by content.** DLL reports by SHA-256, Mod reports by snapshot hash. Interface
   processes only read them; the scan runs in the scan and check children.

## What I compared with

RimGuard's `RiskScanner.cs` (decompiled, benign, license unknown: ideas only, no code). Kept:
the severity wording ("high risk does not prove malicious intent"), no lowest rating when the
analysis was incomplete, results keyed to file SHA-256. Beaten: RimGuard runs after the game
starts, looks within one method, misses reflection by string and encoded strings, and has no
fake-letter rule, update comparison, copy detection or known-bad list.

## False positives on real Mods

The host's 1,306 Workshop Mods, read in place by a test binary (no RimArcho home, nothing
written into Mod folders). Names and the per-Mod list are in `D:\RimArcho-test\mod-security\`
(not committed). Pass 5: 1 high, 3 medium; pass 6 (revised levels): none.

| Pass | High | What I changed after it |
| --- | --- | --- |
| 1 | 27 | Full call closure through compiler closure classes joined every lambda of a class; `.dll.old` backups read as disguised programs; the game's own `Assembly-CSharp.dll` copies in build folders |
| 2 | 7 | Closure classes no longer special (only state machines and the Mod's own windows and letters); `Assembly.Load(name)` is not loading bytes; embedded DLLs are scanned instead of flagged |
| 3 | 6 | `System.Net.WebUtility` and other parsers are not the network; a download must write a file or load bytes; trusted hosts for letters |
| 4 | 3 | Reach of three calls cut to two; game restarts are not starting a program; a letter's lure words only from its own text |
| 5 | 1 | "link to a program" matched `.com` hosts |

The player rejected this result: the high and the three mediums are all ordinary Mods (an
obfuscated Mod using the network, Dotfuscator's marker, PowerShell for the clipboard with a
settings dialog that starts a program, a feedback client at a numeric address). Name tweaks
would only move the line, so I redefined the levels instead (pass 6 below).

## Levels (revised)

- **High** is evidence clean Mods do not produce: a file downloaded and then started or loaded;
  login stores read and sent (an upload, a webhook, a Telegram bot); autostart places or Defender
  exclusions with a start or a registry write; a webhook or Telegram bot with the network; writes
  into other programs' memory; the keyboard read and sent; a program disguised as another file;
  a script that both downloads and runs; a letter (not from the Mod's settings) that lures players
  to an untrusted link or a program link; a known-bad hash; and any of these new in an update.
- **Medium** is the same evidence with one link missing that clean Mods still do not produce:
  login stores and the network without a send; a letter button to a program link without lure
  wording; letter text in XML with a lure and an untrusted link but no code that opens letters;
  and a modified copy, which shows only for a Mod that already meets a rule.
- **Information**, never a finding and never a warning colour: the network, sending data,
  starting programs, command shells, numeric addresses, paste sites and file hosts, dialog
  buttons that start programs, invites, programs and scripts in the folder, and hidden code.
- **Hidden code** (obfuscator markers, unreadable names, encoded strings, calls by name) is never
  a finding. It marks the findings of its DLL (`Hit.Hidden`), which makes them likely.
- "Not fully read" (native DLLs) shows without an icon, in muted text.

| Pass | High | Medium | What changed |
| --- | --- | --- | --- |
| 6 | 0 | 0 | The levels above; downloads called by name count as downloads; a script needs a download and a run |

Validation, unchanged binary, on a second machine (a laptop, 1,305 Workshop Mods): 0 high,
0 medium, 304 information, 2 not fully read. Its Mods turned out to be the same Workshop items
with the same DLL hashes as the development machine's, so this checks the build on another
machine, not the rules on other Mods. An independent set is still open.

## What the revised levels give up

An attacker can now pass without a warning by:

- obfuscating code that does something only the network shows (no download-and-run, no login
  stores): hidden code alone is information;
- sending data to a paste site, file host, tunnel or numeric address that is not a webhook or
  Telegram bot, unless login stores are read in the same call path;
- starting a program they ship in the Mod folder (a start alone and programs alone are
  information) or running PowerShell with a command built at run time;
- a dialog button that starts a program, or a lure in a dialog opened from a method whose type
  is named settings, config or options;
- splitting the download and the start across more than two calls or across two DLLs;
- loading code that was downloaded by another Mod or written earlier (no call path between).

The fixtures that must still be caught (`testdata/dotnet/SecMods/Mods.cs`):

| Fixture | Caught as |
| --- | --- |
| Download in one method, start in another (`SecDownloadrun`) | download-run high, from the caller |
| Login stores read in one method, sent in another (`SecTheftsplit`) | data-theft high |
| Chrome and Discord paths sent to a webhook (`SecStealer`) | data-theft high, exfil high |
| Run key written in another method (`SecPersist`) | persistence high |
| Dialog that sends players to a "fix" .exe (`SecFakeletter`) | fake-letter high |
| Download by name, base64 Telegram bot, bytes loaded (`SecHidden`) | download-run high and exfil high, both marked hidden |
| WriteProcessMemory, CreateRemoteThread (`SecInject`) | injection high |
| A near copy that adds download-and-run (`SecCopyextra` beside `SecCopybase`) | modified-copy warning, download-run high, new in the update |
| Program named `.png`; script that downloads and starts | program-files high |
| Keyed letter text with a lure and an untrusted link | fake-letter medium, high with code that opens letters |
| A resource decrypted, mapped as native code and called by pointer at start (`SecMemload`) | memory-run high, marked hidden (the resource looks encrypted) |
| The same re-uploaded inside a copy of another Mod (`view.TestReuploadWithAddedDLL`) | modified-copy warning naming the original |
| What clean Mods do (`SecBenign`, `SecNoisy`, `SecMembind`) | information |

## The first real samples (2026-12-06)

A Tieba post reported four Workshop re-uploads of other authors' Mods (AI cover art, comments
closed), from two accounts within 80 minutes. Each kept the original's packageId, author and
files and added one DLL, the same file under four names. That DLL, from a
`[StaticConstructorOnStartup]` type, starts a thread that reads an AES-encrypted resource, checks
its SHA-256, maps the plain text (a Windows x64 DLL) into memory with its own PE loader
(`VirtualAlloc`, imports through `LoadLibraryW` / `GetProcAddress`) and calls an export through
`Marshal.GetDelegateForFunctionPointer`. The native DLL was read statically only: it rewrites the
Steam client's UI scripts to show fake Steam Support alerts and chats and to block copying their
links (a support-scam aimed at Steam accounts), reads `loginusers.vdf`, and downloads and starts a
further program with a hidden PowerShell. Analysis, hashes and names are kept locally, not here.

What the scan said: "nothing that combines into a risk" for all four, only "loads DLLs from
files". Nothing it looked for was there: no managed network, no `Process`, no `Assembly.Load`.
What was there: native memory placed and called by pointer, with a cipher in front.
`security.memory-run` (high) is that combination. The pair without the cipher is information:
MonoMod in Harmony 2.3+ (the Harmony Mod's 1.7 build) calls `mprotect` and `calli` on one path,
and a first version that made the pair alone medium flagged Harmony. On the 1,306 Workshop Mods
of the development machine the final rule changes nothing (fp3, local).

The modified-copy check missed them too: it compares DLL by DLL, skips identical files and the
same packageId, and wants the copy's DLL to add capabilities. A re-upload adds a DLL instead, so
the Mod as a whole is compared now (05 §4.3). The per-item known-bad entries match by Workshop ID,
and by the added DLL's SHA-256 alone, which also catches it under another name in another Mod.

What this sample would still pass: the same loader with a home-made cipher (XOR) and no base64
(no `Decrypt` bit); mapping split across more than two calls from the method that calls it; a
loader that writes the program to a file and starts it with a native `CreateProcess`.

## Known-bad list: distribution (implemented)

Specified in 05 §5.7 "Known-bad list" (format, merge with the player's `known-bad.json`) and
17 §5.1 "Known-bad list" (fetching, rollback, the release). In short:

- **Format**: `{"version":1,"published":"…","entries":[{"workshop","sha256","name","reason","source"}]}`
  plus `known-bad.json.sig`, an Ed25519 signature of the exact bytes (base64) by a key whose public
  half is embedded in RimArcho (`internal/knownbad`, `PublicKey`). A list without a valid
  signature is not used; a list older than the one in use is not used (rollback).
- **Channel**: a GitHub release of its own, tag `known-bad` (prerelease, never latest, so the
  self-update check never sees it), with the two files as assets, fetched with the update
  check, at most daily; a failed fetch keeps the list in use. The second way in is the Archo
  Monitor Workshop item, whose `Corpus/` folder carries the same two files (19 §6). Lanzou does
  not carry the list (the maintainer, 2026-12-10). The release scripts are unchanged.
- **Public** (the maintainer, 2026-12-06): the rules are open source, so a secret list would
  protect no one and would need players' Mod lists uploaded to match them. Reasons stay one short
  line, without analysis details.
- **Entries** come only from public reports with a source (the RimWorld Discord's announcements,
  Workshop removals, a player report the maintainer confirmed), never from RimArcho's own rules:
  a rule hit is "can", the list is "did". Player reports (Feedback's "report a suspicious mod", 16 §2.14, §4.5,
  the relay's `/suspect`, read with the queries in `feedback-relay/README.md`) are private leads;
  nothing is listed because of a report alone.
- **What a match does**: `security.known-bad` (error), the launch question, and it blocks pack
  builds unless ignored (05 §5.7).

### Going live (the maintainer)

Nothing here has been done; no key exists yet.

1. **Key pair**, once, on the maintainer's machine:
   `node scripts/knownbad.mjs keygen --out <a path outside the repository>` writes the private
   key (PKCS#8 PEM) and prints only the public key. Keep a backup of the private key offline;
   whoever has it can list any Mod for every player, and losing it means a new key in a new
   release (old releases then keep the last list they verified).
2. **Embed the public key**: set `var PublicKey = "<printed base64>"` in
   `internal/knownbad/knownbad.go`, commit, release. Until a release carries the key, RimArcho
   downloads nothing.
3. **First list**: write `known-bad.json` with `entries` (Workshop ID and/or the DLL's SHA-256, a
   one-line public reason, a source), then
   `node scripts/knownbad.mjs sign --key <private key> known-bad.json` (stamps `published` with
   the current time, rewrites the file, writes `known-bad.json.sig`; refuses a key that is not the
   embedded one) and `node scripts/knownbad.mjs verify known-bad.json`.
4. **Release assets**: `node scripts/knownbad.mjs prepare --out dist/known-bad known-bad.json`
   writes the two assets and prints the commands. First time:
   `gh release create known-bad <json> <sig> --prerelease --latest=false …`; later
   `gh release upload known-bad <json> <sig> --clobber`. Never mark it latest: a client's
   `/releases/latest` would return it and find no RimArcho. Then build and publish Archo Monitor
   with the two files (`monitor/build.ps1 -KnownBad <folder>`, `archo monitor publish`).
5. **Every change**: edit, sign, verify, prepare, upload. Each signing must be later than the
   last (clients refuse an older `published`).

## Left open

- Uploader traits (a new, private, one-item account) as context text: the Workshop details
  RimArcho fetches anonymously do not include the uploader's other items or account age.
- Cross-DLL call paths inside one Mod (download in one DLL, start in another).
- Data flow (that the downloaded path is the one started): the rules use call paths instead.
- Textures inside `Textures/` and sounds inside `Sounds/` are not opened to look for programs:
  opening every file made a first scan nine times slower.
