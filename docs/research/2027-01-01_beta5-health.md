# Network Beta 5: route health and missing observations

## Design review

Read [Verge's failover](https://github.com/zzzgydi/verge/blob/b94e7431d82dbc862f2045ebd6fceaf9afc8d3bc/apps/verge/src/optimization/failover.rs),
[checks](https://github.com/zzzgydi/verge/blob/b94e7431d82dbc862f2045ebd6fceaf9afc8d3bc/apps/verge/src/optimization/checks.rs)
and [service](https://github.com/zzzgydi/verge/blob/b94e7431d82dbc862f2045ebd6fceaf9afc8d3bc/apps/verge/src/optimization/service.rs).
Verge evaluates multiple targets, resets a streak on a successful probe and
samples a rotating subset of eligible candidates. Its default two failed
rounds and 300-second post-switch cooldown are not measurements of RimArcho.
No source, controller, certificate, packet inspection or new proxy is imported.

RNE observes existing requests only. A first miss expires after 120 seconds.
Two misses within that interval suppress preference for 120 seconds, without
extending on every new miss. Recovery is immediate on success. GitHub automatic
download mirrors retain their soft first-miss penalty across hosts. Ordinary
automatic mirrors are isolated per host. A remembered direct or proxy route
can lose its preference; the explicit proxy, explicit mirror and trusted
metadata policies still decide eligibility. A definitive HTTP answer from
the origin shows connectivity; mirror 429 and 5xx count against that mirror.
Steam service rate limits remain separately enforced. A network generation
change invalidates observations; old requests must not repopulate the new state.
No alternate request is created by the health signal. No study trains production.

## Reporting and rollout

Deploy the updated feedback Worker before the beta client. No schema, key,
weights or quota changes. The existing plan sender, signature, endpoint and
24-hour/30-second/2 MB limits remain. A new report includes selected (bits
0..5 in the signed weight order), absent (1 mainland, 2 other), deadline,
and separate address directory, connection and login legs. Optional certificates
contains only a fixed category per failed manifest, not a hostname or chain.
No raw error strings. A directory miss can be followed by a successful login.
An absent arm is not a failed HTTP request. Time exhaustion is counted only
for an unattempted arm with no known blocking prerequisite. Canceled, throttled
and undelivered rounds may be invisible. Beta 4 reports still enter the old
bins; detailed reasons and assigned-server pairs use only extended reports.
Country groups describe relay egress, not nationality or system language.
Counts of stages, selected groups, regions and pairs are separate marginals.

## Isolated trials, 2027-01-01

Three repetitions each of CDN + Workshop, CDN + Release, and Raw + Beijing
health, in a scratch directory, no login, no production uploads. The harness
forces groups rather than using production weights. The locally replayed
payloads use synthetic build, language and edge context. Timing below is
probe-only, not plan retrieval or reporting.

| Stage | Host | Beijing VPS |
|---|---:|---:|
| CM directory | 6/6 | 2/6 |
| WebSocket / anonymous login | 6/6, 6/6 | 6/6, 6/6 |
| CDN catalog | 6/6 | 6/6 |
| Mainland-class manifest | absent 6 | 0/6 |
| Other-class manifest | 6/6 | absent 6 |
| Other-class prefix | 6/6 | not attempted |
| Workshop page / protocol | 3/3, 3/3 | 0/3, 3/3 |
| GitHub checksum / signed feed | 3/3, 3/3 | 1/3, 3/3 |
| Raw / Beijing HTTPS health | 3/3, 0/3 | 0/3, 3/3 |
| Largest round (time / socket bytes) | 2.65 s / 335072 | 11.97 s / 64887 |

There were **zero** same-round comparisons of both assigned CDN classes.
Beta 4 injected built-in download fallback peers into short lists, so its
other-node successes do not imply that Steam assigned those nodes. Keep
those peers for actual downloads. A two-round follow-up on Beijing diagnosed
certificate verification failures before an HTTP response. Two further
Beijing probes with the final classifier both failed. One reported a hostname
mismatch, the other returned no certificate classification;
both Host controls read the other-class manifest. All 22 structured trials
(18 primary and 4 final) passed local Worker, SQLite and dashboard replay.
The two separate diagnostic runs were not pooled. Do not infer
throttling, filtering, cause or player population rates from this experiment.

## Offline assessment

See scripts/rne-replay/README.md. The local Relay cache had 95 complete
normal TCP/QUIC pairs: 81 both, 9 only TCP, 2 only QUIC, 3 neither. Fallback
had 85 complete pairs: 66 both, 7 only TCP, 2 only QUIC, 10 neither.
These are health endpoints, not Steam downloads. Aggregate counts cannot
determine ordering, cooldown benefits or time saved. The synthetic ordered
fixture exercises the cooldown, expiry and recovery rules, not a speed claim.
