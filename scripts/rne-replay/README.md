# RNE policy replay

Offline only. The CLI reads local JSON and writes Markdown or JSON to stdout.
It does not contact Steam, D1, a player home or a deployment service. No client
policy is changed. Use a separate release review before enabling any experiment.

From the repository root (PowerShell, Node 22+):

    New-Item -Force -ItemType Directory dist/rne-replay | Out-Null
    node scripts/rne-replay/run.mjs ../todo-board/relay-cache.json 2026-12-29 > dist/rne-replay/pages.md
    node --test --test-reporter=./scripts/quiet-reporter.mjs scripts/rne-replay.test.mjs

Replace the date with the first UTC day of validation. A Relay cache supplies
daily operations only; its undated research totals are not a time series.
For paired probes, obtain a single authorized read-only export (check the D1
read budget first; snapshot.sql reads only daily aggregate counts). Never pass
the per-install table. Keep all exports, lab traces and reports outside git.

    Push-Location feedback-relay
    $sql = (Get-Content ../scripts/rne-replay/snapshot.sql | Where-Object { $_ -notmatch '^--' }) -join ' '
    npx --no-install wrangler d1 execute rimarcho-network-fallback --remote --command $sql --json > ../dist/rne-replay/ops.json
    Pop-Location
    node scripts/rne-replay/run.mjs dist/rne-replay/ops.json 2026-12-29 - json > dist/rne-replay/policies.json

Use complete dates for decisions. For exploratory snapshots, flag the partial
day and repeat after it closes. Freeze thresholds and the split before new
collection: a historical holdout inspected while designing rules is exploratory,
not blind validation. Report counts are not users. Upload failures can bias the
sample. Language is not geography. Do not pool normal and fallback samples.

## What the comparisons mean

- Health checks: four slots in Worker order (TCP, QUIC, TCP+ECH, QUIC+ECH),
  or IPv4/IPv6 in family bins. Compare only two measured legs in one report
  with unchanged protection. Left-first is a reference, not necessarily the
  deployed order. Minimize extra attempts, assuming the same outcomes in
  either order. This cannot estimate latency or replace uploadRoutes, which
  knows which checks succeeded. Skip is missing, not failure.
- Real operations: page role / GitHub action joint result and total-time
  bands. No geography, cache or marginal bins are joined. The 250, 1000,
  3000 and 10000 ms thresholds are exact bucket edges. A completion at or
  beyond the threshold could overlap a speculative request. This is not
  time to first byte, and no alternate win or byte saving is inferred.
  Exposure at internal thresholds returns lower and upper counts. The
  guardrails in model.mjs are screening choices, not significance tests.
  Never infer the 350 ms RSC-first timer from web-only durations.
- Workshop operations and optional read_stats are separate dimensions of
  the same sample. Do not sum them. A missing field is not zero duplication.

## Optional independent lab inputs

    node scripts/rne-replay/run.mjs ops.json 2026-12-29 traces.json md paired.log

traces.json contains train and validation objects. Each has host and bj arrays
of strings such as "run setup=1700 514:rsc:1:true". One independent run per
line: prewarm ms, then first read ms:route:webStarts:success, optionally
followed by :link/page/limit. Exclude artificial faults and unexecuted rows.
The reference is the first 350 ms notes hedge in workshoprsc.go, not the
subsequent adaptive timer. Only count an opportunity if the native winner
was already observed, assuming no timing changes. The utility subtracts one
request-equivalent per 500 ms of possible extra wait on unknown outcomes.
It is not a prediction of success. Keep failures in the denominator.

paired.log is optional and independent: per round one warm and one candidate
entry, e.g. "0 warm setup=1700 514:rsc:1:true:reused/unused/clear workers=1 reuse=1".
Alternate the order, keep the same public item and helper, use isolated homes
with reporting disabled. Never infer an actual candidate run from the model.
Use "-" for the trace file when evaluating paired logs alone. Record the
candidate timer, conditions and revision alongside the logs.

## Network Beta 3: warm notes

Deploy the compatible operations receiver before distributing the beta.
No migration is required. The old records have no arm: never count them as
controls. For a first notes preview without recent winners and a recently
ready, idle RSC session, randomly keep 350 ms on one in five reads; the rest
wait up to 950 ms before racing the web. Failures can still start web early.
No additional request, identifier, or reporting allowance is created.

The notes-policy rows join result, total time band, connection reuse, web
use and rate-limit/cooldown state in one observation. Compare proportions
within the same channel, language and UTC interval, not raw totals. This is
sampled, not paired player data. Cancellations and missing uploads may bias
both arms. Do not promote if the success rate drops or the share taking at
least a second grows materially. Lab logs may include policy=warm350 or
policy=warm950; an explicit empty or mismatched assignment rejects a pair.

## Beta 5 health evaluation

    node scripts/rne-replay/failover.mjs totals ../todo-board/relay-cache.json
    node scripts/rne-replay/failover.mjs passive scripts/rne-replay/synthetic.json
    node scripts/rne-replay/failover.mjs ordered scripts/rne-replay/synthetic.json

Totals give switch upper bounds only (each session starts on the left). They
contain no ordering or measured cooldown benefit. Passive checks the production
two-miss, 120-second health signal for one route per slot, resetting on a new
session/network. The ordered experiment instead models fastest same-round
selection and configurable post-switch cooldown, not the client algorithm.
Only supply complete ordered fixtures with monotonic milliseconds per session,
positive measured times, fail, or skip; never reconstruct timelines from totals.
