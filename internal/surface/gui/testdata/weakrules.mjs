import assert from "node:assert/strict";
import { test } from "node:test";
import { loadModules, Element, flush } from "./dom.mjs";

// GitHub #82: the weaker order preferences one by one, each with who asks, why weaker, what
// making it the player's rule costs, and the button that does; a rule added redraws the
// panel from the service and tells the page.
test("weak rules: each row explains itself, its cost, and makes it the player's rule", async () => {
  const el = (tag, cls = "", text = "") => { const e = new Element(tag); e.className = cls; e.text = text; return e; };
  const holder = new Element("div");
  const calls = [];
  let raised = false;
  const rule = (over) => ({ key: "a>b", text: "B should load after A", content: [{ text: "B", id: "b" }, { text: " should load after " }, { text: "A", id: "a" }],
    source: "B asks for it (loadAfter)", why: "Shared logs: 1.14×", met: true, breaks: [], raise: { kind: "raise-rule", label: "Make it my rule", refs: ["b", "a"] }, ...over });
  const api = {
    WeakRules: async (keys) => { calls.push(["rules", keys]); return { rules: raised ? [rule({ raised: true, raise: null })] :
      [rule(), rule({ key: "c>d", text: "D should load after C", met: false, breaks: ["C should load after D · dependency"], breaksContent: [[{ text: "C should load after D · dependency" }]] })] }; },
    DoAction: async (a) => { calls.push(["do", a.kind, a.refs]); raised = true; return "Added"; },
  };
  const said = [];
  let changed = 0;
  const m = await loadModules("./weakrules.js", {
    "./state.js": { api, el, T: (s) => s, Tf: (f, ...a) => { let i = 0; return f.replace(/%[sd]/g, () => String(a[i++])); }, say: (k, t) => said.push([k, t]), errText: String },
    "./needtext.js": { needText: (tag, cls, text) => el(tag, cls, text), needParts: (it) => { const u = el("ul", "parts"); it.parts.forEach((p) => u.append(el("li", "", p))); return u; } },
    "./popups.js": { panel: (title, body) => holder.append(el("div", "ttl", title), body), close: () => {} },
  });
  m.showWeakRules(["a>b", "c>d"], () => changed++, "Sorted · 2 moved");
  await flush(); await flush();
  assert.equal(JSON.stringify(calls[0]), JSON.stringify(["rules", ["a>b", "c>d"]]));
  const rows = holder.querySelectorAll(".weak-rule");
  assert.equal(rows.length, 2);
  const t0 = rows[0].textContent, t1 = rows[1].textContent;
  for (const w of ["B should load after A", "B asks for it (loadAfter)", "Shared logs: 1.14×", "Making it your rule breaks no other rule"]) assert.ok(t0.includes(w), w);
  for (const w of ["The sort gives it up", "Making it your rule makes the sort give up:", "C should load after D · dependency"]) assert.ok(t1.includes(w), w);
  assert.ok(holder.textContent.includes("Sorted · 2 moved"));
  // the button: the action, then the panel again from the service, and the page told
  const b = rows[0].querySelector("button");
  assert.equal(b.text, "Make it my rule");
  await b.onclick();
  await flush();
  assert.equal(JSON.stringify(calls[1]), JSON.stringify(["do", "raise-rule", ["b", "a"]]));
  assert.equal(said[0][0], "ok");
  assert.equal(changed, 1);
  const again = holder.querySelectorAll(".weak-rule");
  assert.equal(again.length, 1);
  assert.ok(again[0].textContent.includes("Already your rule"));
  assert.equal(again[0].querySelector("button"), null);
});
