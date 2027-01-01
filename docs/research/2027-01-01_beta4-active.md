# Network Beta 4: idle paired controls

These observations are controls, not user activity or a route selector. Keep op:active:
separate from real operations and weekly service tests. Count a round once. Compare
only attempted legs of the same round; na means missing, including unavailable nodes.
A language group is not a location. Reporting requires reaching the relay; no report
does not mean success. No installation IDs, raw addresses, URLs or free text.

## Operation

Deploy the feedback Worker first. Existing transport_research_day suffices. GET
/transport-research/active/v1/plan on feedback.zixianz.com returns {} for built-in
weights 2/5/5/2/3/2. ACTIVE_STUDY=off stops new rounds with 204 and rejects uploads.
A missing route, unreachable plan or invalid signature skips the round. On the
publisher's Windows machine, use e.g.:

    go run ./scripts/signfeed study-plan 1 2 5 5 2 3 2

Put the resulting public envelope in ACTIVE_STUDY_PLAN. Arguments: revision,
CM, Steam CDN, Release vs signed source, Raw, Workshop, Beijing. Use increasing
revisions for analysis. Signatures use a separate domain and expire after 14 days;
an earlier valid envelope may be served until expiry. All zero pauses. No commands,
targets, frequencies or quotas come from a plan. Sampling without replacement,
up to two groups sharing one CM connection. No Steam credentials or subscriptions.

Beta + research + automatic checks, direct only, at most once per rolling 24 hours.
The client reserves the slot before contacting the service, even on cancellation.
25 seconds for plan and checks, 30 seconds overall. Two million socket bytes including
TLS, plan and report, excluding DNS, retransmissions and packet headers. Upload only
while eligible; no queue. Independent of the normal weekly connectivity draw.
Server admits up to 500 rounds per UTC day; day and pair bins are separate margins.

## Isolated trials

Two repetitions of each: CM + Release, CDN + Workshop, Raw + Beijing.
Fixed groups, no live plan or upload. Final trial results:

| Probe | Host | Beijing VPS |
|---|---:|---:|
| Anonymous CM including directory | 4/4 | 4/4 |
| Release checksum / signed feed | 2/2, 2/2 | 1/2, 2/2 |
| Workshop page / anonymous details after CM | 2/2, 2/2 | 0/2, 2/2 |
| Mainland provider manifest / other manifest | absent, 2/2 | 0/2, 2/2 |
| Other CDN prefix | 2/2 | 2/2 |
| Raw / Beijing hostname health | 2/2, 0/2 | 2/2, 2/2 |
| Largest round time / socket bytes | 2848 ms / 325305 | 9469 ms / 98745 |

The Beijing hostname health control uses normal HTTPS, not the separate IP-pinned ingress.
A previous Beijing run had two failed CM connections out of four. Do not infer a cause
from these small samples. Neither side completed a mainland-provider prefix; no paired
throughput comparison is possible. Prefix success means 64 KiB read, not package integrity.
The signed feed and GitHub checksum test different prerequisites, not interchangeable files.
The Workshop protocol check uses Go's anonymous Steam client, not full helper startup.
Replayed all 12 rounds into the local Worker with synthetic language and build, SQLite
and Relay. No production writes or real signing.
