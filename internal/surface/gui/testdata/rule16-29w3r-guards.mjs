// Wave-3 guards for 16 §2.9 (Updates) and §2.10 / §2.11 rules that earlier verifiers left
// unchecked; synthetic data only.
import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush, sourceFunctions } from "./dom.mjs";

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
    summary: { line: "1 source checked", title: "1 source checked", failures: 0 },
    sources: [{ key: "git", name: "Git", count: 1, result: "Everything is up to date" }],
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
    page: () => el("div"), area() {}, button, act: label => el("button", "", label), ...sourceFunctions("screens.js", ["seg", "setSeg"], { el, requestAnimationFrame() {}, slideThumb() {} }),
  });
  await mod.changes();
  return { screen, mod, key: k => mod.changesKey(event(k, { target: screen.querySelector(".subs-list") })) };
}

// 16 §2.9: manual updates and observed changes have distinct lists and actions.
test("rule16-29w3r: Changes shows removed copies and completed updates, never Update all", async () => {
  const h = await rule1629w3rSubs();
  const heads = () => h.screen.querySelectorAll(".subs-list .subs-h h3").map(x => x.textContent.replace(/\d+$/, ""));
  assert.deepEqual(heads(), ["Waiting for you to update"]);
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  assert.deepEqual(heads(), ["Won't update any more", "Changes"]);
  assert.equal(h.screen.querySelector(".subs-checks"), null);
  assert.ok(!h.mod.changesHints().some(x => x.key === "U"));
});

test("Changes counts new Mods too", async () => {
  const h = await rule1629w3rSubs({ history: { rows: [{ mod: "Done", text: "updated", id: "done-copy" }], arrivals: { text: "2 new mods", rows: [{ mod: "A" }, { mod: "B" }] }, older: [] } });
  h.screen.querySelectorAll(".subs-modes button")[1].onclick();
  assert.equal(h.screen.querySelectorAll(".subs-list .subs-h h3").at(-1).textContent, "Changes3");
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
  assert.deepEqual(one.on, ["Subscribe with Git: https://github.com/a/one"]);
  const two = await rule1629w3rSubscribe({ Name: "Two", Repos: ["https://github.com/a/one", "https://github.com/a/two"] });
  assert.deepEqual(two.on, ["Use downloaded files"]);
  assert.ok(!two.names.some((n) => n.startsWith("subscribe with Git")), two.names.join(" | "));
  assert.ok(!two.calls.some((c) => c[1]?.git), "no Git preview");
});
