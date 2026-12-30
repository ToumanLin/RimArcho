# PERF · Compare a concrete decision

Start from the required result, workload and tolerated delay. Keep current behavior as a baseline. Compare only viable options. Preserve safety constraints. Report correctness concerns with their evidence. PERF alone cannot certify safety.

The following are illustrative pseudocode pairs. Use only the relevant comparisons.

| Decision | Costly or misleading choice | Alternative and condition |
|---|---|---|
| P1 Search | `ScanAll().Contains(id)` | `index.Contains(id)` when an existing current index represents exactly that set |
| P2 Cadence | `EveryTick(Rebuild)` | `OnChange(Rebuild)` if all changes are signaled, latency holds and subscriptions pay off |
| P3 Copies | `Draw(rows.ToList())` | `Draw(rows)` if stable throughout consumption and no retained alias |
| P4 Sharing | `ui = fire = mutableTargets` | `ui = Snapshot(shared); fire = Validate(shared)` if freshness and ownership permit |
| P5 Retention | `buffers.Add(Build())` on each redraw forever | `ReuseOwnedBuffer()` if bounded, no outstanding readers and references expire on time |
| P6 Scale | `Estimate(oneGun)` | `Observe(activeGuns, simultaneousBursts)` including idle and peak loads |
| P7 Complexity | `Watch(Watch(cache))` to protect a one-use result | `ComputeOnceForCall()` if no later reuse justifies registration, recovery and teardown |
| P8 Net effect | `if (registered > k) Switch()` based only on registration count | `Compare(active, overlap, updates, switchCost)` before choosing a strategy |

### Mounted gun example

The UI needs stable ordering while the shot needs current eligibility. Share a candidate search only for compatible snapshots and filters. Rechecking old candidates misses newly arrived targets. Compare a fresh local search against maintaining an index, including movement, removal and reload. If one gun fires rarely, maintaining movement subscriptions for every pawn may cost more than the saved work.

Separate measured and estimated costs. Count work transferred to other owners, later ticks or memory. Report which workload changes the decision. If evidence does not distinguish options, state the missing observation. Avoid recommending new managers solely to support an unproven optimization.
