# Network Beta 4: public asset recovery (2026-12-31)

Transport-only A/B, not a client release, player sample or a mirror benchmark.
Windows Host and Beijing Linux VPS each downloaded the same public resources,
direct HTTPS, no session, no telemetry, no disk hits. Two independent network
pools per comparison. Neither site relayed traffic for the other.

- GitHub release v1.3.4-network.3 Windows ZIP, 84,092,103 bytes,
  SHA-256 48fae4759e72548df075dff255c16676c08c54dea72fda0417220cb369434c2a.
  Follow the release link using the beta TCP pool (4 s dial / 30 s headers).
  Candidate caps each eligible first header wait at 12 s. No signed fallback
  here, to avoid attributing a different server's success to GitHub.
- README.md (12,956 decoded bytes) and docs/assets/release-post/en/01-home.png
  (1,489,231 bytes) from raw.githubusercontent.com, ToumanLin/RimArcho commit
  a8114a612f270d17a2f17832f3c966270c65660b. Compare SHA-256 against git blobs.
  No rendering, decoding, clone, POST or real Mod access. GitGud archive path
  tested synthetically, not a claim of reachability.
- Six pairs each: alternate healthy and cut. Healthy reads use one ordinary
  pool vs one with AssetTransport. Cut returns unexpected EOF after half the
  bytes (compressed README: 4096 decoded bytes); only the first response is
  cut. This is deliberately *not* packet loss. Count complete matching bytes
  only, before any outer retry. For small resources baseline went first in
  healthy rounds, candidate first in cut rounds. For ZIPs reverse order every
  second pair of rounds. No statistical speed claims.
- Same request and same validator for a single byte range; compressed README
  instead repeats the GET and checks the decoded prefix. No mixing after a
  generation change. Later refinement reused the read timer and bounded the
  recovery leg too; timing samples below precede that refinement.

## Individual elapsed times in ms

Each cell is three chronological runs. F = failed before body, C = injected
cut not recovered. Failure times are not download times.

| Site / object | Healthy, old | Healthy, candidate | Cut, old | Cut, candidate |
|---|---|---|---|---|
| Host README | 62/2/22 | 16/3/7 | C/C/C | 7/6/7 |
| Host PNG | 32/26/24 | 37/23/34 | C/C/C | 56/31/32 |
| Host ZIP | 1499/1458/1292 | 1558/1199/1239 | C/C/C | 1280/1356/1130 |
| Beijing README | 667/214/214 | 637/208/208 | C/C/C | 417/417/417 |
| Beijing PNG | 1311/266/266 | 1274/260/260 | C/C/C | 501/469/468 |
| Beijing ZIP | F4006/F30254/F20408 | F4003/13871/F4633 | F4000/F30001/F4003 | F4007/8834/F12005 |

The Beijing ZIP comparison has **no complete healthy pair**. Ten of the
twelve attempts failed on the first GitHub hop, before the CDN; the one
injected interruption reached by the candidate resumed at byte 42,046,051
and finished with a matching hash. A follow-up isolating the CDN by obtaining
a fresh redirect locally could not obtain one in four tries in Beijing;
Host recovered all three such cuts in 1236/1230/1250 ms. No signed URLs saved.
An earlier pilot using the generic pool, not the beta TCP settings, was
stopped after a 90 s first-hop failure; excluded from the comparison.

Retain signed alternate delivery. The direct route alone is not reliable in
this sample. The benefit is finishing interrupted transfers, not guaranteed
faster healthy transfers (Host PNG was slower). The six-slot HTTP/1 idle pool
and network generation reset are checked separately on loopback; public
HTTP/2 timings cannot establish a socket-count benefit.
