# A · Work

## A-01 · Why the whole set?

Identify the smallest result. Look for a supplied target, changed subset or existing index. Confirm whether many owners repeat a single map decision.

- Bad when only existence matters: `targets.Where(Eligible).ToList().Count > 0`
- Better for a pure predicate: `targets.Any(Eligible)`

Early exit changes behavior if evaluation performs required side effects.

## A-02 · Why again now, and here?

Check latency, UI redraw frequency, loading, thread affinity and blocking. A forbidden scan stays forbidden even at lower frequency.

- Bad in one unchanged snapshot: `Draw(Scan()); Label(Scan().Count);`
- Better if Draw cannot mutate the result or inputs: `var rows = Scan(); Draw(rows); Label(rows.Count);`

A local arithmetic rewrite without contract impact or measured bottleneck is insufficient grounds for rejection.

## A-03 · How does it scale?

Count active owners × work per owner × frequency. Trace hidden nested calls, copies and peak bursts.

- Bad for a stable shared total: `foreach (var gun in guns) gun.Show(CountReady(guns));`
- Better if the collection is nonempty and display is read-only: `var n = CountReady(guns); foreach (var gun in guns) gun.Show(n);`

Check whether each gun actually has different range or faction filters before sharing.

If a scan maintains a cache, check pruning cost and ownership (B). If a patch expands its callers or targets, check D.
