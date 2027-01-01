# RimArcho Steam Connector (RSC) for Windows x64

Use RSC to download public Workshop Mods, repair an installed revision or
keep a separate version. It does not download game branches or owned DLC.
Steam subscriptions, votes and favorites still use the Steam client.

Windows x64 prefers RSC unless you explicitly chose SteamCMD under
**Settings → Accounts and network → Workshop download engine**. This preference
does not turn on network research. Live RSC requests require a supported
release or the development setup below, the **System** proxy setting and your explicit consent to
**Settings → Privacy → Improve network stability**. Where RSC
is missing, in version history and beside the download engine, **Turn on** asks for it.

If you prefer not to share measurements, leave research off. Managed public
downloads can use an installed SteamCMD instead. You can still read cached
history and forget a saved login. You can also select SteamCMD explicitly
with `archo config set workshop.engine steamcmd`. To switch back, use
`archo config set workshop.engine connector`; this does not grant consent.

In a terminal, replace `<id>` with a numeric Workshop ID. Inside `archo tui`,
press `:` and omit `archo`.

    archo subscribe workshop <id> --steamcmd

The flag selects the managed folder rather than a Steam subscription.
RSC can handle public downloads there without SteamCMD or a separate .NET
installation. When enabled with Workshop fetching, the GUI prepares the
verified helper on startup or after opt-in, then opens an anonymous session
without requesting any items. Other surfaces can install on demand. Sources
include GitHub, fallback mirrors, Lanzou and the release delivery service. If installed,
SteamCMD can retry unfinished items. Explicit SteamCMD account jobs and
non-system proxy settings use SteamCMD instead. RSC-only commands such as
history refresh explain what is missing rather than switching engines.

Release builds pin the SHA-256 of the optional GitHub asset in both Go
executables. Developer builds without a pin use SteamCMD. Never take a
replacement executable from a Mod, PATH or an unverified mirror. Keep the
Workshop artifact name, configuration keys and partial-file prefix stable
so existing installations can resume downloads.

## Steam community actions

The parent routes votes and favorites to the signed-in Steam client, not
to the optional download helper. These work with either download engine.
Use the command panel (omit archo) or CLI:

    archo workshop vote ws:8100
    archo workshop vote ws:8100 up
    archo workshop favorites
    archo workshop favorite ws:8100 add
    archo workshop favorite ws:8100 remove

Favorites do not subscribe, download or vote. To give a creator a subscription
from the start, use the regular Steam subscription path with Steam running.

## Check the right copy before repairing

| Installed copy | Check only | Repair and verify |
| --- | --- | --- |
| Steam subscription | `archo workshop verify <id>` | `archo workshop verify <id> --repair` |
| Managed SteamCMD folder | `archo subscribe workshop <id> --verify` | `archo subscribe workshop <id> --repair` |
| Exact copy, including a version backup with a recorded Workshop manifest | `archo workshop verify "#ref"` | `archo workshop verify "#ref" --repair` |

Replace `"#ref"` with the quoted copy reference, including the hash.
A numeric ID in `workshop verify` always targets Steam, even with a managed
duplicate. For a batch, list the IDs or references before the flag and
check each result. Do not combine `--verify` and `--repair`.

**Back up local edits first.** The window's **Verify integrity** queues
repair as well as verification. In the TUI, **Verify files** on a Steam
subscription checks first; press `r` in the report and confirm to repair.
For managed downloads use **Workshop tools**.

Checks use the installed manifest, not extra files or a newer revision.
Quit RimWorld and wait for Steam downloads to finish before repair. Steam
repair requires a current subscription and matching installation records.
It does not unsubscribe or edit Steam's ACF.
Only changed files are staged; matching chunks are reused. Local edits to
those files are overwritten. Other files stay in place. Replacement is atomic
per file, not across the Mod; verify again after any interruption. On Windows,
if another edit arrives during replacement, repair stops and reports the
relative path of the displaced file (`.previous`). Check it before retrying.
If a full re-download
is really needed, the explicit `workshop resubscribe` command remains available.

## Steam handoff

In the editor or Mod library choose **Switch to Steam…** for up to 50 eligible
SteamCMD copies. Keep Steam open for already cached installations. File reuse
(also offered by the author credit prompt on supported configurations) waits as
one line in Background tasks. RimArcho checks and copies the files at once, puts
them in place after you have exited Steam yourself, and subscribes when you open
Steam again with the intended account. RimArcho has to be open at both times; a
missed one is made up at the next. The line can be cancelled, or switched at
once with a new download by Steam. Only confirmed installations can replace
list entries and recycle the corresponding SteamCMD copies.


In the TUI choose **Workshop tools › Check Steam copy** on a managed copy, or preview with
`archo workshop handoff <id>`. Only a Steam-installed copy is eligible.
**Switch to Steam…** or `archo workshop handoff <id> --apply` can subscribe
the current player, switch lists and move the old copy with local edits to
the recycle bin. Steam controls updates and may download files.
The check never treats an RSC manifest as proof of a Steam installation.
Pending replacements resume via the existing Steam credit task in the GUI.

### Prepare a batch before subscribing (Windows x64)

For 1–50 public Workshop IDs with scanned RSC or SteamCMD copies, use the
player CLI. Exit RimWorld and Steam completely first. A populated, idle
Workshop library is required. Keep Steam closed until the last command is waiting.

    archo workshop seed 3005289691 2023513450
    archo workshop seed 3005289691 2023513450 --apply
    archo workshop seed-subscribe 3005289691 2023513450 --apply --wait

The first line previews. The second verifies the latest manifests, copies
files to unused folders, verifies the copies and saves an ACF backup before
adding only installation entries. It does not create subscriptions.

The last line authorizes real subscriptions on the account that signs in.
Open Steam manually within 90 seconds. Only readiness checks retry. If Steam
has already discarded a copy, the batch stops before subscribing. If a
subscription response is lost, check Steam before trying again. Steam can
still update or redownload any item. This leaves original copies and lists
alone. Use the separate handoff above to switch lists after Steam confirms
installation.

### Recover an empty installation list

Exit Steam and RimWorld. In Diagnostics select **Restore Workshop list**
and confirm to verify the recorded revisions in Background tasks. This
rebuilds installation entries, not subscriptions. The CLI also supports a
snapshot-based preview: run `archo folder list`, then
`archo workshop recover src:workshop` with your Workshop label. Add
`--rebuild` to verify without a snapshot and `--apply` to write. The
original ACF is saved locally under `workshop-recovery`; it may contain
account information, so keep it private.

## Workshop history and snapshots

    archo workshop history <id>
    archo workshop history <id> --offset 30
    archo workshop history <id> --refresh
    archo workshop history <id> <id> ... --refresh

For multiple IDs, `--refresh` is required and `--offset` is not allowed.
This builds missing full indexes and updates saved ones incrementally.
Supply up to 100 references. Duplicate IDs run once. Refresh the first page of up to
four saved indexes concurrently, then validate and commit each independently.
Missing indexes, additional pages and rebuilds use the same connection serially.
A lost history session is retried once per item; Steam rejections are not. History uses no player login.

    archo workshop snapshot <id> <manifest>
    archo workshop snapshot <id> <manifest> --backup
    archo workshop snapshot <id> <manifest> --switch
    archo workshop snapshot "#ref" latest --switch
    archo workshop snapshot "#ref" <manifest> --replace
    archo workshop snapshot "#ref" --resume

The last two commands require a direct player CLI invocation, not the
command panel, TUI, agent or MCP. Quote the exact instance ref from the
library. For example, replace `"#ref"` with the selected copy's displayed
ref and `<manifest>` with the exact numeric ID from history, not `latest`.
`--replace` overwrites a managed copy in place, affecting every list that
uses it. For an enabled Steam Workshop copy it instead switches the current
list to an independent copy without overwriting Steam files. Check the
resulting copy's ref before resuming updates. `--resume` clears that managed
copy's update pause without downloading or changing the global setting.
Omit the manifest only for `--resume`. Neither action is implied by `--switch`.

Use an exact instance ref (#...) for an ambiguous item or version backup.
History includes change notes when Steam supplies them; an entry is not a
guarantee that its content is still available. No fixed retention is assumed.
Choose one flag at most. `--backup` imports a verified copy into the backup
library. `--switch` requires an enabled copy and also changes that entry in
the active plan, not files in Steam. If switching is blocked after import,
check the backup library before downloading again. Both reuse matching
chunks from the selected copy. Only the plain snapshot command leaves an
export in the cache. Verification and repair stop if the installed manifest
is unknown or unavailable; they never upgrade to the latest as a fallback.

History reads 30 Steam changes per page and returns the next offset. The
page cache lasts 15 minutes. In full details, **Search all versions** uses a
saved index (up to 3,000 changes and 128 MiB per item). Indexes become stale
after 15 minutes, but a normal read can still show saved history offline.
Check the timestamp. `--refresh` requires live access and Workshop fetching
enabled. Compare with the active or previous revision to see totals, up to
1,000 changed paths and estimated bytes before compression.

Snapshots search live history until the manifest is found or Steam runs out of pages;
there is no 200-entry cutoff. A latest switch resolves the current Steam
manifest online and keeps the old backup. It does not resume Steam auto-updates.
Not all changes have a manifest. Snapshot requests check the ID against
Steam again, never fall
back to the newest version and never change the installed copy. The plain command exports
a separate folder under `cache/workshop-snapshots`. Copy it elsewhere
before clearing the cache if you want to keep it.

## Player-only account operations (experimental, Windows)

    archo workshop account-download <id>
    archo workshop collection create "My collection" <item>
    archo workshop collection add <collection> <item>
    archo workshop collection remove <collection> <item>

Approve only an operation you initiated. Closing the dialog cancels it.
By default, scan a Steam Guard QR code for each action. On a trusted PC you
can opt in before scanning: after successful sign-in the helper saves the
account name and refresh token together under accounts/rsc-login-v1.dpapi
using Windows current-user DPAPI. Other programs running as that Windows
user can decrypt it. The helper still asks before each action and logs off
at the end. Anonymous transfers never use this login.

Use **Forget login** in the approval dialog (cancels the action) or run
`archo workshop forget-login` offline, including if the login expires.
This deletes the local copy, not a running session or Steam's other devices.
The helper never requests a password.

Account downloads require Steam access and go to a separate
snapshot folder. They do not subscribe or replace installed files. A new
collection is private; only the owner may change one item at a time.
Titles must be 1–100 UTF-8 bytes after trimming, without control characters.
Creation and adding the first item are separate steps. If only creation
succeeded, check the returned collection link and add the missing item
instead of creating a duplicate. Changes do not edit lists or subscriptions.
Remote write behavior still needs a consenting test account.

## Build and verify

Use the .NET 10 SDK and PowerShell 7. The Go parent needs no .NET installation.

    dotnet restore connector/Workshop.csproj --locked-mode
    dotnet publish connector/Workshop.csproj -c Release --no-restore -o dist/connector-build
    dist/connector-build/RimArcho.Workshop.exe --self-test
    dist/connector-build/RimArcho.Workshop.exe --licenses

To relink SteamKit2, replace the package reference with a project reference,
refresh the lock with dotnet restore --force-evaluate and run the release
build from this source to pin the rebuilt helper. No account secrets are
part of the build. See notices/ for terms and upstream sources.

## Steam & Workshop transfer diagnostics

An anonymous Workshop read can reconnect once if Steam disconnects before the initial connection is established. Both attempts share the original deadline. Login failures and account actions are not replayed.

Within a session RSC scores Steam-assigned HTTPS nodes using header latency, body throughput and outstanding work. The pool shares observations across jobs, not accounts. It backs off on failures and respects rate limits. An idle read can be cancelled and retried after the old request drains; bytes are still checked against Steam's manifest.

A download job can emit a final local `steam-metrics` event before `batch-end` or exit. Login excludes time spent awaiting approval. Metadata, manifest and first chunk are adjacent milestones; a missing measurement is -1, not a zero-duration success. Verification counts the union of overlapping final file checks, so it can overlap downloads. Do not sum these times to reconstruct total duration. The Go client only sends bucketed values under the existing research preference. Older helpers and older reports continue to work without this event.

## Protocol and limitations

For already installed items in the configured SteamCMD root, run
`archo subscribe workshop 123 456 --verify` to compare expected paths,
lengths and chunk hashes with recorded installed manifests. The preview reports
uncompressed missing bytes, not traffic and not compressed CDN payload sizes.
It does not check for extra files, count partial downloads, or install Mods.
`--repair` restores differing files at the recorded revision, overwriting
local edits, then verifies again. Use `--repair --dry-run` for the preview.
The optional pinned helper may be installed on first use.

For public details, translations and change notes, RSC gets a 350 ms head
start. The last four wins per role in the same session within two minutes
adjust this to 75–950 ms, or 1.8 seconds after two consecutive native wins.
Public read batches start at least 250 ms apart on the shared helper. Explicit
Steam limits (25 or 84) pause the affected anonymous login or read path for a
minute. Fresh session failures back off from 2 to 60 seconds. Public reads
can wait out the first two local pauses inside the existing deadline while
the page can still win. A real Steam throttle never schedules a new login. These are client
policies, not advertised Steam quotas. A miss starts the web leg immediately. The first
complete result wins. When the web wins, a public read already on the pipe
gets up to 15 seconds on first login or 3 seconds on a warm connection to
finish in the background. Only a complete receipt allows reuse. The latest
notes preview overlaps Steam metadata and the first history page, but
emits nothing until item validation succeeds. It shares 18 seconds across both routes, including one reconnect
if the pipe dies before the first event. Cached text can remain visible
while revalidating.

For anonymous history, details and staged downloads (including updates), the
window reuses a helper until exit, cancellation, failure or five minutes idle.
This is in-memory only: separate CLI invocations do not share a connection.
The anonymous session can reuse validated manifests (8 MiB budget, up to
64 entries) and verified chunks across Mods (32 MiB, up to 16,384 entries).
These are cache budgets, not process memory limits. Each job still checks
item access. Account jobs do not use these caches.

Warm JSON lines use warm=true, per-item end receipts for history and one
batch-end per request. Only one batch owns the pipe at a time. Downloads
use a fresh empty .archo-tmp- directory selected by the parent. The idle
helper never accepts account, collection, verification or snapshot commands.

Otherwise, normally one line of JSON on stdin. Anonymous batch verification and repair
can share a process, Steam login, depot setup and CDN client for up to 25
sequential requests. Each item uses its own staging directory, manifest,
guards and end receipt. There is no account session pooling.
Public operations: details, verify, download,
history, compare and snapshot. Player operations: account-download, collection-create,
collection-add and collection-remove. Only those four open Steam Guard.
History, snapshot and account-download take a single ID. Snapshot also
requires a manifest. Collection creation takes a title and one item, edits
take the collection and one item. Item lists contain 1–25 unique
positive integers. JSON lines out: login, details, manifest, progress,
complete or failed. History emits revision rows and a final history receipt;
collection writes emit created (new private collection only), then changed
or unchanged. Only download into a fresh private staging directory.
A zero exit is not an item receipt. Only complete permits import after
file and chunk SHA-1 checks against Steam's manifest and a Mod layout check.
The parent sets reuse=true for downloads. Only when running in its private
.archo-tmp-* staging directory does the helper consult an installed copy of
that same item. Each matching path/offset is read only and checked against
the new manifest chunk digest. Missing, changed, linked and unreadable data
fall back to the CDN. No hard links or in-place edits. The final file digest
is still mandatory. Items with reused bytes skip network performance bins.
An interrupted helper cannot cause a partial file to be promoted.
With reuse enabled, writes go to a sibling .rswc-<id>-<guid>.partial tree.
A retry reads the two most recent interrupted trees for that item, after
checking the installed copy. Earlier trees are pruned on retry. Only a
complete, verified directory moves to staging, then old partials are removed.
Abandoned downloads occupy disk until retried; with the Connector idle,
these private partial directories can be deleted to reclaim space.

The next eligible manifest is requested while processing the current item.
Only one is prefetched. Failure falls back to a foreground request. The
manifest event reports prefetched and foreground wait time; speculative
connections and retries do not count toward the current item. Prefetch
does not spend chunk permits. Two download lanes share a single adaptive
window. One manifest turn at a time preserves the prefetch order. Completion,
progress, connection timings and retries are tracked independently by item.
Verify-only operations still use one lane.
Use the HTTPS servers advertised by Steam, retaining their virtual hosts.
If eligible nodes exist but all are HTTP-only, try the same two fixed Steam
HTTPS caches as the bootstrap. Never invent a TLS endpoint on an HTTP-only
node, or use this fallback for an empty or app-ineligible directory.
A TLS authentication failure retires that endpoint for the batch. Never
downgrade a failed TLS request. Separately, an opted-in Network Beta download
may source encrypted blocks of anonymous public items from fixed, Steam-assigned
HTTP caches. Only the anonymous CDN delivery query and chunk path are sent.
Check against the HTTPS manifest before reuse or staging, then check the file.
Errors use the normal HTTPS pool. No account, game, DLC or manifest requests
are permitted on this transport.
Downloads share up to 24 concurrent chunk slots across all files (16 when
a chunk exceeds 1 MiB). Every 64 chunks the window halves on four retries
or eight writes taking at least 80 ms, never below four; a clean window
recovers two slots at a time. Within one manifest, identical chunks are verified
once and reused in memory with a 32 MiB payload budget. Progress and rate
count installed bytes, not wire traffic. Every file is still re-read and
verified. Zero-length,
zero-chunk files alone may use Steam's all-zero hash sentinel. The helper
stores only the public Steam CM directory alongside itself for up to two
hours of reuse. A failed connection invalidates the list. Cold discovery on a shared anonymous Workshop preview or prewarm has a single
two-second budget before trying SteamKit's default endpoints. Account, download
and standalone jobs keep two bounded attempts. A fallback list is never saved
as a successful lookup. The cached flag and cumulative directoryMs, connectedMs
and ms fields on login/ready are local diagnostics, not remote identifiers.
Source checks ask the cached helper for up to 25 IDs, then use the existing
Web API for missing results. Source checks never write Steam's ACF. Only explicit offline recovery and seeding may change installation records.

The relay stores op:steam:connector:network:* aggregate bands under the
existing optional operation sample budget. Login is shared batch time,
connect measures the first fresh CDN connection through TLS (no value on reuse),
first means first verified chunk, total is per item from manifest request,
and gap reflects sampled progress. Repeated is the size of requested retry
chunks, not bytes confirmed on the wire. Switches count switches on retry.
Failures before any item completes can yield a single batch failure sample.
SteamCMD run bins are a different unit; never combine their denominators.
No new D1 migration. Deploy the updated collector before a public test.

## Player VM smoke test

Copy the published helper and scripts/vm/workshop-smoke.ps1 into the
Player guest. Supply the SHA-256 from the host release build, not one
computed after copying. Use an ordinary player session, not an elevated
shell. Without -Item only the offline checks run.

    .\workshop-smoke.ps1 -Helper .\RimArcho.Workshop-win-x64.exe -Sha256 $buildDigest -Item $publicRimWorldItem

Use a small public RimWorld item. This checks anonymous metadata and
download separately, requires matching manifest IDs, a complete receipt,
a nonempty About.xml and matching byte totals. It removes the temporary
copy and reports counts only. It does not exercise the Go installer or
SteamCMD fallback; test those separately before rollout.


## Local development on Windows x64

With the .NET 10 SDK installed, run `go run ./cmd/archo gui` from the repository
root. The same proxy and research choices apply. The first live RSC operation
restores locked packages, publishes the local project and runs its self-test.
The first restore may need NuGet access. Browsing the library alone does not
start a build. Subsequent operations reuse a SHA-256-checked executable under
`cache/workshop-connector-dev` until the build inputs change. This local
checksum detects corruption; it is not a publisher signature. Only run from
a trusted checkout. Standalone builds and memprobe never use this path;
release builds still require their embedded digest.

### Standalone RimWorld download (Windows x64)

Run the connector directly, outside Steam libraries, with a new absolute destination:

```powershell
.\RimArcho.Workshop.exe --game-install "C:\Games\RimWorld-RSC"
.\RimArcho.Workshop.exe --game-repair "C:\Games\RimWorld-RSC"
```

Scan with the account that owns the game. Direct helper commands use one-time sign-in. The desktop guide and Game Config
use the same in-window Steam approval and optional per-Windows-user DPAPI login
as Workshop operations. Each download needs approval, even for a saved login.
The local game-chunks-v1.json index is a hint, not authority: changed paths and
offsets are allowed, but every candidate block must match the target manifest.
Use `--game-branches` to read Steam's public catalog without signing in.
The Windows guide and Game config offer current, unstable and numbered branches.
With RSC selected and network research enabled, the normal helper also accepts
`--game-install <new-folder> version-1.6 [previous-RSC-folder]`. Only directly
entitled DLC with a manifest for that branch are included. A missing older DLC
never falls back to public files. Repair accepts the same branch argument.
Matching chunks at the same file offset are checked before reuse. Major releases
may share little data. Each version needs a full folder on disk.
After interruption repeat the install command with the same folder. Keep the hidden
state directory `.rimarcho` and its partial files. RSC rechecks ownership, manifests
and existing data before reuse. Temporary disconnects get up to four retries.
Use repair for a completed RSC copy; it replaces damaged files from verified chunks,
not Mods or unrelated files. Changed manifests require a separate new folder.
The GUI registers a new Game config only after success. Switch back by selecting the old config. Neither operation registers a game with Steam.

### Developer-only RimWorld depot check (Windows x64)

Build separately with `dotnet publish connector -c Release -p:GameProbe=true -o dist/gameprobe`.
Run `RimArcho.Workshop.exe --game-fixtures` offline. Only with the owner's approval in the
test VM, run `--game-probe` interactively for one QR session. No saved login, game launch,
installation, subscriptions or output files. The probe enumerates accessible public
branch metadata but requests manifests **only for public**, using Steam authorization.
It checks one single-chunk base file in memory (at most 1 MiB). This is not a license
oracle: unsupported package types or incomplete metadata are not proof of non-ownership.

Player-Test observation: 22 branch names, 6 Windows manifests (995,700,928 declared bytes),
one 6-byte file verified. RegionRestrictionExpired was set on a directly owned license;
Expired is a separate flag. Three DLC-labelled depots lacked direct entitlement and were
not requested. The same Steam process remained responsive; simultaneous gameplay,
old branches and borrowed licenses were not tested. The separate VM install test
compared all 2,888 files with SteamCMD on build 27448281. The developer-only
`--game-test-drop <folder>` simulates a lost connection after 64 MiB.
Normal builds reject all three developer switches. Do not publish the probe as the Workshop component.

### Public Workshop reads

With an installed, verified connector, RimArcho shares the anonymous Steam
session for public item descriptions (25 per batch) and the latest 30 change
notes. Only missing or legacy detail rows need the public Web API. Localized
descriptions first request the matching Steam revision, then fall back to the web.
No account, helper installation, or subscription is requested when browsing.
