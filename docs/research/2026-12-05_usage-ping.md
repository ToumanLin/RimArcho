# Anonymous usage count (design)

> Status: implemented, with one change from this design: **on 2026-12-06 the user chose a random install ID** (§10), so the record carries an ID instead of the first-of-week flags of §3.1, and the relay keeps per-ID rows for 180 days. Specification: 16 §2.14 "Usage count", §2.16.1 A17; relay route `POST /ping` (with `/mine`, `/forget` and a daily retention run) in `feedback-relay/`; not deployed (feedback-relay/README.md step 9). Other differences: the count runs after each automatic cycle rather than as a category of it, so it never makes a task row; the Settings row is in About; the TUI prints the preview under the row. Designed on 2026-12-05 (master at 8415205d); §3.1–§3.5 below describe the design before the decision.

## 1. What the maintainer has today

Public numbers, read on 2026-12-05.

**GitHub release assets** (`gh api repos/ToumanLin/RimArcho/releases`). The `.sha256` file is fetched by self-update (17 §5.1 step 2) and almost never by a browser, so it roughly separates self-updates from manual downloads.

| Release | Published | Windows ZIP | ZIP `.sha256` | Linux tarball |
| --- | --- | ---: | ---: | ---: |
| v1.1.9 | 12-04 | 116 | 83 | 2 |
| v1.1.8 | 12-03 | 345 | 225 | 11 |
| v1.1.7 | 11-29 | 638 | 288 | 37 |
| v1.1.6 | 11-28 | 181 | 105 | 16 |
| v1.1.5 | 11-27 | 55 | 31 | 4 |
| v1.1.4 | 11-26 | 280 | 94 | 15 |
| v1.1.3 | 11-24 | 163 | 74 | 11 |
| v1.1.2 | 11-24 | 82 | 34 | 6 |
| v1.1.1 | 11-24 | 20 | 10 | 2 |
| v1.1.0 | 11-24 | 10 | 7 | 1 |
| v1.0.9 | 11-10 | 486 | 177 | 31 |
| v1.0.8 | 11-08 | 155 | 27 | — |
| v1.0.7 | 11-08 | 49 | 12 | — |
| v1.0.6 | 11-08 | 32 | 9 | — |
| v1.0.5 | 11-07 | 13 | 5 | — |
| v1.0.0 | 11-02 | 70 | 8 | — |
| **All** | | **2,695** | | **136** |

2,831 archive downloads in all. A release that stayed latest for a few days (1.1.7: four days) collects 600 or so; that is the order of installs that update through GitHub within days, not a count of players.

**Archo Monitor Workshop item 3844969469** (keyless `ISteamRemoteStorage/GetPublishedFileDetails`): public, 1,785 current subscriptions, 2,025 lifetime, 447 favourites, 10,766 views.

**What these cannot tell:**

- **Language**: nothing. The relay's 38 issues contain no CJK text at all, which says more about reachability than about the player base (§3.7).
- **Active vs one-time**: a download is one event. A player who downloaded 1.0.9 and stopped is counted as much as one who has run every day since; a self-update is counted once per release, whether the window is opened daily or monthly.
- **Lanzou**: the Lanzou folder (17 §5.1) has no public counter, so installs that download and update from there are invisible. They are probably mostly in mainland China, the group least visible in every number above.
- **Monitor subscriptions** count Steam accounts that subscribed to a Mod: players who subscribed and never ran RimArcho count; RimArcho players with Monitor off, the Monitor copy in its own folder or the anonymous fetch (19 §6) do not. Subscriptions also stay until removed, so they lag behind players leaving.
- **Version in use**: download counts say which release was fetched, not which one is still running.

These numbers stay useful after the count ships: the ratio of counted weekly installs to Monitor subscriptions and to a release's first-week downloads is a check on how much the count misses (§3.6).

## 2. Requirements and constraints

- Counts: active installs per day (DAU) and per week (WAU); split by RimArcho version and interface language; optionally by OS and game version (1.6, 1.7).
- Nothing that identifies a player or a machine: no SteamID or hash of it (SteamID64 is enumerable, so any hash of it is reversible), no paths, no Mod lists, no user name, no hardware.
- Nothing from agents: CLI and MCP processes never send, so an agent loop does not inflate counts (13 §1.3 origins).
- Respect the player's choice (`尊重玩家意愿`): nothing sent before the player has seen the choice; one click turns it off; never asked twice about the same thing; nothing waits on it.
- `updates.auto off` sends nothing (the brief). The ping rides on the automatic-check scheduler, not on the self check itself, because A15 (16 §2.16.1) runs every 48 hours on `updates.interval relaxed`, which would halve those players' DAU.
- Trust in counts comes from limits and plausibility, not from identity: a random ID can be minted by anyone, so it adds no protection against inflation (the agreed position from the translation-pack study).
- Code signing: SignPath Foundation's terms ask software that sends user data to systems the player did not name to describe it in a privacy policy, show it during installation and offer an option there to turn it off ([2026-11-24_signpath-code-signing.md](2026-11-24_signpath-code-signing.md) §4 item 1). The usage count goes to the maintainer's own server, so it is exactly that case: the first-run guide row (§4.1) and the README row (§5) are what meet it.

## 3. Design

### 3.1 No install ID: the client marks first-of-period (superseded by §10)

The proposed shape was a random UUID kept in the config. Evaluated against what the maintainer wants, the ID is not needed:

| Need | With a UUID | Without: client flags |
| --- | --- | --- |
| DAU | distinct IDs per day | pings per day (the client sends at most one per UTC day) |
| WAU, MAU | distinct IDs per week, month | pings marked `week: true`, `month: true` (first ping of the ISO week, calendar month) |
| New installs | IDs first seen | pings marked `gap: "first"` |
| Returning after a break | per-ID history | `gap` bucket: days since the previous ping |
| Version and language mix | per record | per record |
| Abuse resistance | none: anyone can mint IDs | the same: per-IP daily limit at the relay |
| Retention cohorts (of the installs counted in week 1, how many are left in week 6) | yes | no |

What the ID costs: it is a persistent online identifier, which makes every stored record pseudonymous personal data under GDPR (Recital 30): the relay would then owe deletion by ID, a retention period and an answer to "what do you hold about me". It also has to survive data-folder copies (a copied data folder means two installs with one ID) and be reset by the player, which the player can only do on trust. Without an ID, the relay never holds anything that links two days, so none of that arises, and the honest privacy sentence is short: "no ID".

Retention cohorts are the one thing lost. If they are ever needed, a weekly-rotating random ID would give them over short windows; it is not proposed here (§8 Q3).

The client keeps one meta record and no identifier: `usage:ping` = `{last, first, tries, try_at}`: the UTC day of the last successful ping, the day of the first, failed tries today and when the last one was. Flags are computed against `last`, so a ping that fails offline does not mark a later one as a new week twice.

### 3.2 The record

`feedback.Ping` (beside `feedback.Timings`; 17 §2 `feedback/`), one JSON object, about 250 bytes:

```json
{
  "kind": "ping",
  "format": 1,
  "app": "1.1.9",
  "build": "stable",
  "surface": "gui",
  "os": "windows-11",
  "lang": "zh-CN",
  "lang_auto": true,
  "sys_lang": "zh-Hans",
  "games": ["1.6"],
  "gap": "1",
  "week": false,
  "month": false
}
```

| Field | Values | Why |
| --- | --- | --- |
| `kind`, `format` | `ping`, 1 | The envelope (§6). `format` grows when a field changes meaning; the relay keeps counting older formats. |
| `app` | the running version, `buildinfo.Version`; semantic versions only | Version in use. Development builds (non-semantic versions) never send (as A15 never checks). |
| `build` | `stable`, `prerelease` | Prerelease testers apart from players. |
| `surface` | `gui`, `tui` | Window vs interactive terminal (§3.3). |
| `os` | `windows-10`, `windows-11`, `windows-other`, `linux`, `other` | Coarse; no build number (the build number narrows the machine down without telling the maintainer anything to act on). |
| `lang` | the interface language shown: `en` or a bundled locale directory name (`zh-CN`, `ja-JP`, `ru-RU`, `ko-KR`, as `ui.lang` accepts) | Question 2. |
| `lang_auto` | whether `ui.lang` is `auto` | Whether the language was picked or followed the system. |
| `sys_lang` | the system's language as a primary subtag (`de`, `pt`), with script for Chinese only (`zh-Hans`, `zh-Hant`); `und` when unknown | Which missing translations players' systems ask for: a German system shows English today, and `lang` alone cannot say so. |
| `games` | distinct `major.minor` of every Game Config's game version (03 §3.2), sorted, at most 4; empty when none is known | Optional question: 1.6 vs 1.7. No build, no path, no DLC. |
| `gap` | `first`, `1`, `2-7`, `8-30`, `31+` (days since `last`) | New installs and returning players, without linking days. |
| `week`, `month` | first ping since `last` in this ISO week, calendar month (UTC) | WAU and MAU by summing. |

Deliberately left out: Mod count, list size, DLC, hardware, the update source, the time of day (the relay uses its own receipt day). The proposed `PingSet` (§4.1) numbers this set of kinds of data; adding a kind raises it.

### 3.3 When it is sent

- **Who**: only the processes that run the automatic-check loop, `app.AutomaticLoop`: the window (`gui` origin) and the interactive TUI (`tui`). Never the CLI, MCP, or any child process (`archo analyze`, `archo scan`, a test run), whatever origin it inherits. The brief said window only; the maintainer decided on 2026-12-05 that the interactive TUI sends too (§8 Q4), because it is a person at a terminal (on Linux it is often the only surface), the scheduler only runs there, and agents use MCP or the CLI, not the TUI. The `surface` field keeps the two apart, so the two can be counted apart.
- **Switches**: all of `updates.auto` on, `usage.ping` on (with the current `PingSet`, §4.1), and a relay address (`feedback.Relay` non-empty). `RIMARCHO_USAGE_PING` overrides the address for VM tests; `off` disables it (§9).
- **Schedule**: a new automatic category `ping`, row A17 in 16 §2.16.1. Due when `usage:ping.last` is not today's UTC day. It runs in the A01 cycle like the others, so it already waits for the first-run guide (`API.GuideHold`), never runs during a cycle-free start-up and has no resident process. It is not scaled by `updates.interval`: the count is daily by definition.
- **Several windows** sharing one database claim the category through the existing lease (16 §2.16), so one data folder sends one ping a day. Two data folders on one machine are two installs; that is accepted.
- **Failure**: network error, timeout (10 s) or 5xx: try again after an hour, at most 3 tries a UTC day; `last` is not moved. 2xx and 4xx (including 404 when the relay has the route turned off) end the day quietly. Nothing is ever shown to the player about a ping, success or failure, except the "last sent" date in Settings.
- **Network**: through `netcfg` (17 §2.2), so a player's proxy is used; no automatic GitHub mirror is involved. The relay's host is listed as not covered by `netcfg` today; the ping changes that for itself only (§5, 17 §2.2), because players who reach GitHub only through a proxy would otherwise never be counted.

### 3.4 The relay route

`POST /ping` in `feedback-relay/worker.mjs`, beside `/timings`:

1. `PING` var empty or `off` → 404 (the client takes it quietly). Wrong method → 405. `User-Agent` not starting with `RimArcho/` → 403 (stray crawlers only, as for reports).
2. Body at most 1 KB, JSON. `cleanPing` keeps the known fields and checks each against its pattern or list; an unknown value becomes `other` (never dropped: dropping would undercount a new language or OS), an unknown field is dropped. `app` must be semantic and at most 32 characters, else the whole ping is refused (400).
3. Per-sender limit: `sender(ip, day, secret)` as today (hashed with the App secret and the day, never stored raw), a `SendGate` named `ping:<sender>` with a daily cap `PING_PER_IP_DAY` (default 50) and **no** minute limit (players behind one carrier-grade NAT start their windows at the same moment). `SendGate` gets a parameter to skip its minute rule. Over the cap: answer 204 like a counted ping (so the client does not retry) and count it in the `capped` column instead.
4. Add one to the day's row in D1 (§3.5). Answer 204.

No KV write: the free plan allows 1,000 KV writes a day, which the existing per-day counters (`count`) would exhaust. There is no global daily cap: the free plan's own limits are the ceiling, and a ping refused by Cloudflare is the same to the client as a network failure.

### 3.5 Storage: per-day totals in D1

Options, by what the maintainer needs (cheap, queryable for DAU/WAU by version and language, nothing personal kept):

| | Workers Analytics Engine | D1, raw rows | **D1, daily totals** | KV |
| --- | --- | --- | --- | --- |
| Free plan | 100k data points/day written | 100k rows written/day, 5 GB | the same | 1k writes/day: too few |
| Retention | 3 months, fixed | ours | ours | — |
| Querying | SQL API over HTTP with an account API token; positional columns (`blob1`, `double1`) | `wrangler d1 execute --remote` | the same | — |
| Holds | every ping, 3 months | every ping | sums only | — |

**Proposed: D1 daily totals.** One table, one row per day and combination of dimensions; a ping increments counters and is never stored itself:

```sql
CREATE TABLE ping_day (
  day TEXT NOT NULL,            -- UTC day the relay received it, 2026-12-05
  app TEXT NOT NULL, build TEXT NOT NULL, surface TEXT NOT NULL, os TEXT NOT NULL,
  lang TEXT NOT NULL, lang_auto INTEGER NOT NULL, sys_lang TEXT NOT NULL,
  games TEXT NOT NULL,          -- '1.6', '1.6+1.7', '' when none is known
  format INTEGER NOT NULL,
  pings INTEGER NOT NULL DEFAULT 0, week INTEGER NOT NULL DEFAULT 0, month INTEGER NOT NULL DEFAULT 0,
  first INTEGER NOT NULL DEFAULT 0, gap1 INTEGER NOT NULL DEFAULT 0, gap7 INTEGER NOT NULL DEFAULT 0,
  gap30 INTEGER NOT NULL DEFAULT 0, gap31 INTEGER NOT NULL DEFAULT 0, capped INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (day, app, build, surface, os, lang, lang_auto, sys_lang, games, format)
) WITHOUT ROWID;
```

`WITHOUT ROWID` makes the primary key the table, so an upsert writes one row, not two. Each ping is `INSERT … ON CONFLICT DO UPDATE SET pings = pings + 1, …`. A day has as many rows as populated combinations, a few hundred at most: about 100 KB a day, under 40 MB a year. Because only sums exist, a combination with one install in it says only that "one install with these values pinged that day"; with `games` and `sys_lang` that can be rare, but it is still a count of a version and two languages, with nothing to join it to.

Queries, run with `npx wrangler d1 execute rimarcho-usage --remote --command "<sql>"` (a `scripts/usage-report.mjs` could print the usual ones):

```sql
-- DAU, last 30 days
SELECT day, SUM(pings) FROM ping_day WHERE surface IN ('gui','tui') GROUP BY day ORDER BY day DESC LIMIT 30;
-- WAU of the ISO week starting Monday 2026-11-30
SELECT SUM(week) FROM ping_day WHERE day BETWEEN '2026-11-30' AND '2026-12-06';
-- versions in use this week
SELECT app, SUM(week) FROM ping_day WHERE day >= '2026-11-30' GROUP BY app ORDER BY 2 DESC;
-- interface language, and what systems want that RimArcho does not have
SELECT lang, SUM(week) FROM ping_day WHERE day >= '2026-11-30' GROUP BY lang;
SELECT sys_lang, SUM(week) FROM ping_day WHERE day >= '2026-11-30' AND lang = 'en' AND lang_auto = 1 GROUP BY sys_lang;
-- game versions
SELECT games, SUM(week) FROM ping_day WHERE day >= '2026-11-30' GROUP BY games;
```

A week's split by version is by the version of the week's first ping; an install that updated mid-week counts under its old version for that week. That is right for "how many run 1.1.8" only at week granularity; the daily split (`SUM(pings)` for one day) is exact.

### 3.6 Accuracy

The count is a lower bound of active installs that allowed it. What it misses or doubles, and how to see each:

| Effect | Direction | Size, and how to check |
| --- | --- | --- |
| `updates.auto off` or `usage.ping` off or never chosen | miss | Unknown. Compare WAU with a release's first-week self-update downloads (`.sha256` counts, §1) and with Monitor subscriptions. |
| Relay unreachable (mainland China without a proxy, §3.7) | miss, biased by language | Possibly large for `zh-CN`; accepted (§3.7), read `zh-CN` shares as lower bounds. |
| Offline for a whole UTC day | miss that day | Small; WAU is not affected unless offline all week. |
| Clock off by a day, or a ping at 23:59 local vs UTC | double at most once | Negligible. |
| Copied data folder | double | Rare. |
| New data folder (reinstall without the old folder) | `first` too high | `gap: first` overstates new installs a little. |
| Carrier-grade NAT over `PING_PER_IP_DAY` | miss | `capped` counts them; raise the cap if it is not near zero. |
| Fake pings | inflate | Per-IP cap; a botnet can inflate anyway, as it could with IDs. Watch for a version or language that jumps without a release. |

### 3.7 Reachability from mainland China

The relay is at `rimarcho-feedback.toumanlin.workers.dev`. `*.workers.dev` is commonly reported as blocked or DNS-polluted in mainland China, and 0 of the relay's 38 issues contain any Chinese text while RimArcho ships a Chinese README, Chinese interface and a Lanzou channel for Chinese players. If the relay is unreachable there, the count would show few `zh-CN` installs, which is the opposite of the truth and exactly the number the maintainer wants. **Decided (2026-12-05): not a release concern.** The relay stays on `workers.dev`; no custom domain and no test from a mainland network before release. Mainland players without a proxy may go uncounted, so the language split is read with that in mind: `zh-CN` (and `sys_lang` `zh-Hans`) shares are lower bounds, and a report of them says "mainland China may be undercounted (relay on workers.dev)". If the question ever matters, the options were a test of `GET /requests` from a mainland network and a custom-domain route for the Worker.

## 4. Consent

### 4.1 Decision

The rule: **nothing is sent until the player has seen the choice on screen.**

- **New installs**: a third row in the first-run guide's "while you wait" section (16 §2.15), beside "check for updates" and "Archo Monitor", shown on like them (decided, §8 Q1), with "what is sent" opening the exact record. Passing step 2 records what the switch showed (`usage.ping on:<PingSet>` or `off`). A guide left before step 2 records nothing, which counts as not chosen.
- **Existing installs** (anyone updating from 1.1.9 or earlier, whose `usage.ping` is not set): one quiet card, once (§4.2). Until answered, nothing is sent. Closing the card is not an answer: it is not shown again, and the Settings row says "not chosen".
- **Settings › About › RimArcho**: a row to change it at any time, with "last sent" and "what is sent".
- **Scope of the yes**: as for slow-check timings (16 §2.14 "always holds only for the kinds of data it was given for"), `on` is stored as `on:<PingSet>`. A version that sends a new kind of data raises `feedback.PingSet`; then the stored yes reads as not chosen, nothing is sent, and the one-time card asks again, once, naming what is new. A stored `off` is final until the player changes it: a no is never asked again.
- **Who may say yes**: only the player. `config set usage.ping on` refuses the `mcp` origin and an inherited agent origin (as `workshop vote` refuses agents, 13 §1.2); `off` is always accepted.
- **Legal footing**: a switch shown on is not consent in the GDPR sense (pre-ticked boxes, CJEU Planet49). The design relies instead on the record carrying no identifier and the IP being used only transiently for the limit, with the choice in plain sight. The maintainer chose the row on (§8 Q1); starting it off would be a one-word change.

Why not plain opt-in everywhere: the slow-check prompt shows that a well-placed ask gets answers, but a default-off row in a guide is rarely touched, and the count would then measure who flips switches rather than who plays. Why not on silently for existing installs: they never saw it, which breaks the rule above.

### 4.2 Text

English is the source; the Chinese is a suggestion for the `zh-CN` table.

**First-run guide row** (third row of "while you wait"):

- Title: "daily usage count" (`每日使用计数`)
- Line: "Once a day, tells the author which version and language this copy uses. No ID, no Mods, no paths." (`每天一次，告诉作者这份 RimArcho 的版本和语言。不含编号、Mod 和路径。`)
- Link: "what is sent" (`发送的内容`)

**One-time card** (existing installs; bottom-right, as the slow-check card: a status, not a dialog, never takes focus):

- "Count this copy of RimArcho?" (`统计这份 RimArcho 吗？`)
- "Once a day while it is open, RimArcho would send its version, interface and system language, Windows version and game versions to the author. No ID, no Mod list, no paths. Your IP address is used only for a daily limit and not kept." (`打开时每天一次，发送版本、界面和系统语言、Windows 版本和游戏版本给作者。不含编号、Mod 列表和路径。IP 地址只用于每日限额，不保存。`)
- Buttons: "count it" (`算上`), "no thanks" (`不用了`), "what is sent" (`发送的内容`); the close button is "decide later in Settings" on hover (`以后在设置里决定`). "count it" and "no thanks" have equal weight: neither is the primary button.
- After a `PingSet` change, for those who had said yes, the first sentence is "RimArcho's usage count now also sends <new kinds>. Keep counting?" (`RimArcho 的使用计数现在还会发送<新增内容>。继续统计吗？`).
- When: the first window start after the update, after the first A01 cycle, only when `updates.auto` is on (otherwise nothing would be sent anyway, and asking is noise). Never during the first-run guide. TUI: the same text as a panel, `enter` count it, `n` no thanks, `esc` later; it never replaces a panel the player has open (as "slow check").

**Settings row** (About › RimArcho, after "automatically check for updates"):

- "daily usage count": on / off, or "not chosen" (`未选择`) as a muted value with on / off beside it.
- Description: "Once a day while RimArcho is open: version, interface and system language, system, game versions. No ID. Needs automatic checks." plus "last sent 12-05" or "not sent yet". With `updates.auto` off: "nothing is sent while automatic checks are off".
- "what is sent" opens the preview.

**Preview** ("what is sent", every surface): the exact JSON the next ping would carry, one field to a line, in a monospaced selectable block (`Ping.Body`), followed by: "sent to rimarcho-feedback.toumanlin.workers.dev/ping with the header RimArcho/<version>; the relay sees your IP address, uses it only to allow at most 50 a day from one address, and keeps only the day's totals." The window sends exactly the previewed bytes (as for timings); the preview is rebuilt when the language or Game Configs change.

## 5. Spec and document changes

Exact wording to add, by section. Placeholders: `A17` is the next unused row number of 16 §2.16.1 (A16 is taken; A04, A05, A09, A12 and A13 are gaps from removed rows and are better left unused).

**02 §1, network list** (the bullet "Network access is limited to…"): after "sending a feedback report through the feedback relay (16 §2.14)," insert:

> sending the daily usage count to the feedback relay when automatic checks are on and the player chose it (16 §2.14 "Usage count"),

While there: that bullet does not list the feedback-reply check, the slow-check timings or Archo Monitor's anonymous fetch, which the code does (16 §2.14, 19 §6). That is a spec gap independent of this design.

**02 §1, file write table**, the automatic-checks row: add `usage:ping` to the SQLite meta keys, and to its rule: "`usage:ping` holds only the days of the first and last successful count and today's failed tries; no identifier".

**13 §4.1, settings keys** (the `config set` key list): after `feedback.timings …`, insert:

> `usage.ping on|off` (send the daily usage count, 16 §2.14 "Usage count"; `on` is stored with the kinds of data it was given for and reads as not chosen when a version sends more; refused from MCP and inherited agent origins, `off` always accepted)

**16 §2.14, table**, About › RimArcho, a row after "automatically check for updates":

> | | "daily usage count": on / off, or "not chosen" muted until the player picks. The description says what is sent, that there is no ID, that it needs automatic checks, and the last day sent ("last sent 12-05", "not sent yet"); with `updates.auto` off, "nothing is sent while automatic checks are off". "what is sent" opens the preview. Behaviour: "Usage count" below. | `config set usage.ping on\|off` |

**16 §2.14, a bullet after "Slow checks"**:

> - **Usage count** (`feedback.Ping`, `feedback.SendPing`, `App.usagePing`; GUI `API.UsageChoice` and `js/usagecard.js`; TUI `offerUsage`): once a UTC day, the window or the interactive TUI sends one record to the relay's `POST /ping` (`feedback.PingURL`, beside `/report`): RimArcho's version and whether it is a prerelease, the surface (`gui`, `tui`), the OS (`windows-10`, `windows-11`, `windows-other`, `linux`, `other`), the interface language and whether it follows the system, the system's language (primary subtag; script for Chinese), the distinct major.minor versions of the Game Configs' games (at most 4), the days since the last count (`first`, `1`, `2-7`, `8-30`, `31+`) and whether it is the first of its ISO week and of its month. Nothing else: no identifier, path, Mod, plan, account or hardware. Development builds never send.
>   - It is the automatic category `ping` (§2.16.1 A17): only with `updates.auto` on, `usage.ping` on with the current `feedback.PingSet`, and a relay address. The CLI, MCP and child processes never send.
>   - Nothing is sent until the player chose: the first-run guide's "daily usage count" row (§2.15), or, for an install that has never chosen, one card after the first automatic cycle with `updates.auto` on: "Count this copy of RimArcho?", "count it", "no thanks", "what is sent", equal weight. Closing it is not a choice and it does not come back; Settings says "not chosen". `usage.ping` is stored as `on:<PingSet>` or `off`; an `on` with another number reads as not chosen and the card comes once more, naming what is new. `off` is never asked about again.
>   - "what is sent" shows the exact next record and the relay's address, and says that the relay uses the IP only for its daily limit and keeps only the day's totals; the window sends the previewed bytes.
>   - Failures are silent: a network error or 5xx tries again after an hour, at most 3 times a day; any other answer ends the day. Raise `PingSet` when a new kind of data is sent; `TestPingSetFields` lists every field.

**16 §2.15, "while you wait"**: replace "two rows" with "three rows" and after the Archo Monitor row add:

> and **"daily usage count"** (once a day, the version and languages, no ID; "what is sent" opens the record; `usage.ping`, §2.14 "Usage count"), shown on. Unlike the other two, it is written when step 2's "next" is pressed, as the switch shows it; a guide left earlier leaves it not chosen.

**16 §2.16, automatic checks**: after the line on RimArcho version checks, add "The daily usage count: §2.14 'Usage count'."

**16 §2.16.1, table, new row A17**, and "the five automatic-check categories share `updates.auto`" becomes "six … (the usage count also needs `usage.ping`; it ignores `updates.interval`)":

> | A17 Daily usage count (ping) | A01 checks when due: the last successful count was on an earlier UTC day. Development builds do not send. | Once a UTC day; after a failure, again after 1 hour, at most 3 tries a day. Timeout 10 s. Not scaled by `updates.interval`. | `updates.auto`, `usage.ping` | GUI / TUI | Yes, the feedback relay | `app/usageping.go:usagePing`; `feedback/ping.go:SendPing` | 16 §2.14 |

**17 §2, code structure**, `feedback/` line: "Feedback: issue body, prefilled links, relay submission, slow-check timings and the usage count (16 §2.14)".

**17 §2.2, network**: "Not covered: … the feedback relay's host" becomes "the feedback relay's host, except the usage count, which uses the proxy setting so that players who need a proxy are counted".

**17 §5, releases** (the relay bullet): add "and before a release that raises `feedback.PingSet`, redeploy the relay with the new field in `cleanPing`; an older one counts the record without it."

**feedback-relay/README.md** (not a spec; the relay's own documentation): a "Usage count" bullet under "What it does": `POST /ping`, the fields kept, the D1 database `USAGE` and table `ping_day`, the limit `PING_PER_IP_DAY`, the `capped` column, `PING` to turn the route off; a deployment step (`npx wrangler d1 create rimarcho-usage`, the binding in `wrangler.toml`, the `CREATE TABLE`); and the queries of §3.5 under "Routine operations".

**README.md and README.zh-CN.md**, "What goes over the network": the maintainer writes these (they are the maintainer's own words to players), so here are the facts they need, not text: the opening "RimArcho sends nothing to its author except a feedback report you send" stops being true; a row in the "By itself" table: the daily usage count, to the feedback relay, the fields of §3.2, turned off by `usage.ping off`.

**CHANGELOG.md**, at implementation: one line under the release.

**UserGuide/release-vm-tests**: a row (§9).

No change to 01 (scope) beyond adding the usage count to 01 §4 while it is a design.

## 6. Room for later uploads

The translation-pack study (`docs/research/2026-12-04_translation-pack-detection.md` §6.2, on branch `claude/zh-pack-study-3e754b`) wants consented uploads of public facts: (pack Workshop ID, target Workshop ID, language folder), and later packageId ↔ Workshop ID pairs. This design leaves room without designing it:

- **Envelope**: every record has `kind` and `format`. Fact uploads would be `kind: "facts"` on their own route (`POST /facts`), with their own switch, `PingSet`-style number and preview. `/ping` refuses any other kind.
- **Separation**: the ping must never travel with, or share anything with, a fact upload: no common request, no shared token, no ID in either. Otherwise the facts an install uploads (which say what it has installed) become linkable to its daily count.
- **Distinct uploads without an ID**: the study's open point ("counting distinct uploads without an identifier needs a design of its own"). The per-sender daily hash and `SendGate` here are the building blocks: the relay can count a pair once per sender per day without keeping the sender, and the weekly build's floor (5 distinct uploads) would then be 5 sender-days.
- **Storage**: facts are public and wanted as rows, so they belong in their own D1 table, not in `ping_day`.

## 7. Cost

Cloudflare's free-plan limits as I know them (to be re-read on Cloudflare's pricing pages before deploying): Workers 100,000 requests a day (shared with the existing relay routes); Durable Objects (SQLite) 100,000 requests a day; D1 100,000 rows written and 5 million rows read a day, 5 GB stored.

Per ping: 1 Worker request, 1 Durable Object request (`SendGate`), 1 D1 row written (the upsert; reads are a handful).

| Daily pings | Worker requests (with today's relay load, a few hundred) | D1 rows written | Free plan |
| ---: | ---: | ---: | --- |
| 2,000 (about today's GitHub-updating base) | ~2,500 | 2,000 | 2.5% |
| 10,000 | ~10,500 | 10,000 | 10% |
| 50,000 | ~50,500 | 50,000 | 50%; time to watch |

Storage: under 40 MB a year (§3.5). The first plan that removes the daily ceilings is Workers Paid, 5 USD a month, with D1 and Durable Object allowances far above these numbers. Expected cost: **0** until about 50,000 daily installs.

Client cost: one HTTPS request a day, under 1 KB each way; no new process, no disk write beyond one meta row.

Maintenance: one table, one route of about 80 lines in `worker.mjs` with tests in `worker.test.mjs`, a deploy step, and the relay redeploy when `PingSet` grows.

## 8. Open questions

1. **Guide row on or off by default?** Decided 2026-12-05: on, keeping the rule "nothing sent until seen" (§4.1): a guide left before step 2 and an existing install that has not answered the card send nothing.
2. **China reachability** (§3.7): decided 2026-12-05: not a release concern. No custom domain, no pre-release test from a mainland network; mainland players may be undercounted, and the language split is read with that in mind.
3. **Retention cohorts**: not provided. If wanted later, a weekly-rotating random ID is the smallest addition; it would raise `PingSet` and ask again.
4. **TUI**: decided 2026-12-05: the interactive TUI sends too (`tui` stays among the sending surfaces, §3.3).
5. **`PING_PER_IP_DAY` = 50**: a guess for internet cafés and campus NAT. Watch `capped` for the first weeks.
6. **Prereleases**: counted, marked `prerelease`. They could also be left out entirely.
7. **Older versions**: 1.1.9 and earlier never send; the first weeks show only the new release. Compare against that release's downloads, not against all installs.
8. **Should the relay drop combinations with very few installs from long-term storage** (for example, roll rows older than 90 days up to app × lang × os)? Not needed for privacy, since rows hold only sums, but it keeps the table small.

## 9. Checks when it is built

- Go: `feedback.Ping` fields and patterns, `TestPingSetFields` (adding a field fails until `PingSet` is decided), flags across week and month boundaries and after offline days, no ping from `cli`, `mcp` or an inherited agent origin, nothing before a choice, the card once, `off` never re-asked, the preview equal to the bytes sent (`httptest` relay).
- Relay: `worker.test.mjs` for `cleanPing` (unknown values become `other`, unknown fields dropped, bad `app` refused), the gate without a minute rule, `capped`, the upsert, 404 with `PING` off.
- VM (`UserGuide/release-vm-tests`): a fresh home passes the guide with the row on and sends one ping to a local sink (`RIMARCHO_USAGE_PING` pointing at a guest-loopback server, as the update rehearsal's release server); an updated home shows the card once; `updates.auto off` sends nothing. VM homes must never reach the real `/ping`: the VM scripts set `RIMARCHO_USAGE_PING` (to the sink, or `off`) in every guest, or VM rounds will be counted as players.
- Interface: before/after screenshots of the guide's "while you wait", the card, the Settings row in its three states and the preview, on the memprobe host (AGENTS.md).

## 10. Decision: a random install ID (2026-12-06)

The user chose option B over §3.1: every install has a random ID, sent with the daily count and with the shared Mod facts (part 2). It is a version 4 UUID from `crypto/rand`, made the first time it is shown or sent and stored in meta `usage:id`; nothing about the computer, the player, an account or a path goes into it.

**What it enables.** The relay counts distinct IDs, so daily, weekly and monthly active installs come straight from `COUNT(DISTINCT id)` without the client's flags; and **retention cohorts**: of the installs first seen in a week, how many are still active N weeks later (the query is in feedback-relay/README.md). It also counts distinct uploaders of a shared fact (part 2) without keeping an IP hash.

**What it obliges, and how each is met.** With an ID every stored record is pseudonymous personal data (GDPR Recital 30), so:

| Obligation | Implementation |
| --- | --- |
| Say plainly what the ID is and is not | The guide row, the one-time card, the Settings row and the preview say it is random, made on this computer, not the Steam account, the computer or the player's name, and how long it is kept (16 §2.14 "Usage count"; texts in all bundled languages) |
| Let the player cut the link | "reset my ID" / `archo usage reset-id`: a new ID; the old one's records are no longer linked to the install and expire |
| Answer "what do you hold about me" | "what the relay holds" / `archo usage held` → `POST /mine {id}`: each stored day as one line, the first and last day, the shared facts, the retention period. Whoever has the ID can ask; it exists only in that install's database |
| Delete on request | "delete my data" / `archo usage forget` → `POST /forget {id}`: every row under the ID is deleted at once (rolled-up totals hold no ID); then the install takes a new ID |
| A stated retention period | **180 days**: long enough for half-year cohorts and to compare a release with the one before, short enough that a stopped install leaves nothing after half a year. A daily cron rolls older days into `ping_day` totals without IDs and deletes their rows (`retire`) |
| Never store the IP | Unchanged: the IP is hashed with the day for the rate limit only, in a Durable Object that deletes itself after two days; no table has an IP or sender column (tested) |

**Abuse.** As §2 said, an ID does not make counts trustworthy: anyone can mint IDs. The per-address cap stays (50 a day); counts over it are kept only as an ID-less `capped` total.

**What is not done.** The relay is not deployed; the user decides that (feedback-relay/README.md step 9). The privacy text in README.md and README.zh-CN.md ("RimArcho sends nothing to its author except a feedback report you send") is the user's to rewrite: it is no longer true once a player says yes.

### 10.1 Shared Mod facts under the same ID (built 2026-12-05)

Part 2 of the brief uses the same relay and ID with a separate yes (`facts.share`, never on by default, no card): 16 §2.14 "Shared Mod facts", 16 §2.16.1 A18, feedback-relay/README.md "Shared Mod facts". Because facts go under the persistent ID, the relay learns, over time, which of the uploaded items an install has: only items steamDB lacks or maps elsewhere and sure translation packs, at most 5 a day, each once. The Settings text says so. Weekly, the corpus exports per-fact counts (`COUNT(DISTINCT id)`, never the IDs) and `RimArcho-corpus/scripts/facts.py` checks each against the item itself; checked facts ride in the Corpus bundle's `facts`, which the program carries but does not read yet: using them belongs with steamDB's packageId lookups and translation-pack detection (internal/langpack), which another session owns.
