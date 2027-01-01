# Steam anonymous CDN blocks — Network Beta 5, 2027-01-01

Follows [the protocol control](2027-01-01_beta5-cdn.md). No production rollout.

## Trust boundaries

A server issuing HTTP 403 for a bare block is not evidence of a network
block. In Beijing all three anonymous Bootstrap experiments without a delivery
query fell back to HTTPS. Steam's [directory service](https://github.com/SteamDatabase/Protobufs/blob/master/steam/steammessages_contentsystem.steamclient.proto)
provides GetCDNAuthToken for a host, app and depot. The query authorizes
delivery, **not** file contents. The response alone does not establish
the scope or replay restrictions of a query. Keep it in memory only.
A network observer can see and potentially reuse it during its lifetime.
Neither HTTP nor encrypted SteamPipe payloads provide origin authentication.

- Only a Steam-assigned, allowlisted HTTP endpoint with matching virtual
  host can receive the anonymous query. No redirect, cookie, account session,
  manifest code, game, DLC or proxy. Beta installation and anonymous public
  Workshop download only. No changes to active study or to server schemas.
- Metadata, manifest identifiers and depot keys still come through Steam's
  normal secure path. RSC checks the manifest identity, SHA-1 of unpacked
  chunks and final files against that HTTPS manifest. This binds bytes to
  Steam's content, not to a separately authenticated Mod author. It does
  not establish that a Mod is safe. Bootstrap additionally requires the
  expected release SHA-256. Wrong data is not committed. Failed cache
  reads go to HTTPS; an unavailable secure manifest is never fetched via HTTP.
- Each RSC lane waits for a transfer slot before starting its deadline.
  In the initial build 54, 34, 33 of 54 chunks came from domestic caches.
  After moving the deadline, two sets of three runs each delivered all 54.
  The Go bootstrap uses a single assigned cache with a per-package circuit
  breaker. In an earlier run 25 chunks arrived locally, then two requests
  timed out and HTTPS finished the file. All accepted outputs matched.

## Measurement

One disposable working directory per cold download of our own unlisted
Beta 4 RSC payload for app 294100, item 3864369932, no subscription,
no installation or execution. 54,734,519 bytes. All final outputs checked
against c6d1c058a015d1e988e3b4ea6370fbea2efb4102355c40f40d3d7fd9ebc7c0b9.
Anonymous sessions. Alternating HTTPS/cache, cache/HTTPS, HTTPS/cache.
Go overlay toggled only the permit for the final comparison. RSC bench copy
allowed only this unlisted fixture and expected EXE instead of About.xml,
and counted local blocks. These fixture exceptions are not shipped.
Host: Windows for Bootstrap/RSC, WSL for SteamCMD. Beijing: Linux x64.
Times include session setup, not installing tools or compiling. Not simultaneous
head-to-head measurements. The standalone helper is not the GUI warm-session
path. No telemetry sent.

| seconds | HTTPS only | candidate | local chunks |
|---|---|---|---|
| Host RSC | 4.000 / 3.886 / 3.612 | 4.050 / 3.564 / 3.498 | 0/162 |
| Host Bootstrap | 1.416 / 3.514 / 2.602 | 1.295 / 1.345 / 3.421 | 0/162 |
| Beijing RSC | 14.638 / 22.448 / 19.345 | 10.533 / 7.933 / 14.335 | 162/162 |
| Beijing Bootstrap | 41.921 / 32.875 / 33.030 | 5.452 / 7.530 / 7.166 | 162/162 |

Host had no eligible domestic cache. Its differences reflect noise, not
a cache speedup. Beijing results are one data-centre network and one file,
not a prediction for home networks or a guaranteed improvement.


SteamCMD, anonymous Linux control with a separate force_install_dir and
validate per run: Host WSL 25 / 13 / 14 s; Beijing 34 / 31 / 11 s.
Beijing logged all three assigned CDN names on port 80. For the slow
Beijing tool install, staged a verified official runtime archive from the
Host updater cache after a setup timeout. No payload seed. SteamCMD timings
are whole seconds, include login and shutdown, exclude tool updates and
were measured separately from the A/B. No inference about sustained speed.
