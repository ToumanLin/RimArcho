# B · State

## B-04 · Why retain it?

Compare actual reuse with construction, ownership, invalidation and release costs.

- Bad for a single synchronous consumer: `static List<Row> last; ... last = Build(); Draw(last);`
- Better if no later reader needs it: `Draw(Build());`

Keeping bounded capacity for frequent reuse can be cheaper than shrinking and reallocating. Separate retained objects from spare capacity.

## B-05 · Who cleans up, and when?

Trace entity, map, game and process boundaries including reload, new game and event unsubscription. Verify the same field, reachable hook, condition and scope.

- Bad as the only session reset: `cache.Remove(lastId);`
- Better for an exclusively session-owned dictionary at a verified session boundary: `cache.Clear();`

Per-object removal may suffice under a proven lifecycle. An unused Clear method, partial array clear, copied dictionary or manager name cannot prove release. Preserve state belonging to other live owners. Check stale references after map removal and shared definition changes across sessions. For saved state verify restoration order before first use.

## B-06 · Can requests collide or go stale?

List result inputs, inspect writes and trace derived caches through invalidation. Include patch writers. Mark inaccessible writers as gaps.

- Bad when range varies: `answers[gunId] = Find(gunId, range);`
- Better for one fixed snapshot: `answers[(gunId, range)] = Find(gunId, range);`

Test two ranges yielding different answers and a later target move with the same key. Clearing the source list alone may leave derived answers stale. Avoid splitting identical calculations when output ownership alone differs.

If temporary entries survive across steps, check cancellation, failure and re-entry (C).
