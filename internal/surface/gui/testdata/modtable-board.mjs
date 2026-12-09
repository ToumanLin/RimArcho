// Run by TestRule16ModTablePageColumnsMatchGo (boardwire_test.go), not a suite of its own:
// reads the boards and table replies Go wrote to MODTABLE_FIXTURE, builds each board's
// columns with the page's modtable.js and prints them as JSON.
import { readFileSync } from "node:fs";
import { loadModules } from "./dom.mjs";

const cases = JSON.parse(readFileSync(process.env.MODTABLE_FIXTURE, "utf8"));
const m = await loadModules("./modtable.js", { "./api.js": { api: {} } });
const out = [];
for (const c of cases) {
  for (const r of c.tables) m.applyTable(r);
  const cols = m.columns(c.board);
  const ids = cols[0].map((it) => it.id);
  out.push({
    cols: cols.map((col) => col.map((it) => ({ id: it.id || "", ref: it.ref || "", name: it.name, pos: it.pos || 0, unsaved: !!it.unsaved, missing: !!it.missing, under: !!(it.pack && it.pack.under), tags: it.tags || [] }))),
    hashOK: ids.length === c.board.disN && m.fnv1a(ids) === c.board.dis,
    stamp: m.tableStamp(),
  });
}
process.stdout.write(JSON.stringify(out));
