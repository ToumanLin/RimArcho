# E · Changes

## E-12 · Does the contract survive?

Compare required outputs and side effects. Treat changes in order, timing, random draws or failure handling as regressions only when they break a contract or required observable behavior.

- Bad when every eligible turret must update: `foreach (var gun in eligible.Take(1)) Refresh(gun);`
- Better for a stable snapshot: `foreach (var gun in eligible) Refresh(gun);`

Test zero, one and multiple distinct eligible targets. Check which received effects, including delayed work. Reduced coverage is a regression even when faster.

## E-13 · Is total cost lower?

Include construction, invalidation, allocation, cleanup, synchronization and later ticks. Use the same workload and independent controls for whole-frame claims.

- Bad evidence for net savings: `Measure(Enqueue);`
- Better for an isolated synchronous benchmark: `Measure(() => { Enqueue(); DrainAll(); });`

For live queues observe natural drain and backlog without forcing execution. Report reliability, functional equivalence and cost separately. Invalid samples leave cost inconclusive. A cheaper measured window with unknown behavior means cost reduced in that window, function unverified. Missing follow-up leaves net gain open. Confirm only within reliable, equivalent, fully observed scope.

Follow only the mechanisms the change affects or bypasses in A–D.
