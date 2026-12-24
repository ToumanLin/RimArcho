import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, event, flush } from "./dom.mjs";

// Prune C2 wave 3, slice B: guards for 16 §2.9 / §2.10 rules no other case held.

// the add-a-subscription page with fake services (same shape as subscribe.mjs)
async function rule1629wBSubscribe(data = null) {
  const calls = [];
  const el = (tag, cls, text) => {
    const e = new Element(tag, cls, text);
    e.value = ""; e.checked = false;
    e.prepend = (n) => e.insertBefore(n, e.firstChild);
    return e;
  };
  const api = {
    SubscribePreview: async (r) => { calls.push(["preview", r]); return { apply: true, lines: ["dry run"] }; },
    Subscribe: async () => "queued", PickFolder: async () => "", PickSubscriptionZip: async () => "",
    OpenURL: async () => {}, OpenModsFolder: async () => {}, SubscriptionFilePage: async () => "",
  };
  const deps = {
    "./state.js": { el, api, T: (s) => s, Tf: (s) => s, errText: (e) => e.message, say() {} },
    "./popups.js": { confirm() {} },
  };
  const mod = await loadModules("./subscribe.js", deps, { URL, setTimeout, clearTimeout, document: { dispatchEvent() {} }, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } } });
  const form = mod.addForm({ data, back() {}, done() {} });
  return { form, root: form.el, calls };
}

// 16 §2.9: the empty box shows three source cards (Git, LoversLab, Workshop) with an example
// and the account status; clicking a card focuses the box.
test("rule16_29wB: the empty box's three source cards focus the box when clicked", async () => {
  const h = await rule1629wBSubscribe({ sources: [{ key: "page", account: "logged in" }, { key: "steamcmd", account: "rim_player" }] });
  const tiles = h.root.querySelectorAll(".subscribe-tile");
  assert.deepEqual(tiles.map((t) => t.querySelector(".t").textContent), ["Git repository", "LoversLab", "Workshop item"]);
  assert.ok(tiles.every((t) => t.querySelector("code")?.textContent), "each card shows an example");
  // an example is plain text: read as an address it was cut at <author> beside a copy button
  assert.equal(tiles[0].querySelector("code").textContent, "https://github.com/<author>/<repository>");
  assert.equal(tiles[1].querySelector(".st").textContent, "logged in");
  assert.equal(tiles[2].querySelector(".st").textContent, "rim_player");
  const field = h.root.querySelector("input");
  let focused = 0;
  field.focus = () => { focused++; };
  for (const t of tiles) t.onclick();
  assert.equal(focused, 3, "every card focuses the box");
});
