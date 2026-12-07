# Running Phase 1a scenarios

Crawler and seeded player modes: [players.md](players.md). Run from the repository root with Node 22+, Go, PowerShell 7 and `sqlite3` on PATH (native export cancellation also uses Windows PowerShell 5.1). Driver W needs a signed-in Windows desktop and WebView2; C and A need no desktop.

## Build outside the checkout

```powershell
$tools = 'D:/RimArcho-test/tools'
New-Item -ItemType Directory -Force $tools | Out-Null
go build -o "$tools/archo.exe" ./cmd/archo
go build -ldflags '-H windowsgui -X github.com/ToumanLin/RimArcho/internal/buildinfo.GUI=1' -o "$tools/RimArcho.exe" ./cmd/archo
go build -o "$tools/guidev.exe" ./spikes/guidev
go build -o "$tools/vmstate.exe" ./spikes/vmstate
```

Rebuild after app changes (the runner records the commit). The fixture (two game versions, synthetic Mods) cannot launch RimWorld. `vmstate --mode fixture --root <new-directory>` makes a persistent seed.

## Run the fixture

```powershell
node scripts/vm/run.mjs --scenario 1 --driver W --tools "$tools"
foreach ($driver in 'C','A','W') { foreach ($scenario in 1..4) { node scripts/vm/run.mjs --scenario $scenario --driver $driver --tools "$tools" } }
```

Each run makes a new case and prints its result directory, even on failure. `--out <dir>` keeps evidence, `--plan <name>` picks a list, `--port <port>` (or `RIMARCHO_DEVTOOLS_PORT`) the W DevTools port; an existing listener is refused. The runner kills only its own process tree. Export cancellation enters an existing filename in the native dialog, answers No, then Cancel, and verifies the sentinel bytes survived.

## Real content: VM only

Host runs are fixture-only, all output under `D:/RimArcho-test` (total < 2 GiB). In the VM, `--real-home true` uses the guest player's home with no content copy ([players.md](players.md)). Scenario 2 deployment switching is refused on the real home; `--probe true` checks refusals and the subscription preview without submitting.

## Read and compare evidence

`result.json` separates checks, functional and performance failures, timings and unsupported coverage; `functionalStatus` can pass while `status` fails a budget.

```powershell
node scripts/vm/compare.mjs <C-result-directory> <A-result-directory>
node scripts/vm/compare.mjs <A-result-directory> <W-result-directory>
```

Compare the same fixture, plan and scenario; no common checkpoints = unsupported, not success. Budgets: navigation feedback 200 ms (soft); sampling gaps over 500 ms fail; burst settling 10 s; page waits 15 s; problem publication 120 s; cold readiness 2 s / 5 s by scale. Timing baselines need five or more runs; no P95 from fewer than twenty.

## VM hook

Follow the [VM guide](README.md) for transfer, login and credentials; stage scripts, the four tools, Node and SQLite in the guest's test directory, with guest-local paths only.

```powershell
pwsh scripts/vm/vm.ps1 exec guest-phase1a.ps1 -Interactive
```

`-Interactive` (signed-in desktop) is needed for W only. Export evidence before a revert. This phase does no VM reset, online subscription or game launch.

## Regression checks

```powershell
node --test scripts/vm/cdp.test.mjs scripts/vm/navigation.test.mjs scripts/vm/lists.test.mjs
go test ./...
```
