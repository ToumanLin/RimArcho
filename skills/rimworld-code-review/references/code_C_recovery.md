# C · Recovery

## C-07 · Where does progress stop?

Inspect inner loops independently, iterator state, recursion, retries and deferred queues. Check individual starvation even when the queue drains on average.

- Bad if all candidates can fail: `while (!Accept(Pick())) { }`
- Better if bounded failure is allowed: `for (int i = 0; i < limit; i++) if (Accept(Pick())) return true; return false;`

A random chance of progress gives no hard bound. Distinguish persistent failure from a possible long run. Check what happens next tick after failure.

## C-08 · What survives failure?

Inspect exceptions and observers between mutations. Check cleanup and recovery even if errors are logged.

- Bad if Build can throw before commit: `current = null; current = Build();`
- Better when Build is isolated: `var next = Build(); current = next;`

Calling external code during Build may still expose partial state.

## C-09 · Can effects repeat?

Trace duplicate delivery, re-entry and retry after payment even without loops or catch blocks.

- Bad for a once-per-quest reward with repeat delivery: `points += 100;`
- Better for serialized callbacks with an existing durable ledger and infallible increment: `if (paid.Add(questId)) points += 100;`

Verify stable identity, ledger lifetime and save consistency. If payment can fail after marking, inspect lost rewards too. An event name alone cannot establish duplicate delivery.

If attempts hold reservations, check release (B). If retries replay patches, check effects committed before the original throws (D).
