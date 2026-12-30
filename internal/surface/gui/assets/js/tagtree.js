// Sub-tags (07 §6.1, GitHub #84): a tag of the player's can stand under one other tag. The
// lists that group by tag (Disabled's tags view, Mod library's Tags view) put its group inside
// its parent's.

// parentsOf: the parent of every sub-tag of API.TagList's rows, by lower-case tag.
export function parentsOf(tags) {
  return new Map((tags || []).filter((t) => t.parent).map((t) => [t.tag.toLowerCase(), t.parent]));
}

// nest puts groups (by: lower-case tag → {key, tag, rows}) in the tags' order, a tag's
// sub-tags right after it; a tag order does not name comes last, most rows first. A group with
// sub-tags gets subs (theirs), own (its rows with none of them) and rows of all of them, once
// each; a sub-tag's gets up. uniq drops repeats where a row can be in several groups.
export function nest(by, order, parents, uniq = (rows) => [...new Set(rows)]) {
  for (const g of [...by.values()]) {
    const up = parents.get(g.key), k = up && up.toLowerCase();
    if (!up) continue;
    let p = by.get(k);
    if (!p) by.set(k, p = { key: k, tag: up, rows: [] });
    (p.subs ||= []).push(g);
    g.up = p;
  }
  const at = new Map(order.map((t, i) => [t.toLowerCase(), i]));
  for (const g of by.values()) {
    if (at.has(g.key)) g.tag = order[at.get(g.key)];
    if (!g.subs) continue;
    const inside = new Set(g.subs.flatMap((s) => s.rows));
    g.own = g.rows.filter((r) => !inside.has(r));
  }
  const sorted = (gs) => gs.sort((a, b) => (at.get(a.key) ?? Infinity) - (at.get(b.key) ?? Infinity) || b.rows.length - a.rows.length);
  const out = [];
  for (const g of by.values()) if (g.subs) g.rows = uniq([...sorted(g.subs).flatMap((s) => s.rows), ...g.own]);
  for (const g of sorted([...by.values()].filter((g) => !g.up))) out.push(g, ...(g.subs || []));
  return out;
}
