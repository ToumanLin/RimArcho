# Crawler and impatient-player runs

Node 22+, the Phase 1a tools and a signed-in Windows desktop. Both modes launch their own real RimArcho window and send CDP input; evaluation only observes, never invokes product actions. Results, profiles, DB backups and images stay outside Git. Each run owns a fresh home; no real AppData home is opened by a test.

## Disk policy (required)

Host tests use only the generated fixture, everything under `D:/RimArcho-test`; no host real-data baselines. The runner refuses past an 1800 MiB admission limit; keep the total below 2 GiB and measure it before reporting. Never remove pre-existing `D:/vm-*` or `D:/stage-undo-*` directories. Each run kills its own process tree and deletes its own case, home, APPDATA and WebView profiles; cleanup does not follow junctions into shared content.

```powershell
$tools = 'D:/RimArcho-test/tools'
node scripts/vm/run.mjs --mode crawl --driver W --tools $tools --minutes 60 --out D:/RimArcho-test/crawl
foreach ($seed in 1..5) { node scripts/vm/run.mjs --mode walk --driver W --tools $tools --seed $seed --steps 200 --shrink false --out D:/RimArcho-test/walk }
node --test scripts/vm/*.test.mjs
go test ./...
```

## VM real content

Read `D:/VMs/PLAYER-TEST-AI-HANDOFF.md`; never print credentials. Real-data rounds start from snapshot `RimArcho-Baseline` and revert to it afterwards (evidence exported first). `-RealHome` (guest only) uses Player's own home; each run backs up `archo.db`, `config.toml` and `tasks.json` and restores them after; close any open RimArcho first (the guest script refuses otherwise). Filesystem and deployment writes are skipped; external operations stay disabled unless authorized; scenario 2 deployment switching is refused.

```powershell
pwsh scripts/vm/player-vm.ps1 -Mode crawl -Minutes 60 -Allow local -RealHome
pwsh scripts/vm/player-vm.ps1 -Mode walk -Seed 1 -SeedCount 5 -Steps 200 -Allow local -RealHome
pwsh scripts/vm/player-vm.ps1 -Mode walk -Probe -RealHome   # last-plan refusal, second-plan cancellation, subscription preview only
```

Transfer and evidence live under `D:/RimArcho-test/transfer`; no private content is uploaded or copied back.

## Coverage and reproduction

Unknown actions are never pressed; safety is checked again before each real click and key repeat; persistent actions use disposable DB branches. `trace.json`, `replay.json`, `minimal-trace.json` and `shrink.json` hold exact inputs, seed and replay command; `--shrink false` disables shrinking. `-SeedCount 5 -Seed 1` runs seeds 1–5 in one bundle (`evidence/seed-<N>`). The runner never changes guest credentials or login state. `-ReplayTrace <host-trace.json>` replays a returned trace; `-PreviousLedger <ledger.json>` diffs ledgers. Known app failures: F2 (stage-undo), F3 (saved-version checkout changes origin metadata without an undo entry).
