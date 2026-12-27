# Network Beta 0 — 1.3.3 rollout

Beta 0 establishes the baseline for RNE and RSC. It changes neither the network routes nor the download engine. It does not deliver executable experiments separately, enroll players by default, or contact another site to generate a control sample.

## Rollout and rollback

1. Deploy the compatible Worker **before** distributing 1.3.3. No D1 migration: the existing operations v1 endpoint accepts old rows and the optional build, role, connection, delivery and elapsed fields. Keep it deployed if the client rolls back. Test old and new payloads with the local SQLite test; monitor 400, 429 and D1 writes separately. The prior validator rejects new fields.
2. Publish 1.3.3 as a normal stable release after the usual release checks, including VM rehearsal. In Settings → Accounts and network → Privacy the player enables Improve network stability, then independently enables Try Network Beta. Research alone never enrolls. Setup guide, Settings or CLI; agents cannot join for players. Earlier manual-only consent is not carried over. With automatic checks on, the desktop GUI quietly downloads a verified release and installs at normal exit; open again to use it. No forced restart. CLI/TUI and ordinary installs remain manual. An unfinished download, busy task, running game, second instance, changed installation or invalid checksum defers installation. No player-picked file or mirror is trusted for this job.
3. For the next patch, publish a complete GitHub **prerelease** such as v1.3.4-network.1, incrementing the numeric suffix on every build. Never mark it latest. Keep v1.3.3 as the latest stable and in the 30-release listing; the updater requires both builds with platform archives and SHA-256 files. Follow the normal platform packaging, version stamp, helper pin and checksum rules. No preview on the Monitor or stable Workshop items or Lanzou. Windows x64 previews can also use the [dedicated Unlisted Beta items and signed Worker fallback](2026-12-26_unlisted-delivery.md); its rollback base must be live and match the previous stable patch. Do not ship irreversible data, save, settings or helper changes in a preview; rehearse both directions on a disposable home first.
4. To leave, turn off Beta or research. Leave automatic checks on until the GUI restores the verified stable release at a ready exit. Manual Check for updates is still available. Turning automatic checks off pauses both paths of automatic installation. A newer stable wins normally. The only downward exception is the preceding patch of a network build (1.3.4-network.1 → 1.3.3), from a checked stable release, not a user-selected ZIP. Keep the stable assets available. A package-managed install follows its normal manual instructions. Re-enabling research alone does not rejoin.
5. Stop testing on integrity errors, data loss or duplicate writes. Withdraw the affected prerelease and retain the stable base; withdrawing alone does not replace installed programs or revoke an already verified archive held in a running session. Tell players to leave as above or publish a corrected newer stable. Never reuse a tag. There is no remote kill switch in Beta 0.

## Reading the baseline

Operation rows require research consent, automatic checks and a release build. Group by the **running build**, not the switch selection. The operation payload has no URL, account, install ID, Mod ID, IP or free text. Language groups are not countries. This does not change the separate connection study or usage count.

Common requests compete at 1 in 5; final outcomes, connector groups and GitGud reachability have priority. At most two per source lane (separate request and completion lanes), six total per UTC day with a shared 60-second interval. No durable payload queue. Even a completed operation may be missing. Server cap: 2,000 admitted operations per day; dimensions cost additional writes. Use op:accepted for volume, never sum across dimensions. Missing old fields are not failures.

- Steam: one completion candidate per download group. When a usable connector timing exists, one eligible item is sampled uniformly; local chunk reuse is excluded from throughput. The delivery bucket is sampled item result / final group outcome / whole group elapsed band. Example: chunks/fallback/lt60s means the sampled item hit a chunk error but SteamCMD completed the group. Do not count it as a failed download. Mixed means both providers succeeded on different items. With no sampled timing the completion uses operation delivery and the provider role instead.
- Session fresh/reused on connector refers to a new/existing helper, not proof a socket stayed connected. For HTTP it means the actual connection trace. Stage rows are marginal distributions, not linked traces. First is time to first verified chunk. No node identity or physical location can be inferred.
- GitHub release delivery ends at checksum-verified archive acquisition, not application restart; Lanzou recovery is not GitHub success. Site/browser/GitGud delivery includes local installation; an external hand-off is not an installed file. Cancellation, local failure and partial delivery are distinct.

Bound day ranges to control D1 reads. For one build and language group, run the following and compare **like-for-like** against the same query with stable build 1.3.3. Use other for the second language group.

```sql
SELECT kind, bucket, SUM(n) AS samples
FROM transport_research_day
WHERE day BETWEEN date('now','-6 days') AND date('now') AND (
  kind = 'op:steam:connector:network:build:1.3.4-network.1:zh-Hans:delivery'
  OR kind GLOB 'op:steam:delivery:network:build:1.3.4-network.1:zh-Hans:role:*'
  OR kind GLOB 'op:steam:connector:network:build:1.3.4-network.1:zh-Hans:session:*'
)
GROUP BY kind, bucket ORDER BY kind, bucket;
```

Use the same role query for loverslab, gitgud or github delivery. Compare elapsed bands and counts, not exact quantiles, unique players, or a causal win rate. The groups are self-selected and not paired. Do not promote a change on sparse or missing samples.
