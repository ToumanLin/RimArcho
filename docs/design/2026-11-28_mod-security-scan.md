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
(not committed). Final pass: 1 high, 3 medium.

| Pass | High | What I changed after it |
| --- | --- | --- |
| 1 | 27 | Full call closure through compiler closure classes joined every lambda of a class; `.dll.old` backups read as disguised programs; the game's own `Assembly-CSharp.dll` copies in build folders |
| 2 | 7 | Closure classes no longer special (only state machines and the Mod's own windows and letters); `Assembly.Load(name)` is not loading bytes; embedded DLLs are scanned instead of flagged |
| 3 | 6 | `System.Net.WebUtility` and other parsers are not the network; a download must write a file or load bytes; trusted hosts for letters |
| 4 | 3 | Reach of three calls cut to two; game restarts are not starting a program; a letter's lure words only from its own text |
| 5 | 1 | "link to a program" matched `.com` hosts |

The one high left is a Mod whose names are whitespace characters (an obfuscator) and which uses
the network: by the rule's purpose, code that cannot be read and talks to the network. The
mediums: Dotfuscator's marker; a Mod that runs PowerShell to copy an image to the clipboard and
whose dialog button starts a program; a Mod that talks to a numeric address.

## Known-bad list: distribution (not implemented)

RimArcho matches a local `known-bad.json` in the data directory (Workshop IDs and SHA-256s, each
with a reason and a source). The design for shipping it:

- **Format**: `{"version":1,"published":"…","entries":[{"workshop","sha256","name","reason","source"}]}`
  plus `known-bad.json.sig`, an Ed25519 signature of the exact bytes by a key whose public half
  is embedded in RimArcho. A list without a valid signature is not used; a list older than the
  one in use is not used (rollback).
- **Channel**: the same sources as the self-update check (17 §5.1): a GitHub release asset
  `known-bad.json` and its signature, mirrored in the Lanzou folder. Checked with the update
  check, at most daily; a failed check keeps the list in use.
- **Entries** come only from public reports with a source (the RimWorld Discord's announcements,
  Workshop removals), never from RimArcho's own rules: a rule hit is "can", the list is "did".
- **What a match does**: `security.known-bad` (error), the launch question, and it blocks pack
  builds (05 §5.7).

## Left open

- Signed list distribution (above).
- Uploader traits (a new, private, one-item account) as context text: the Workshop details
  RimArcho fetches anonymously do not include the uploader's other items or account age.
- Cross-DLL call paths inside one Mod (download in one DLL, start in another).
- Data flow (that the downloaded path is the one started): the rules use call paths instead.
- Textures inside `Textures/` and sounds inside `Sounds/` are not opened to look for programs:
  opening every file made a first scan nine times slower.
