# Feedback relay (Cloudflare Worker)

The relay uses `feedback.zixianz.com` as a custom domain on the same Worker; keep `workers_dev = true` for installed clients. Bind only the exact feedback subdomain, not the personal website.

Installed clients can continue to POST to `/report`. The official client's `/report/v2` has a SQLite `FeedbackDelivery` binding: deploy its migration before shipping the client. Only Issue reads, not another create, follow an ambiguous dispatch; retain the Issue's opaque HTML marker when editing it. Pending sanitized reports are deleted at completion or by the one-hour job cutoff; confirmed receipts follow the seven-day replay window. See 17 §5.

CIR-3 diagnostics: see 17 §5 for the read-only `/health` and `/ech-config` routes. The latter is enabled by `ECH_BOOTSTRAP_HOST` in `wrangler.toml` and is not a general DNS relay.
A maintainer can rehearse a committed POST with a lost response on the isolated `/diagnostics/post` route. Set a fresh, random 32-byte hex `CIR_POST_PROBE_TOKEN` with Wrangler and supply the same secret to the operator's CIR-3 probe through its environment; remove the Worker secret after the rehearsal. This route accepts no feedback body and never opens a GitHub issue. It uses distinct Durable Object names and one short-lived receipt per test key (17 §5).

Aggregate fallback diagnostics have their own [intake and rollout](#network-fallback-diagnostics), independent of the daily usage count.

"send" in Settings › Feedback passes the report to this Worker, which opens a public issue in [ToumanLin/RimArcho](https://github.com/ToumanLin/RimArcho) using a GitHub App with write access only to Issues. Players need no GitHub account. The GitHub App private key lives only in a Worker secret, never in RimArcho. Specification: 16 §2.14; code structure: 17 §2.

Until RimArcho has a relay URL, the feedback page offers only "open GitHub".

## What it does and does not do

- Receives: `POST /report`, JSON `{title, body, contact, kind, priority}`, `User-Agent: RimArcho/<version>`. Returns `{number, url, token, issues}` on success or `{error}` on failure; RimArcho translates error codes into player-facing text.
  - Several problems in one send ("add another problem", 16 §2.14): `{reports: [{title, body, kind, priority}, …], contact}`, at most `MAX_SPLIT` (3). Each becomes its own issue, one after another, each with its own reply token; `issues` lists them and the first is also at the top level. The whole send takes one minute of the sender's allowance, and each issue counts toward the daily caps. If GitHub fails partway, the answer is 502 with the issues filed so far; the rest are given back to the daily counts.
  - Labels: `LABEL`, then the template's label (`kind` feature → `enhancement`, bug → `bug`, diagnosis → `diagnosis`, data → `data`, l10n (translation fix) → `localization`, other → `question`; anything else none), then `priority` for a bug whose files were changed or lost (`priority: true`). If GitHub refuses a label that does not exist, the Worker retries with `LABEL` and GitHub's own labels (bug, enhancement, question), then with none.
  - Follow-ups: a report with `follow: {number, token}` (the issue and its reply token, see Replies) becomes a comment by the App on that issue, never a new issue; its title and kind are not used. A wrong or expired token is 404 `follow_gone`, and nothing of that send is filed. A closed issue stays closed. The receipt is `{number, url, follow: true}` with the comment's address and no new token, and the issue's reply token is kept another 180 days. It counts as a report for the minute and the daily caps. RimArcho up to 1.2.1 sends follow-ups as new issues.
- Similar requests: `GET /requests` returns `{requests: [{number, title, url, plus}]}`, the open issues labelled `enhancement` (no pull requests, newest 100) with their +1 reactions plus the +1s sent through the relay. Kept 10 minutes in KV (`cache:requests`). Counted with status reads against `STATUS_PER_HOUR`.
- +1 without an account: `POST /plus/<n>` for an open `enhancement` issue returns `{plus}`. One per sender per issue per day (`plusby:<hash>:<n>`, two days; RimArcho also remembers what it gave), 20 a day per sender (`plusday:<hash>`). The count is `plus:<n>` in KV (no expiry) and one comment by the App on the issue ("+N from RimArcho players without a GitHub account"), created once (`plusc:<n>` holds its id) and edited after. Another number is 404.
- Slow-check timings (16 §2.14 "Slow checks"): `POST /timings`, the JSON RimArcho previewed to the player (`feedback.Timings`: version, OS, game version, active and total Mod counts, automatic, priority, wall time, phases, the run (cold or warm, Mods read and cached, the memory limit, CPU time, page faults, the share of the time its threads ran (`ran_pct`), how long it had normal priority, how long the computer slept, whether the game ran), the newest build of the log's reference index (`index`: numbers only), the defs phase's breakdown (`defs`: numbers only), the patch layer (counts and the 10 slowest operations: packageId, Workshop id, class, XPath, Mod-relative file, and for an operation with others inside it the inner time, the operation count and the slowest nested XPath), the Harmony layer (counts and the 5 slowest DLLs), the save's parts (times only), CPU model and threads, RAM, disk type), returns `{ok: true}` after adding it as one comment to the single issue `TIMINGS_ISSUE`; never a new issue. The Worker keeps only those fields (`cleanTimings`: short plain strings, bounded numbers, `yes`, `no` or `unknown` for whether the game ran, packageIds and Workshop ids by pattern, XPaths of at most 300 characters (`xpath`, `slow_xpath`), files only relative to the Mod's folder, at most 20 phases named in lower-case letters, 10 operations and 5 DLLs; phases sent as 1.1.5's array become one object; a field it does not know is dropped and the rest kept, so a new field needs `npx wrangler deploy` to arrive), so a changed client still cannot put a local path, a user name or an account into the comment. Limits: one a minute and `TIMINGS_PER_IP_DAY` (default 2) a day per sender, in a `SendGate` of its own (`timings:<hash>`), so timings never use up a sender's reports; `TIMINGS_PER_DAY` (default 100) for everyone, KV counter `timings:<day>`. A GitHub failure gives the minute and the count back. With no `TIMINGS_ISSUE` the route answers 404, which RimArcho takes quietly (it says nothing to the player).
- Usage count (16 §2.14 "Usage count"):
  - `POST /ping`: one JSON record of at most 1 KB a UTC day from each install that chose it (`feedback.Ping`: the install's random ID, made on the player's computer from nothing about it, the player or an account; version, stable or prerelease, window or terminal, the OS in coarse words, the interface language and whether it follows the system, the system's language, the game versions). Returns 204. `cleanPing` keeps only those fields: a value it does not know becomes `other` (a new language is counted, not lost), a field it does not know is dropped, and a record that is not `kind: "ping"`, has no valid ID (a version 4 UUID in lower case), no semantic version or an unknown `format` is refused (400).
  - Stored in the D1 database `USAGE` (`schema.sql`): table `ping`, one row per ID and day (a second count that day replaces the first; `first` marks an ID with no earlier day in the retention period). No IP and no sender hash is stored.
  - Limit: `PING_PER_IP_DAY` (default 50) a day per sender, in a `SendGate` of its own (`ping:<hash>`) with no minute rule, since players behind one address start their windows together. A count over it is still answered 204 (RimArcho does not try again) and only adds to the day's `capped` total in `ping_day`, without its ID.
  - Retention: 180 days (`RETENTION_DAYS`). A daily cron (`[triggers]` in `wrangler.toml`, `retire`) turns older days into totals without IDs in `ping_day` and deletes their rows.
  - `POST /mine {id}` returns what is stored under the ID (`days`, `first`, `last`, `facts`, `retention_days`, `rows`: one line per day), and `POST /forget {id}` deletes all of it at once and returns `{deleted}` (rolled-up totals hold no ID and stay). RimArcho's Settings › About ("what the relay holds", "delete my data") and `archo usage held` / `archo usage forget` call them. Whoever has the ID can do both; it exists only in that install's database. Limit: 20 calls a day per sender (`id:<hash>`).
  - With `PING` not `on`, or no `USAGE` database, these routes answer 404 and RimArcho stops for the day without a word; a D1 failure is 503, and RimArcho tries again within the day.
- Shared Mod facts (16 §2.14 "Shared Mod facts"):
  - `POST /facts`: `{format, id, facts: [{kind, a, b, c}]}`, 1 to 5 facts, from installs whose player said yes to "share public Mod facts" (a separate yes from the usage count), under the same install ID. `pkg`: Workshop id, the packageId its About.xml declares, its time_updated, sent only where steamDB lacks the packageId or names another item. `pack`: a translation pack's Workshop id, the Workshop id of the Mod it translates, the language key. `cleanFacts` keeps only those shapes (digits, a packageId pattern, a language key in lower-case letters) and drops any other fact. Returns 204.
  - Stored in `fact_upload` (`schema.sql`): one row per ID and fact with the last day it came. Counted by `/mine` (`facts`), deleted by `/forget`, dropped after `RETENTION_DAYS` by the same cron.
  - Limit: 20 uploads a day per sender (`facts:<hash>`), then 429. Off (404) unless `FACTS` is `on` as well as `PING`.
  - Nothing here is trusted: the corpus's weekly step (`RimArcho-corpus/scripts/facts.py`) downloads each item anonymously and checks the fact against the item itself; a fact that contradicts steamDB goes to a review list, never into steamDB or the Corpus pack by itself.
- Suspicious Mod reports (16 §4.5 "Report a suspicious Mod"):
  - `POST /suspect`: `{format: 1, workshop, app, level, rules: [{rule, level}], dlls: [sha256], note}`, exactly what RimArcho showed the player before "send": the Workshop item's ID, RimArcho's version, the security scan's level, its rules with their levels, the SHA-256 of each DLL and an optional note (at most 500 characters). Optional format-1 fields name flagged files relative to the Mod; no absolute paths, Mod lists, accounts or file contents in the report. See [Optional suspicious Mod attachments](#optional-suspicious-mod-attachments) for the migration and the separate encrypted upload. Returns `{ok: true, number, token}`: the report's row number and a verdict token, as with feedback replies (below); without the `COUNTS` KV only `{ok: true}`, and the player hears nothing back. `cleanSuspect` keeps only those fields: a rule or hash of another shape is dropped, the note becomes one line of plain text, a request with another `format`, a Workshop ID that is not digits or a version that is not one is refused (400), a longer note 413.
  - Stored in the D1 database `USAGE` (`schema.sql`): table `suspect_report`, one row per report with its UTC day. No IP, no sender hash, no install ID. Never a GitHub issue: reports are private leads for the maintainer, who confirms a Mod before it goes on the signed known-bad list (05 §5.7); nothing is listed because of a report alone. Kept `RETENTION_DAYS` (180) days, deleted by the daily cron.
  - Limits: one a minute and `SUSPECT_PER_IP_DAY` (default 3) a day per sender, in a `SendGate` of its own (`suspect:<hash>`), so reports of Mods never use up feedback reports or usage counts; `SUSPECT_PER_DAY` (default 200) for everyone, counted atomically against that UTC day's D1 rows, even without KV. A D1 failure gives the minute back (503).
  - Off (404) without the `USAGE` database or with `SUSPECT` set to `"off"`.
  - Verdicts: the maintainer sets one per Workshop item, after checking it (`scripts/suspect-verdict.mjs`, Routine operations): `clean` (checked, not malicious), `listed` (checked, malicious, on the signed known-bad list) or `unchecked` (could not be checked), with an optional note of at most 300 characters that players see as plain text. Stored in the D1 table `suspect_verdict` (workshop, verdict, note, at); an item without a row is `received`. The token is 24 random bytes only the sender's RimArcho keeps; KV holds only its HMAC as `suspect-reply:<n>` for `RETENTION_DAYS`, never beside the report, so the queue alone ties no reader to a report. `GET /suspect/status/<n>?t=<token>` returns `{verdict, note, at}` (`received` with an empty note and `at: null` before a verdict); every report of the item reads the same verdict; a wrong token, an unknown or expired report are 404. It shares the replies' `STATUS_PER_HOUR` allowance. RimArcho asks with the replies, at start-up and when Feedback opens, sends only the number and token, shows the verdict on the report in My reports and says a new one once on the status line (16 §4.5). The daily cron deletes a verdict once no report of its item remains and it is older than `RETENTION_DAYS`. Before `suspect_verdict` exists every report reads `received`.
- Replies: `token` is 24 random bytes that only the sender's RimArcho keeps; KV holds only its HMAC (keyed with the App key) as `reply:<issue number>` for 180 days, and the token never enters the issue. `GET /status/<n>?t=<token>` returns `{state, closed_at, replies:[{body, created_at}]}`, where `replies` are only the comments whose `author_association` is `OWNER` (your replies; nobody else's comment reaches the player). A wrong token is 404, the same as a missing issue. It reads the issue and its comments with the same Issues permission, so the GitHub App needs nothing new. Limit: `STATUS_PER_HOUR` (default 120) per sender per hour, an approximate KV counter (`status:<hash>`, two hours). RimArcho asks only at start-up and when Feedback opens (16 §2.14).
- Abuse prevention:
  - One report per sender per minute and `PER_IP_DAY` reports per sender per day, exact: a Durable Object per sender (`SendGate`, binding `GATE`), which handles one request at a time and reads its own writes. A report GitHub refuses gives the minute back. Until 1.0.6 the minute limit was Cloudflare's rate-limit binding, which is approximate and per location: it let a second report through 13 s after the first.
  - `PER_DAY` total per day, using an approximate KV counter.
  - Length limits: title 120, body 60,000, contact 200 characters.
  - Insert a zero-width space inside `@someone` and `other-repo#123`: GitHub still displays them without notifying anyone.
- Privacy:
  - IP is used only for counting, hashed with a private key and date before storage in KV, expiring after two days. Neither issues nor KV contain raw IPs.
  - Contact details stay out of issues, stored in KV as `contact:<issue number>` for 180 days, visible only to you.
  - RimArcho has already replaced Windows usernames in paths with `%USERPROFILE%`.
- Worst case: the App has only Issues access to this repository, so a leaked key or abused Worker can at most open or edit unwanted issues here.

## Deployment (every step you need)

Requires a Cloudflare account (the free plan suffices), Node.js (LTS) and repository owner ToumanLin's GitHub account. Run all commands below in the repository's `feedback-relay/` directory.

**Existing USAGE database: before any Worker deployment, including step 4**, check both tables.
This applies even with uploads off: the metadata INSERT needs the new columns. Replaying
`schema.sql` alone does not alter existing tables.

- Run `npx wrangler d1 execute rimarcho-usage --remote --command "PRAGMA table_info(suspect_report)"`.
  If the table exists and **none** of `files`, `updated`, `truncated`, `upload_state`, `upload_expires`
  exist, run `npx wrangler d1 execute rimarcho-usage --remote --file=suspect-upload-migration.sql` **once**.
- Check `PRAGMA table_info(ping)` the same way. If the table exists and **none** of
  `beta_enabled`, `beta_ok`, `beta_failed` exist, run
  `npx wrangler d1 execute rimarcho-usage --remote --file=beta-adoption.sql` **once**.
- For each table, skip its migration if all listed columns exist or the table is absent.
  If only some columns exist, stop and reconcile the partial migration; do not rerun the file.
  Then run `npx wrangler d1 execute rimarcho-usage --remote --file=schema.sql` to create missing
  tables. Repeat both checks and verify all eight columns before deploying. The old report
  writer still works with the new defaults. **Fresh databases use only `schema.sql`.**

1. **Sign in to Cloudflare**: `npx wrangler login`, then allow access in the browser.

2. **Create a GitHub App** (GitHub → Settings → Developer settings → GitHub Apps → New GitHub App):
   - GitHub App name: for example `RimArcho Feedback`. The name must be unique across GitHub; choose another if taken. Issue authors appear as `<name>[bot]`.
   - Homepage URL: `https://github.com/ToumanLin/RimArcho`
   - Webhook: uncheck **Active**.
   - Permissions → Repository permissions → **Issues: Read and write**. Leave everything else at No access; GitHub requires Metadata: Read-only.
   - Where can this GitHub App be installed: **Only on this account**.
   - Click Create GitHub App; put the page's **App ID** into `APP_ID` in `wrangler.toml`.
   - Below, Private keys → **Generate a private key** downloads a `.pem` file.
   - Left sidebar: **Install App** → Install beside ToumanLin → **Only select repositories** → select RimArcho → Install.

3. **Create KV**: `npx wrangler kv namespace create COUNTS`. Put the output's `id` into `id` under `[[kv_namespaces]]` in `wrangler.toml`.

4. **Deploy**: `npx wrangler deploy` (requires Wrangler 4.36+, and `npx` fetches the latest). It prints a Worker URL such as `https://rimarcho-feedback.<your-subdomain>.workers.dev`. Until the next step supplies the key, every request returns `not_configured`.

5. **Store the private key** (PowerShell):

   ```powershell
   Get-Content "$HOME\Downloads\<downloaded-file>.pem" -Raw | npx wrangler secret put GITHUB_APP_KEY
   ```

   Then move the downloaded `.pem` somewhere safe (such as a password manager) or delete it. If lost, generate a new one on the App page.

6. (Optional) Create the labels `feedback`, `diagnosis`, `data`, `localization` and `priority` under Issues → Labels (`bug`, `enhancement` and `question` exist in every repository). This is optional: if GitHub rejects a label, the Worker retries with `feedback` and GitHub's own labels, then without labels. Similar requests list the issues labelled `enhancement`; label older feature requests so players find them.

7. **Send one real report in the VM** (the Feedback row of [pre-release VM tests › V3](../UserGuide/release-vm-tests/v3-fresh-home.md), session S6, covers this):
   1. Set `RIMARCHO_FEEDBACK_RELAY=https://rimarcho-feedback.<your-subdomain>.workers.dev/report` before starting RimArcho.
   2. Settings › Feedback: enter "relay test" as the title, any contact details, and click "send".
   3. After "sent as #N" appears, check GitHub:
      - The issue exists and its author is the App;
      - The body matches the preview and ends with "Sent from RimArcho…";
      - Contact details are absent from the body.
   4. Read the contact details with `npx wrangler kv key get --binding COUNTS "contact:<number>" --remote`.
   5. Send again within a minute; it should say "one report a minute; send it again in a moment".
   6. Reply to the issue on GitHub as ToumanLin, then restart RimArcho: the Feedback entry gets a dot and "my reports" shows the reply (the VM row "Feedback replies").
   7. Close or delete the test issue on GitHub afterwards.

8. **Slow-check timings** (once, after the relay works): create one issue on GitHub for them, for example "Slow can-it-run checks: timings from players", put its number into `TIMINGS_ISSUE` in `wrangler.toml`, then `npx wrangler deploy`. Until then `POST /timings` answers 404 and RimArcho drops the timings quietly. Check it by sending timings from the VM's window (the VM row "Slow check"): a comment appears on that issue.

9. **Usage count** (once; done 2026-12-06: database `rimarcho-usage` is in `wrangler.toml`; for upgrades follow the [USAGE migration checks](#deployment-every-step-you-need) above first, including `suspect-upload-migration.sql` where needed): `npx wrangler d1 create rimarcho-usage`, put the printed `database_id` into the `[[d1_databases]]` block of `wrangler.toml`, create the tables with `npx wrangler d1 execute rimarcho-usage --remote --file=schema.sql`, then `npx wrangler deploy`. Until then `POST /ping` answers 404 and RimArcho counts nothing. Check it from the VM (V3's "Daily usage count" row sends to a local stand-in, `scripts/vm/pingsink.mjs`; for the real route, one window with `RIMARCHO_USAGE_PING` unset and `usage.ping on`), then `npx wrangler d1 execute rimarcho-usage --remote --command "SELECT * FROM ping_day"`.

10. **Suspicious Mod reports** (after step 9): verify the five columns above. An unmigrated table makes even metadata-only reports fail with 503. Check it from the VM (the "Report a suspicious Mod" row), then read it with the query under Routine operations.

11. **Suspicious Mod verdicts** (after step 10): step 9 also creates the verdict table. Reports sent before this get no token and stay without a verdict on the player's side; a RimArcho older than the verdict release ignores the token. Check it from the VM (the "A suspicious Mod report's verdict comes back" row).

12. **Put it in the program**: set `Relay` in [`internal/feedback/relay.go`](../internal/feedback/relay.go) to this URL (including `/report`), commit and release. The feedback page offers "send" starting with that version.

## Network fallback diagnostics

Apply network-fallback-geo.sql to the network database before deploying. For direct reports with edge geography, network_fallback_geo counts reports by UTC day, country, mainland province code and ASN for 30 days. This is a separate histogram, not a breakdown of outcomes. No historical attribution. No IP or installation identifier is added.

### Worker contract

- Send `POST https://feedback.zixianz.com/network-fallback/v1` with no query, `Content-Type: application/json`, and an uncompressed UTF-8 body of at most 1,024 bytes. This endpoint is not served on `workers.dev`. Send no credentials, cookies, install ID, or feedback telemetry; never send diagnostics about the diagnostics upload itself. The endpoint is best-effort: do not retry or replay it, and do not follow redirects.
- Exactly `{target, method, attempts}` plus optional `lang_group` (`zh-Hans` or `other`); each attempt is exactly `{route, stage, result, latency}`. Duplicate, extra, or missing required members and out-of-set values reject the whole body.

  | Field | Values |
  | --- | --- |
  | `target` | `api`, `download`, `raw`, `web` |
  | `method` | `get`, `head`, `options` |
  | `route` | `direct`, `proxy`, `local-proxy`, `mirror-1` … `mirror-5` |
  | `stage` | `dns`, `connect`, `proxy`, `tls`, `headers`, `http`, `network` |
  | `result` | `ok`, `redirect`, `4xx`, `5xx`, `other-http`, `timeout`, `canceled`, `error` |
  | `latency` | `lt250ms`, `lt1s`, `lt3s`, `lt10s`, `gte10s` |

- Send 2–5 **actually attempted** routes, in order. Do not send a sample if an attempted route has no label or the full chain does not fit. Every attempt before the final one must be retryable: `error`, `timeout`, `5xx`, or `4xx` on a numbered mirror only. `other-http` has no retry semantics in v1; like `canceled`, it is accepted only as the final result. The Worker checks the shape and claimed retry boundaries, not whether the attempts really ran.
- A mirror label names one built-in mirror for good: `mirror-1` `gh-proxy.com`, `mirror-2` `ghfast.top` and `mirror-3` `ghproxy.net` (both retired 2026-12-14; older clients still send them), `mirror-4` `gh.monlor.com`, `mirror-5` `ghm.078465.xyz`. A replaced mirror takes a new label (`netcfg.AutoMirrorLabels`), never an old one, or a rolling upgrade would mix counts for distinct providers. A new label needs the Worker's set and the table's `CHECK` first: on an existing database run `network-fallback-mirror-labels-migration.sql` once, then deploy.
- `204` after aggregation; `404` if disabled, on a different origin or with a query; `405` for other methods; `400` for invalid JSON or values; `413` for excess bytes; `415` for unsupported media type or encoding; `429` for an admission limit; `503` if a required binding is absent or storage/admission fails. Responses are not cached and do not echo request data.

### Storage, limits and retention

- `NETWORK_FALLBACK_DB` is dedicated to this endpoint. In `network_fallback_day`, the Worker increments counts by server UTC receipt day, target, method, and actual attempt position (1 = primary, 2–5 = fallback). Each position contributes to two independent bin families: `route_stage_result` (route, stage, result) and `route_latency` (route, latency bucket). Position 0 is for the separate final-result distribution (`outcome`) and one unsegmented accepted total (`accepted`). Final results describe the last network attempt, not whether the operation ultimately succeeded. Primary and final distributions can be compared, not paired. Counts are not unique clients.
- No request body, full attempt tuple, sequence, timestamp finer than UTC day, URL, IP, sender hash, client identifier, or request header is stored. There is no event key to pair a stage/result bin with a latency bin. This route has no public read API, makes no GitHub calls, and does not read or join usage, feedback or other datasets. Keep sparse counts private.
- `NETWORK_FALLBACK_RATE` uses one fixed endpoint key, not a sender key: approximately 60 admissions per minute per Cloudflare location, before reading the body. An atomic shared budget admits at most 1,000 valid submissions per UTC day, regardless of target or location. These limits bound ingestion without tracking senders; they do not authenticate clients or guarantee a representative sample. A sender can consume shared capacity.
- The daily cron deletes all but the current UTC day and the prior 29 from the live table, even while intake is off. There is no archive or rollup. Cloudflare D1 recovery snapshots can outlive live-table deletion under the account's Time Travel policy; reapply the purge before using any restoration.

### Private queries

Run in the authenticated D1 console for `rimarcho-network-fallback`. For example, compare stages and results by route and attempt position for the API over the last seven UTC days:

```sql
SELECT attempt, route, stage, result, SUM(n) AS attempts
FROM network_fallback_day
WHERE dimension = 'route_stage_result' AND target = 'api'
  AND day BETWEEN date('now', '-6 days') AND date('now')
GROUP BY attempt, route, stage, result
ORDER BY attempt, attempts DESC;
```

For the matching period's latency distribution:

```sql
SELECT attempt, route, latency, SUM(n) AS attempts
FROM network_fallback_day
WHERE dimension = 'route_latency' AND target = 'api'
  AND day BETWEEN date('now', '-6 days') AND date('now')
GROUP BY attempt, route, latency
ORDER BY attempt, route, latency;
```

Add `day`, `target`, or `method` to the filter or grouping as needed. Drop fields from the grouping to derive their marginals. Use only one attempt-bin family for route totals to avoid double counting. Use `dimension = 'outcome'` for final results per submission, not per attempt.

### Rollout (repository owner)

Production intake is on; the dedicated database is bound in `wrangler.toml`. For a new environment, start with intake off and run these steps from this directory:

1. Create a **separate** database with `npx wrangler d1 create rimarcho-network-fallback`. Apply `npx wrangler d1 execute rimarcho-network-fallback --remote --file=network-fallback-schema.sql`. Add the resulting ID to the documented `NETWORK_FALLBACK_DB` binding in `wrangler.toml`; do not reuse `USAGE`.
2. Verify that invocation logs, traces, and any edge log export exclude this route, including request URLs, headers, and bodies. The application does not log requests; platform logging is configured separately.
3. Deploy with `NETWORK_FALLBACK = "off"` and verify the authenticated database view has the new table and the public route returns 404. Only after the schema and both bindings are ready, a subsequent deployment may set `NETWORK_FALLBACK = "on"`. To stop intake, set it back to `"off"` and leave the database bound so retention still runs.

## Transport research

Opted-in background reports and optional manual CLI reports go to `POST /transport-research/v1` on the official feedback domain. It is separate from fallback diagnostics and usage. Apply `transport-research-schema.sql` to the dedicated `rimarcho-network-fallback` database, not `rimarcho-usage`. With Worker logs, traces and exports disabled, enable `TRANSPORT_RESEARCH` and deploy. This endpoint is off until then. Before rolling out clients, reapply the schema, set Worker RESEARCH_INGRESS_IPS to the comma-separated egress addresses of the ingress, and deploy the Worker. Missing configuration means unknown delivery. On the ingress set RESEARCH_CITY_DB and RESEARCH_ASN_DB to local GeoLite2 City and ASN MMDB paths and restart. Omitted files give unknown values. No external IP lookup. Keep the databases current.

For 30 UTC days, transport_research_day holds aggregate bins. The relay report carries the same draw’s two Beijing results in cross-target, after the four relay results. cross-delivery prepends the receiving route; delivery alone counts uploads per target. These are accepted requests, not unique users. With both research and daily counting enabled, transport_research_install retains the first record per UTC day, installation ID, sample and target, with coarse region and ASN of the uploading network. Forget removes linked records; anonymous counts remain. Manual and legacy reports carry no ID.

```sql
SELECT kind, bucket, SUM(n) AS reports FROM transport_research_day
WHERE kind IN ('normal:paired', 'fallback:paired', 'manual:paired') AND day >= date('now', '-6 days')
GROUP BY kind, bucket ORDER BY reports DESC;
```

Deploy the Worker before shipping version 3 clients. No schema migration. Versions 1 and 2 remain accepted. Version 3 keeps the existing wire slots, shuffling the four main trials and the two extra trials separately. When DNS returns both families, the client adds just one QUIC v1 health request, runs the two adjacent in random order, and keeps the resolver-preferred peer in the original slot. No address is reported. Each leg has at most five seconds inside the same 45-second target budget. Single-family DNS is not a failure of the other family.

The new aggregate kinds use the usual sample and optional language prefixes. `quic-family-paired` always reads IPv4/IPv6, while `quic-family-order` prepends the family scheduled first. Exclude skips for completed pairs. `quic-v1:family-result` includes both families; the original QUIC result and latency bins still count only the preferred peer. `<scheme>:http` is the response protocol and outcome; no response means no protocol observation. The paired family results live in aggregates, not the install table.

```sql
SELECT kind, bucket, SUM(n) AS pairs FROM transport_research_day
WHERE kind IN ('normal:quic-family-paired', 'fallback:quic-family-paired')
GROUP BY kind, bucket ORDER BY kind, pairs DESC;
```

The paired bucket order is TCP, QUIC v1, TCP + ECH, QUIC v1 + ECH. Each slot is `ok`, `fail` or `skip`. Treat results as volunteer reports, not a population failure rate.

Version 2 studies (the relay target only; the mainland ingress has no server name and one port) add `extra`: two more TLS-over-TCP trials after the four, `tcp-8443` (the same peer on port 8443) and `tcp-split` (the ClientHello sent as two TLS records cut inside the server name). Each has its own `<leg>:result`, `:latency`, `:handshake` and `:headers` bins, and `extra-paired` puts them beside plain TCP: `fail/ok/ok` is a plain TCP failure that the other port and the split both got past. They run last so the four keep version 1's conditions; a block set off by the plain TCP trial can still fail them, so a `fail/fail/fail` says less than a `fail/…/ok`. All bins go to D1 as one JSON parameter (`json_each`): a version 2 study with a language group has about 60 bins, past D1's 100 bound parameters.

Since 12-16 a study may also carry `upload_via` and `unsent` (both optional, so older clients still count). `upload_via` is the way that request was sent: `tcp-ech` or `quic` (a way the relay's study in the same round just found working), `tcp` (plain TLS over TCP, always the last try) or `bj` (through the mainland ingress). `unsent` is how many automatic studies of earlier rounds the client could not send, `0`, `1` or `2+`; a manual study has none. Bins `upload-via` and `unsent`, with the usual prefixes. A client sends the study once more without the two fields when the collector answers 400, so a client released before this Worker is deployed loses nothing but the two bins.

Version 4 (relay target only) carries five extra legs and `order`, the order all nine legs ran in (0 to 3 the four, 4 to 8 the extra ones): `tcp-8443`, `tcp-split` (two TLS records, each in its own write), `tcp-record1` (the same two records in one write), `tcp-seg` (one record in two writes, 20 ms apart, cut at the same byte) and `quic-noise` (one random datagram of 16 to 64 bytes, 10 to 20 ms, then QUIC v1). New bins: `pair:<leg>` is control/technique in the same study (plain TCP, or plain QUIC v1 for `quic-noise`), `cut-paired` is plain/record1/seg/split, `pair-order:<leg>` prepends which of the two ran first, and `<leg>:order` is the position among the nine and the outcome, for the controls too. `extra-paired` still counts plain, 8443 and split only. All nine are shuffled together, so residual blocking after one leg falls on controls and techniques alike; the relay legs do not wait it out. The four's own bins therefore change conditions at version 4: they may now follow an extra leg. A leg with ECH whose configuration (60 s at most) has expired by its turn is skipped, not failed. Versions 1 to 3 remain accepted.

### Passive operation outcomes

The existing operation endpoint also accepts release-api (parsed metadata), release-asset (archive transfer through checksum verification), git-update and the existing archive category (community ZIP validation). A mirrored or proxied operation is not evidence of direct connectivity. Cache-only release assets and unchanged community ZIPs are excluded. HTTP challenge, auth and invalid content are not normal successes. File resumed and restarted indicate a completed validated range or complete replacement body, not a successful installation. Use `result-total` for duration by outcome and `result-size` for observed byte bands by outcome (not the expected size of failed downloads). Samples are per operation or HTTP leg, not unique players: a failed initial body can also be sampled. Do not derive a user success rate or a retry rate from these counts. Deploy this endpoint before the new client. No schema change.

### GitHub study (legacy clients only)

Optional `gh:<sample>:unsent` counts reports by previous GitHub upload failures since the last success (0, 1, 2+). The sample describes the reporting round, not the missed ones. Missing is unknown. No payload is queued. Clients that never reconnect remain invisible; this is not a failure rate. Deploy the collector before clients sending this field.

The relay's name is not blocked, so the legs above show only what a technique costs. After them, the same round fetches the first 16 KiB of one public file from `raw.githubusercontent.com` plainly and with each technique (17 §2.2 "GitHub study") and posts one report with `"study": "github"` to the same path (`github-research.mjs`), so the deployed ingress forwards it too. It is counted under the prefix `gh:` with a daily cap of its own (`gh:accepted`), and with a daily-count ID it takes a row in `transport_research_install` with target `gh`: `pattern` is the five outcomes (plain/record1/seg/nosni/ip2), `extra` each leg's position (0: not run), `config` the DNS result. One report is one run, so it needs no run ID. Neither table changes: no migration.

Bins: `pair:<leg>` is control/technique, `pair-order:<leg>` prepends which of the two ran first, `<leg>:gap` says whether the leg followed at once (`short`) or waited out residual blocking after a failure on its address (`clear`), and `dns` is `other` when the name resolved to no address of GitHub's (nothing is contacted then).

The four cells for each technique (`ok/ok`, `ok/fail` only the control, `fail/ok` only the technique, `fail/fail`):

```sql
SELECT kind, bucket, SUM(n) AS runs FROM transport_research_day
WHERE (kind LIKE 'gh:normal:zh-Hans:pair:%' OR kind LIKE 'gh:fallback:zh-Hans:pair:%')
  AND bucket NOT LIKE '%skip%'
GROUP BY kind, bucket ORDER BY kind, bucket;
```

Deploy the Worker before releasing version 4 clients: an older Worker answers 400 to both reports.

### SteamCMD download records

From RimArcho with network research on (consent `on:2`, the same yes as the connection tests), one record per SteamCMD run of Workshop downloads goes to `POST /transport-research/steamcmd/v1` (`steamcmd-research.mjs`; GitHub #75). It needs no new table: its bins go into `transport_research_day` under kinds `steamcmd:*` (and `steamcmd:<lang_group>:*`), with their own daily cap of 1,000 records (`steamcmd:accepted`), the same rate binding and the same 30-day purge. `STEAMCMD_RESEARCH = "on"` in `wrangler.toml` turns it on; `"off"` answers 404 and RimArcho says nothing. The record holds bands only: steps (`phase:start`, `update`, `sign_in`, `prepare`, `download`, `verify`, `commit`), `first_byte`, the longest `gap` without a byte, `rate`, `size`, `items`, `attempt` (RimArcho's retries are runs of their own), `login` (anonymous or account), `end` (`timeout` is SteamCMD's own five-minute give-up) and `cdn` (valve, akamai, china, cdn, isp, lancache, none; `valve/<site>` for one of Valve's caches), plus the cross-tabs `end-gap`, `cdn-end`, `cdn-rate`, `login-end`. No item, account, address, host name or log text is accepted.

Which servers stall, last seven days:

```sql
SELECT kind, bucket, SUM(n) AS runs FROM transport_research_day
WHERE kind IN ('steamcmd:zh-Hans:cdn-end', 'steamcmd:other:cdn-end', 'steamcmd:zh-Hans:end-gap')
  AND day >= date('now', '-6 days')
GROUP BY kind, bucket ORDER BY kind, runs DESC;
```

Deploying it: the table already exists in `rimarcho-network-fallback`, so `npx wrangler deploy` from this directory is all; then a POST of `testdata/steamcmd-record.json` to the route answers 204 and `SELECT * FROM transport_research_day WHERE kind = 'steamcmd:accepted'` shows it (delete that test row afterwards).

## Compare diagnostics by system language

Only two labels are accepted in new payloads: `zh-Hans` and `other`. They describe the **system language**, not the player's location. Neither stores raw locale or IP. Fallback diagnostics have no install ID; connection studies can include the daily ID as described above. Legacy fallback rows are `unclassified`; legacy research rows contributed only to the original aggregate bins. Existing research aggregate queries still include all reports; do not sum original and cohort bins together.

**Deploy (existing D1):** check `PRAGMA table_info(network_fallback_day)` in `rimarcho-network-fallback`. If it lacks `lang_group`, run the following once before deploying the Worker. This preserves historical counts. For a fresh database, use the current base schema instead.

```powershell
npx wrangler d1 execute rimarcho-network-fallback --remote --file=network-fallback-language-migration.sql
```

**Transport research:** compare within the same sampling stratum and UTC window. The first component of the bucket is ECH configuration source; the next four are TCP, QUIC v1, TCP + ECH, QUIC v1 + ECH.

```sql
SELECT kind, bucket, SUM(n) AS reports
FROM transport_research_day
WHERE kind IN ('normal:zh-Hans:config-paired', 'normal:other:config-paired',
               'fallback:zh-Hans:config-paired', 'fallback:other:config-paired')
  AND day >= date('now', '-6 days')
GROUP BY kind, bucket ORDER BY kind, reports DESC;
```

**GitHub fallback:** these results concern alternate routes, not the four transport strategies.

```sql
SELECT lang_group, target, attempt, route, stage, result, SUM(n) AS attempts
FROM network_fallback_day
WHERE dimension = 'route_stage_result' AND lang_group IN ('zh-Hans', 'other')
  AND day >= date('now', '-6 days')
GROUP BY lang_group, target, attempt, route, stage, result
ORDER BY lang_group, target, attempt, attempts DESC;
```

Only compare cohorts with enough samples. Neither table is a representative sample of a location.

## Routine operations

- **Everything at once** (is there anything new?): `node scripts/relay-status.mjs` (from the repository root) reads both databases with aggregate queries and writes `D:\RimArcho-test\relay-status\index.html`: installs, shared Mod facts, suspicious Mod reports, network fallback reports and transport research, each a day at a time with this week's breakdowns, then the contact details players left (KV `contact:<n>`) beside a link to each issue and its title (private: the page stays on your disk; `--no-contacts` leaves them out), and prints what is new since its last run (`state.json` beside the page). `--days`, `--save`/`--file` and `WRANGLER=wrangler@<version>` as its header says. The commands below are for a closer look.
- **Read contact details**: `npx wrangler kv key get --binding COUNTS "contact:<issue number>" --remote`
- **Read the usage count** (`npx wrangler d1 execute rimarcho-usage --remote --command "<sql>"`; within the last 180 days from `ping`, older days from `ping_day`):
  - daily active installs, last 30 days: `SELECT day, COUNT(*) FROM ping GROUP BY day ORDER BY day DESC LIMIT 30` (older: `SELECT day, SUM(pings) FROM ping_day GROUP BY day`)
  - weekly active installs of the week from Monday 2026-11-30: `SELECT COUNT(DISTINCT id) FROM ping WHERE day BETWEEN '2026-11-30' AND '2026-12-06'` (a month the same way)
  - versions, languages, game versions this week: `SELECT app, COUNT(DISTINCT id) FROM ping WHERE day >= '2026-11-30' GROUP BY app ORDER BY 2 DESC` (`lang`, `sys_lang`, `games`, `os`, `surface` the same way; `os = 'other'` from 1.1.11, the first Mac build, is almost all Macs: RimArcho ships only Windows, Linux and macOS, and later versions send `macos`. Deploy the relay before a release that sends `macos`, or those counts read `other` too)
  - languages players' systems ask for that RimArcho does not have: `SELECT sys_lang, COUNT(DISTINCT id) FROM ping WHERE day >= '2026-11-30' AND lang = 'en' AND lang_auto = 1 GROUP BY sys_lang`
  - new installs: `SUM(first)`; weekly retention cohorts (of the installs first seen in a week, how many were active N weeks later): `WITH f AS (SELECT id, MIN(day) AS d0 FROM ping GROUP BY id) SELECT strftime('%Y-%W', f.d0) AS cohort, CAST((julianday(p.day) - julianday(f.d0)) / 7 AS INT) AS week, COUNT(DISTINCT p.id) FROM ping p JOIN f USING (id) GROUP BY 1, 2 ORDER BY 1, 2`; counts over the per-sender cap: `SELECT SUM(capped) FROM ping_day` (raise `PING_PER_IP_DAY` if it is not near zero)
  - Mainland players without a proxy may not reach `workers.dev`: read `zh` shares as lower bounds.
- **Export shared Mod facts** (weekly, for the corpus): `npx wrangler d1 execute rimarcho-usage --remote --json --command "SELECT kind, a, b, c, COUNT(*) AS uploads, COUNT(DISTINCT id) AS senders, MIN(day) AS first_day, MAX(day) AS last_day FROM fact_upload GROUP BY kind, a, b, c" > facts-export.json` (counts only, no ID leaves D1), then the corpus's `weekly.ps1 -Facts facts-export.json`.
- **Read suspicious Mod reports** (leads only: confirm a Mod yourself before listing it, design note "Known-bad list: distribution"):
  - all of them on one page: `node scripts/suspects.mjs` (from the repository root) reads the table with wrangler and writes `D:\RimArcho-test\suspects\index.html`: items by report count with their Steam titles, levels, rules, DLL hashes, notes and each report, and DLLs reported in more than one item. `--list <known-bad.json>` marks what is already listed; `--since`, `--workshop`, `--offline`, `--file` as its header says.
  - by Mod, most reported first: `npx wrangler d1 execute rimarcho-usage --remote --command "SELECT workshop, COUNT(*) AS reports, MIN(day) AS first_day, MAX(day) AS last_day, GROUP_CONCAT(DISTINCT level) AS levels FROM suspect_report GROUP BY workshop ORDER BY reports DESC, last_day DESC LIMIT 50"`
  - one Mod's reports with their rules, DLL hashes and notes: `npx wrangler d1 execute rimarcho-usage --remote --command "SELECT day, app, level, rules, dlls, note, files, updated, truncated, upload_state, upload_expires FROM suspect_report WHERE workshop = '<id>' ORDER BY n DESC"`
  - a DLL seen in several Mods: `npx wrangler d1 execute rimarcho-usage --remote --command "SELECT j.value AS sha256, COUNT(DISTINCT workshop) AS mods, GROUP_CONCAT(DISTINCT workshop) AS items FROM suspect_report, json_each(suspect_report.dlls) AS j GROUP BY j.value HAVING mods > 1 ORDER BY mods DESC"`
- **Set the verdict on a reported Mod** (after checking it yourself; `listed` only once it is on the signed known-bad list): `node scripts/suspect-verdict.mjs <workshop id> clean|listed|unchecked [--note "<one line, at most 300 characters>"]` (from the repository root; wrangler signed in). It writes one statement to a temporary file and runs it with `npx wrangler d1 execute rimarcho-usage --remote --file=…`, so a note never passes through a shell; `--print` shows the SQL instead. Setting it again replaces it, and its new time makes it new to the players again. `--clear` takes it back to `received`. Example (the first real report, checked 2026-12-10): `node scripts/suspect-verdict.mjs 3846846952 clean --note "Checked in a VM: nothing malicious found."`. Every verdict: `npx wrangler d1 execute rimarcho-usage --remote --command "SELECT * FROM suspect_verdict ORDER BY at DESC"`.
- **Stop suspicious Mod reports**: set `SUSPECT` to `"off"` and redeploy; RimArcho says the relay does not take them.
- **Stop shared Mod facts**: set `FACTS` to `"off"` and redeploy.
- **Stop the usage count**: set `PING` to `"off"` and redeploy; RimArcho gets 404 and says nothing.
- **Change limits**: edit `PER_IP_DAY` and `PER_DAY` (and `TIMINGS_PER_IP_DAY`, `TIMINGS_PER_DAY`) in `wrangler.toml`, then `npx wrangler deploy`.
- **Stop slow-check timings**: empty `TIMINGS_ISSUE` and redeploy; RimArcho gets 404 and says nothing.
- **Pause intake**: set `PER_DAY` to `"0"` and redeploy. RimArcho reports "RimArcho has had too many reports today; send it tomorrow or open GitHub" and offers GitHub instead.
- **Disable entirely**: `npx wrangler delete`.
- **Rotate the private key**: generate a new key on the App page, repeat step 5, then delete the old key.
- **Still getting spam**: consider Cloudflare Turnstile verification. This requires a RimArcho change (verification before sending) and is not implemented yet.
- **Cost**:
  - Workers free plan: 100,000 requests per day.
  - KV free plan: 100,000 reads and 1,000 writes per day. Each report takes 1–2 writes, so keep `PER_DAY` at or below 300.
  - Durable Objects (SQLite storage) are on the free plan; each report is one or two requests to its sender's object, which deletes its storage two days later.

## Tests

`node --test "feedback-relay/*.test.mjs"` (from the repository root). Tests use a fake GitHub, a Map as KV and the real `SendGate` behind a fake Durable Object namespace; no real GitHub or Cloudflare calls. Coverage:

- Issue creation, with neither IP, contact details nor the reply token in the issue, and only the token's hash in KV;
- Labels by template and priority, and the label fallbacks;
- Split sends: one request, one minute, one issue and token per problem, each counted for the day; a GitHub failure partway;
- Similar requests (no pull requests, the KV cache) and +1 (once per sender a day, the per-sender cap, the one App comment, 404 for other numbers);
- Status: only the owner's comments; a wrong token or another issue's number is 404 without asking GitHub; the hourly limit per sender;
- JWT verification against the App public key;
- Installation-token reuse;
- All three limits: per minute (including a resend after 13 s), per sender per day, total per day; a GitHub failure gives the minute back;
- Suspicious Mod reports (`suspect.test.mjs`): stored as sent, only the allowed fields and shapes (an extra top-level path, Mod list or account is dropped), nothing about the sender and no GitHub call, one a minute and the daily caps per sender and for everyone, 404 when off, a D1 failure gives the minute back, the retention cron; the verdict: the receipt's token kept only as a keyed hash, `received` then the maintainer's verdict and note read with the sender's own token only (another report's token, a made-up one or an unknown report is 404), a new verdict replacing the old, the shared hourly allowance, `received` before the verdict table exists, no token without KV, and a verdict deleted with its item's last report after the retention period (`scripts/suspect-verdict.test.mjs` runs the script's statements against `schema.sql`);
- Network fallback diagnostics (`network-fallback.test.mjs`): strict schema, stream byte limit, separate route-stage-result and route-latency bins, host and flags, location admission, atomic UTC-day cap and writes, independent retention while off;
- Slow-check timings: one comment on `TIMINGS_ISSUE` with only the allowed fields (a path, user name or Steam ID in the request never reaches GitHub), its first line naming the two slowest phases and the slowest operation in them, the 1.1.5 shape, the detailed one and the one with `defs`, every field's bounds, 404 without an issue, the per-sender and total limits kept apart from reports, a GitHub failure gives the minute back;
- Rejection cases;
- Retry without a label if the label is rejected;
- PKCS#1, PKCS#8 and single-line private keys.

### Sampled page and file operations

POST /transport-research/operations/v1 on feedback.zixianz.com uses TRANSPORT_RESEARCH and the existing research table. No new migration. Deploy the Worker before the client. Only 1 KiB JSON with the enumerations in operation-research.mjs is accepted. Each admitted sample increments op:accepted and one band per metric in op:<site>:<operation>:<cache>:<metric>. No per-event record or installation identifier. Completed jobs additionally increment one op:real:<running channel>:<country>:<mainland region>:<ASN>:<source>:<action> counter with outcome/time/rate bands. Geography is coarse Worker edge metadata, not a client field. A proxy may change it. No IP is saved. Do not combine with active study identity rows. Uses the existing daily table retention. Limit: 2,000 samples per UTC day, independent of active studies. In scripts/relay-status.mjs compare the same site, action and cache category across days. Count result bins once; never sum all metrics as operations. A relay failure loses samples. A gap includes reader pauses; protocol and address family refer to the observed hop, possibly a proxy. No claim about whole-population rates.

**Workshop reads (passive).** One sampled network batch, not each item or retry, adds one
`op:workshop:<channel>:<language group>:<details|language|notes>:<route>` counter
alongside admission. Its bucket is `result/first route time/recovery time/total time`.
An RSC-first read can finish directly, use the web or API, or reconnect after
both fail. From Network Beta 3 a delayed web request can overlap RSC. An RSC
win still counts as direct. On a web win, first-route time is the head start,
not evidence of a failed RSC connection. Older web-first fallbacks are counted separately. Current localized descriptions try RSC first. Only complete batches count
as successes. No item ID, URL, title, account, or installation ID is sent.
Web-only samples retain the old page format. The usual one-in-five sampling,
two per lane per UTC day, shared six per day and one-minute cooldown apply.
Only the final observation competes for the budget, not intermediate pages.

**Active vs. passive.** The scheduled direct study draws at most once per UTC
day per trigger (normal 1/10, recent fallback 1/2), with at least seven days
between selected rounds. The primary and Beijing studies each have a 30-second
budget (60 seconds for manual diagnosis). Only old clients schedule a separate
GitHub study; the collector still accepts those reports. On current clients,
GitGud uses a single HEAD with a five-second budget. These are limits, not
measured averages or time spent continuously transferring data. Real Workshop
reads, downloads and updates add no active study requests.

**Steam batch exception (Network Beta 2).** Only Steam connector observations may add the complete group `steam_kind` (workshop/game), `metadata`, `verify` and `stalls`. These use `op:steam-stage:<kind>:<channel>:<country>:<mainland region>:<ASN>:<action>:<session>:<metric>` **instead of** legacy cumulative and per-build bins. No node, address or identifier. One result/delivery pair per batch (unknown delivery is not a completed job); separate histograms for measured login, metadata, manifest, manifest-to-first-chunk, fresh CDN readiness, longest progress gap, local verification and stall/retry/switch counts. Concurrent verification intervals are merged and may overlap network activity; never sum the columns. Missing timings are skipped. Compare the same UTC day, content, action, area, ASN and helper session type across channels; these distributions include failures and cancellations, not just successes.

At most 13 counter increments per batch including admission and a final job, in the existing statement and 2,000/day cap. The network refresh already fetches `op:*`; no new query or migration. Old connector payloads and bins are unchanged.

### Real download and update comparisons

Use the private Relay dashboard's network refresh. No extra query or D1 table is required. Divide fully completed jobs by all non-cancelled jobs, including partial failures. External handoffs, update checks and cache hits are not successes. A client update ends with a verified archive, not an installed build. Workshop (`steam`) and game (`steam-game`) batches are distinct. Only a sampled successfully transferred RSC item contributes a rate; SteamCMD alone has no rate. For ZIPs use effective delivered bytes over wall time, not link capacity. Medians are weighted by n over available successful observations. Missing is not zero. Old Steam and site completions without action are separate legacy data; legacy release attempts are excluded. Compare like-for-like sources and areas. Respondents self-select; upload losses, rate limits and small samples bias estimates.

### Beta adoption (optional)

Existing usage databases: follow the [deployment checks](#deployment-every-step-you-need) for `beta-adoption.sql` before deploying this Worker.
New databases use `schema.sql` alone. The three nullable columns extend the existing
install/day row; no additional identifier or index. Missing means unknown, not off.
Only clients with network research and daily counting enabled send the extension.
A version or Beta switch change can replace that day's snapshot; never sum retries.
Failures are final failed attempts after finding a candidate, not checks or cancellations.
Successful activation requires launching the expected version. Results are attributed
to the UTC reporting day, not necessarily the download day. They expire with the raw
ping and are not included in historical rollups. Running Beta is derived independently
from the reported app version, including clients without the extension.

Transport studies optionally carry a validated `build`, distinct from the wire
`version`. Only a histogram per target/day is added. Subtract known version bins from
accepted totals for unclassified older submissions. Never infer installs from reports.

### Regional recovery summaries

The same network refresh reads two independent series from transport_research_day:
`op:fallback-final:<country>:<region>:<asn>:<target>:<method>:<language>`
counts the final HTTP attempt by route/stage/result/latency (redirect is not a completed download).
`op:workshop-geo:<channel>:<country>:<region>:<asn>:<language>:<role>:<delivery>`
counts a single logical read by result/first/recovery/total. These are alternate views
of the existing counters, never additional reports. Do not infer outcomes from
legacy geographic totals. No new client identifiers, schema or backfill.

## Optional suspicious Mod attachments

**Migrate before updating the Worker, even for metadata alone.** For an existing USAGE database
follow the [deployment checks](#deployment-every-step-you-need) for `suspect-upload-migration.sql`. Fresh databases use only `schema.sql`; reapplying CREATE IF NOT EXISTS
does not add columns. No credentials, sender identifier or object URL in D1.

Format 1 adds optional `files` (JSON array of up to 12 objects), `updated` (Workshop Unix seconds)
and `truncated` (boolean; D1 0/1). Each file has `path` (slash-separated relative ASCII, max 160
bytes, components of letters, digits, underscore, dot, space and hyphen, no empty component,
traversal or trailing space/dot), `kind` and `rule` (1–48 lowercase letters, digits or hyphens),
`size` (nonnegative integer bytes) and `sha256` (64 lowercase hex). Bad new fields give 400;
the report limit is 24 KiB. Old clients omit the fields; old Workers drop unknown fields,
may reject reports above their old size limit and never grant an attachment. Roll out relay first.

Only a direct `POST /suspect` with **`X-Suspect-Attach: 1`**, a nonempty manifest totaling at most
20 MiB and no truncation may add an opaque `uploadToken` to the usual receipt. No Beijing ingress.
Missing upload bindings, disabled uploads, quota exhaustion or failed initialization leave the
accepted report intact. Never resend the report to retry a chunk or substitute the verdict token.

Separate UTC-day SendGate reservations default to **2 per sender, 20 overall**. Each offer reserves
one slot before initialization, including abandoned, failed and incomplete transfers. Ordinary
reports, chunks and retries consume no attachment slots. Zero stops new offers. Each slot allows
one ciphertext of at most 21 MiB (420 MiB per default day, not a bandwidth limit).

### Private attachment configuration

Keep USAGE, COUNTS, GATE, the GitHub App secret and previous migrations. In wrangler.toml
set top-level `main = "suspect-entry.mjs"` (handler and DO classes only). Add the variables inside
the existing `[vars]` and append the binding tables:

```toml
SUSPECT_UPLOAD = "on"
UPLOAD_PER_IP_DAY = "2"
UPLOAD_PER_DAY = "20"

[[r2_buckets]]
binding = "SAMPLES"
bucket_name = "<dedicated-private-bucket>"

[[durable_objects.bindings]]
name = "UPLOADS"
class_name = "SuspectUpload"

[[migrations]]
tag = "v3"
new_sqlite_classes = ["SuspectUpload"]
```

Set **`SUSPECT_SAMPLE_READER`** only as a dedicated Worker secret (32 random bytes encoded as
unpadded base64url, not the fixture value). Give it only to the maintainer. No public domain,
r2.dev, CORS or caching for the bucket/route. Keep headers, URLs, bodies and credentials out of
logs and traces. Configure a 30-day R2 delete lifecycle for `suspect/` as a backstop. Check CPU,
request, storage and billing limits before enabling; a maximum completion or download reads 21
objects one at a time. See [Worker limits](https://developers.cloudflare.com/workers/platform/limits/),
[DO limits](https://developers.cloudflare.com/durable-objects/platform/limits/) and
[R2 limits](https://developers.cloudflare.com/r2/platform/limits/). Disable with
`SUSPECT_UPLOAD = "off"`; retain the class, D1 and bucket bindings until cleanup drains.
Rotating the App secret invalidates outstanding upload tokens.

### Transfer and retention

The client encrypts with age X25519. Keep the private key offline, separate from signing and
Worker secrets. The relay checks transport integrity, not encryption or plaintext contents.
Decrypt only in isolation and verify against the manifest. Never execute or auto-unpack samples.

Use `Authorization: Bearer <uploadToken>` for the first three operations. Base path
`/suspect/upload/{number}`, no query parameters. Identity headers are `X-Upload-Size`
(positive decimal ciphertext bytes) and `X-Upload-SHA256` (whole ciphertext, lowercase hex).

- GET base returns e.g. `{"received":[0,1],"complete":false}`. Either identity header is optional;
  a supplied value conflicting with a started upload returns 409, including after completion.
  Status rereads acknowledged parts one at a time (up to 21 MiB per check). Missing or damaged
  parts are omitted from `received`; resend those indexes with their original bytes and hashes.
- PUT `/{index}` with both identity headers and `X-Chunk-SHA256` carries exactly 1 MiB except the
  last chunk. Zero-based, any order, identical retries OK. Resume with the same encrypted bytes.
- POST `/complete` with both identity headers and empty body verifies all chunks in order.
  Unsent chunks or conflicting retries give 409, bad client checksums 400, too large 413,
  storage failure (including a lost or damaged stored part) 503. Resume with GET after
  an interruption. Completion is repeatable. The DO persists verification before D1
  publishes availability; the reader and status both require that publication.
- GET `/sample` requires `Authorization: Bearer <SUSPECT_SAMPLE_READER>` instead. Only a completed
  sample returns bytes, as a non-cacheable binary attachment with both identity headers.
  Missing, unauthorized, disabled and expired samples return 404.

`upload_state` is empty until a chunk is accepted, then `pending`, then `complete` after verification.
The deadline is 30 days from the offer, never extended by retries. Use
`CASE WHEN upload_expires > unixepoch() THEN upload_state ELSE '' END AS upload_state` in reports.
The DO denies expired requests even before its [alarm](https://developers.cloudflare.com/durable-objects/api/alarms/)
deletes all possible chunk keys, clears D1 state and removes the session; failed cleanup is rescheduled.
Manifest retention remains 180 days.

**Synthetic Go E2E:** from the repository root set `RIMARCHO_LOCAL_SAMPLE_E2E=1` and run
`node scripts/gotest.mjs -run TestSuspectRelayRoundTrip ./internal/app`. The test starts its own
loopback Worker harness with in-memory bindings and a disposable age identity, cancels after
the first chunk, resumes and verifies the bytes. No production credentials are needed.

**Maintainer:** `node scripts/suspects.mjs --offline` shows evidence and availability without
contacting Steam. With the dedicated reader secret available as `SUSPECT_SAMPLE_READER`,
fetch ciphertext only: `go run ./scripts/suspect-fetch -report 42 -out "/private/evidence/report-42.age"`.
Replace the example directory with an existing private absolute path outside the checkout.
The downloader checks ciphertext size and SHA-256 against both response headers before saving. On an isolated offline analysis machine run the
prebuilt suspect-fetch executable with `-report 42 -in 42.age -identity <age-key-file> -out <new-directory>`.
The reader authenticates the whole message and verifies internal SHA-256 checks before
writing numbered .sample files and evidence.json. Compare these hashes with the original
report. They describe untrusted player-supplied bytes, not a publisher signature. Do not
execute, preview automatically, unpack or exclude from antivirus. Remove local copies
when finished. The private age key is not a Worker secret and never belongs in the repo.
