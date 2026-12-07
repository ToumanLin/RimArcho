// Wave-3 guards for 16 §2.9 (Updates) and §2.10 / §2.11 rules that earlier verifiers left
// unchecked; synthetic data only.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

async function rule1629w3rSubs(overrides = {}) {
  const doc = new Element("html"), screen = new Element("div");
  screen.id = "screen"; doc.append(screen);
  doc.dispatchEvent = () => {};
  const el = (tag, cls = "", text = "") => {
    const n = new Element(tag, cls, text);
    n.focus = () => { doc.activeElement = n; n.onfocus?.(); };
    return n;
  };
  const data = {
    summary: { line: "checked 1 source", title: "checked 1 source", failures: 0 },
    sources: [{ key: "git", name: "Git", count: 1, result: "everything is up to date" }],
    pending: [{ id: "pending-copy", ref: "#pending", name: "Waiting", kind: "git", source: "Git", installed: "old", available: "new", inPlan: true }],
    gone: [{ id: "gone-copy", ref: "#gone", name: "Removed", inPlan: true }],
    history: { rows: [{ mod: "Done", text: "updated", id: "done-copy" }], older: [] },
    ...overrides,
  };
  const api = { SubscriptionsPage: async () => data, CheckSubscriptionSource: async () => "queued", LibraryPreview: async () => ({ apply: true, lines: [] }) };
  const button = (label, key, fn, cls = "") => { const b = el("button", "btn " + cls, label); b.onclick = () => fn(); return b; };
  const mod = await loadModules("./subscriptions.js", {
    "./state.js": { S: { screen: "changes", screenSeq: 1 }, $: s => doc.querySelector(s), el, api, T: s => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, say() {}, errText: e => e.message },
    "./fields.js": { pathContent() {} }, "./popups.js": { confirm() {} },
    "./icons.js": { icon: {} }, "./separator.js": { wireSeparator() {} },
    "./subscribe.js": { addForm() {}, pageUpdate() {} },
  }, { document: doc, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } }, CSS: { escape: s => s } });
  mod.initSubscriptions({ renderHints() {}, renderWhere() {} }, {
    beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }),
    page: () => el("div"), area() {}, button, act: label => el("button", "", label), seg: () => el("div"),
  });
  await mod.changes();
  return { screen, mod, key: k => mod.changesKey(event(k, { target: screen.querySelector(".subs-list") })) };
}

// 16 §2.9: the Updates list shows waiting updates first, removed Workshop copies next and
// completed changes last.
test("rule16-29w3r: Updates lists waiting, then won't update any more, then already updated", async () => {
  const h = await rule1629w3rSubs();
  const heads = h.screen.querySelectorAll(".subs-list .subs-h h3").map((x) => x.textContent.replace(/\d+$/, ""));
  assert.deepEqual(heads.slice(0, 3), ["waiting for you to update", "won't update any more", "already updated"]);
  const keys = h.screen.querySelectorAll(".subs-list [data-key]").map((x) => x.dataset.key);
  assert.ok(keys.indexOf("p:#pending") < keys.indexOf("gone:gone-copy"), keys.join(" "));
});

async function rule1629w3rSubscribe(page) {
  const calls = [];
  const el = (tag, cls, text) => {
    const e = new Element(tag, cls, text);
    e.value = ""; e.checked = false;
    e.prepend = (n) => e.insertBefore(n, e.firstChild);
    return e;
  };
  const api = {
    SubscriptionPage: async () => page,
    SubscribePreview: async (r) => { calls.push(["preview", JSON.parse(JSON.stringify(r))]); return { apply: true, lines: ["dry run"] }; },
    Subscribe: async (r) => { calls.push(["subscribe", r]); return "queued"; },
  };
  const mod = await loadModules("./subscribe.js", {
    "./state.js": { el, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say() {} },
    "./popups.js": { confirm() {} },
  }, { URL, setTimeout, clearTimeout, document: { dispatchEvent() {} }, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } } });
  const form = mod.addForm({ back() {}, done() {} });
  form.setText("https://example.invalid/mods/colony");
  for (let i = 0; i < 4; i++) await flush();
  const opts = form.el.querySelectorAll(".opt");
  return { calls, on: opts.filter((o) => o.className.includes("on")).map((o) => o.querySelector(".nm")?.textContent), names: opts.map((o) => o.querySelector(".nm")?.textContent) };
}

// 16 §2.9: another webpage with one main repository defaults to subscribing with Git; with
// several repositories and none named main it offers only downloaded files.
test("rule16-29w3r: a page defaults to Git only for one main repository", async () => {
  const one = await rule1629w3rSubscribe({ Name: "One", Repos: ["https://github.com/a/one"] });
  assert.deepEqual(one.on, ["subscribe with Git: https://github.com/a/one"]);
  const two = await rule1629w3rSubscribe({ Name: "Two", Repos: ["https://github.com/a/one", "https://github.com/a/two"] });
  assert.deepEqual(two.on, ["use downloaded files"]);
  assert.ok(!two.names.some((n) => n.startsWith("subscribe with Git")), two.names.join(" | "));
  assert.ok(!two.calls.some((c) => c[1]?.git), "no Git preview");
});
