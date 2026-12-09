// reasonMap: each row's reasons (badgepop.js) from view.ReasonMap's form, each distinct
// reason once in list and a row's as indexes into it (at); a plain map passes as it is.
// The rows share the reason objects: one Mod that 600 others need is one reason, not 600
// (18 §2 "Common operations").
export function reasonMap(r) {
  if (!r) return {};
  if (!Array.isArray(r.list) || !r.at) return r;
  const out = {};
  for (const k in r.at) out[k] = r.at[k].map((i) => r.list[i]);
  return out;
}
