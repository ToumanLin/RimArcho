# RimArcho Steam Workshop Connector (Windows x64 preview)

Choose **Settings → Accounts and network → Workshop download engine** or
`archo config set workshop.engine connector`. Reset with `steamcmd`.
The SteamCMD prerequisite stays in place for fallback. Explicit account
jobs and non-system proxy settings use the original backend. This component
does not read a Steam account, authenticate a player or launch a game.

Release builds pin the SHA-256 of the optional GitHub asset in both Go
executables. Developer builds without a pin use SteamCMD. Never take a
replacement executable from a Mod, PATH or an unverified mirror.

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

## Protocol and limitations

For already installed items in the configured SteamCMD root, run
`archo subscribe workshop 123 456 --verify` to compare expected paths,
lengths and chunk hashes with current public manifests. The preview reports
uncompressed missing bytes, not traffic and not compressed CDN payload sizes.
It does not check for extra files, count partial downloads, or install Mods.
`--repair` replaces mismatching items with the latest public version, including
local edits, then verifies again. Use `--repair --dry-run` for the preview.
The optional pinned helper may be installed on first use.

One line of JSON on stdin: op = details, verify or download; items = 1–25 unique
positive integers. JSON lines out: login, details, manifest, progress,
complete or failed. Only download into a fresh private staging directory.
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
Prefer advertised HTTPS servers. For Steam-assigned CDN names without
advertised TLS, try the same DNS name on 443 with normal certificate checks.
A TLS authentication failure retires that endpoint for the batch. Never
retry over plain HTTP.
Downloads share up to 24 concurrent chunk slots across all files (16 when
a chunk exceeds 1 MiB). Every 64 chunks the window halves on four retries
or eight writes taking at least 80 ms, never below four; a clean window
recovers two slots at a time. Within one manifest, identical chunks are verified
once and reused in memory with a 32 MiB payload budget. Progress and rate
count installed bytes, not wire traffic. Every file is still re-read and
verified. Zero-length,
zero-chunk files alone may use Steam's all-zero hash sentinel. The helper
stores only the public Steam CM directory alongside itself for up to two
hours of reuse. A failed connection invalidates the list. Cold discovery
allows two bounded requests before trying SteamKit's default endpoints.
The optional cached and directoryMs login fields are local timings only.
Source checks ask the cached helper for up to 25 IDs, then use the existing
Web API for missing results. Do not overwrite Steam's ACF files.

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
