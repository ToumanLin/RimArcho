import assert from "node:assert/strict";
import { test } from "node:test";
import { Element, loadModules, flush, deferred, sourceFunctions } from "./dom.mjs";

// Guards for 16 §2.3 (Launch): home.js with its imports stubbed, environment.js, popups.js'
// memory dialog, main.js offerDirect and screens.js openScreen, each in a minimal document.

// rule1623Home: home.js with the last game line's marks stubbed and API.HomeMemory memory.
async function rule1623Home(memory = null) {
  const body = new Element("body"), app = new Element("div"), main = new Element("div"), screen = new Element("div");
  app.id = "app"; main.id = "main"; screen.id = "screen";
  body.append(app); app.append(main); main.append(screen);
  const S = { screen: "", shell: { envs: 1 }, live: { running: false, errors: 0 }, busy: {}, envSeq: 1, popup: null };
  const reads = [], runs = [], confirms = [];
  const api = {
    Home: () => { const d = deferred(); reads.push(d); return d.promise; }, HomeBackground: async () => null, Setting: async () => "",
    HomeMemory: async () => memory, PlanLoadCost: async () => ({}), PlanLoadCostMeasure: async () => null,
  };
  const el = (tag, cls = "", text = "") => new Element(tag, cls, text);
  const q = await loadModules("./home.js", {
    "./feedbacksemantics.js": { progress() {} },
    "./state.js": { S, el, api, T: (s) => s, Tf: (s, ...a) => a.reduce((t, v) => t.replace(/%[ds]/, v), s), errText: String, say() {} },
    "./screens.js": { openScreen: () => { S.screen = "home"; return screen; }, page: (name) => el("div", "page " + name), changesPlan() {}, beginPageRead: () => ({ current: () => true, finish() {}, fail(e) { throw e; } }) },
    "./packs.js": { launchPack() {} },
    "./environment.js": { withEnvironmentSwitch: async (_, run) => { await run(() => true); return true; } },
    "./motion.js": { places: () => new Map(), slideFrom() {} },
    "./popups.js": { memoryConfirm: (m, go) => confirms.push([m, go]) },
    "./selfupdate.js": { goSelfUpdate() {} },
    "./logcleanup.js": { coverageMark: () => el("span", "cov"), logSizeBadge: () => el("span", "size-badge") },
  }, {
    document: { querySelector: (s) => body.querySelector(s), querySelectorAll: (s) => body.querySelectorAll(s), activeElement: null },
    addEventListener() {}, getComputedStyle: () => ({ fontSize: "96px" }), setTimeout() {}, clearTimeout() {}, requestAnimationFrame() {},
  });
  q.initHome({ go() {}, run: async (c) => { runs.push(c); }, readNewLog: async () => true, reload: async () => {} });
  const open = async (p) => { S.screen = "home"; const r = q.home(); reads.shift().resolve(structuredClone(p)); await flush(); await flush(); await r; await flush(); await flush(); };
  return { q, S, screen, open, runs, confirms };
}

const rule1623Page = (more = {}) => ({ featured: 0, rows: [{ kind: "plan", envName: "1.6", plan: 1, name: "Main", current: true, mods: 5, level: "ok", env: "1.6  1.6.4871", page: "plan:1" }], ...more });

// 16 §2.3: a partly analysed last run adds the coverage mark to the last game line; an
// oversized Player.log puts its size badge on that line, before its arrow.
test("rule16_23: the last game line carries the coverage mark and the size badge before →", async () => {
  const h = await rule1623Home();
  await h.open(rule1623Page({ lastRun: "Main  Nov 24", lastRunErrors: 3, lastRunNotice: "only the last 200 MB were read", oversizedLogs: [{ path: "Player.log" }], oversizedSize: "1.2 GB" }));
  const row = h.screen.querySelector(".hm-last-row");
  assert.ok(row.querySelector(".hm-last-run .x .cov"), "the coverage mark follows the count");
  assert.deepEqual(row.children.map((n) => n.className), ["hm-actline hm-last-run", "size-badge", "go"]);
  assert.match(row.children[0].title, /only the last 200 MB were read/);
});

// 16 §2.3, 09 §2: memory at launch: a severe RAM estimate makes launch the red "launch with
// RAM risk" that asks first (the memory dialog); a warning makes it the yellow one that
// launches at once.
test("rule16_23: a severe RAM estimate asks before launching; a warning launches at once", async () => {
  const m = (sev) => ({ env: "1.6", plan: 1, token: "t", assessment: { estimated: true, stale: false, ramSeverity: sev } });
  const severe = await rule1623Home(m("severe"));
  await severe.open(rule1623Page());
  const go = () => severe.screen.querySelector(".hm-go");
  assert.ok(go().classList.contains("memory-severe"), go().className);
  assert.equal(go().querySelector(".title").textContent, "Launch with RAM risk");
  severe.q.homeKey({ key: "L", shiftKey: false, ctrlKey: false, altKey: false, metaKey: false, preventDefault() {} });
  await flush(); await flush();
  assert.equal(severe.confirms.length, 1, "the dialog asks");
  assert.deepEqual(severe.runs, [], "nothing launched yet");
  const warn = await rule1623Home(m("warning"));
  await warn.open(rule1623Page());
  assert.ok(warn.screen.querySelector(".hm-go").classList.contains("memory-warning"));
  warn.q.homeKey({ key: "L", shiftKey: false, ctrlKey: false, altKey: false, metaKey: false, preventDefault() {} });
  await flush(); await flush();
  assert.deepEqual(warn.runs, ["launch"]);
  assert.equal(warn.confirms.length, 0);
});

// 16 §2.3: the memory dialog shows the RAM bar, has Cancel focused (the default) and
// "Launch anyway", which launches.
test("rule16_23: the memory dialog: RAM bar, cancel by default, launch anyway", async () => {
  const app = new Element("div"), popup = new Element("div");
  app.id = "app"; popup.id = "popup"; app.append(popup);
  const S = {}, doc = { activeElement: null };
  Element.prototype.focus = function () { doc.activeElement = this; };
  Element.prototype.click = function () { this.onclick?.(); };
  const pop = await loadModules("./popups.js", {
    "./choices.js": { closeChoiceMenu() {} },
    "./fields.js": { pathContent: (n) => n, copyablePath: (n) => n },
    "./state.js": { S, $: (s) => (s === "#app" ? app : s === "#popup" ? popup : app.querySelector(s)), el: (t, c, x) => new Element(t, c, x), api: {}, Tf: (s) => s, errText: String, say() {} },
    "./command-panel.js": { buildCommandPanel() {} },
    "./membar.js": { memBars: () => new Element("div", "membars") },
  }, { document: doc, setTimeout: (fn) => fn() });
  pop.initPopups({ renderWhere() {}, renderHeads() {} });
  let launched = 0;
  pop.memoryConfirm({ needed: "12 GB", available: "8 GB", ram: { text: "RAM 12 of 8 GB" } }, () => { launched++; });
  const box = popup.querySelector(".memory-confirm") || popup;
  assert.ok(box.querySelector(".membars"), "the RAM bar");
  assert.equal(doc.activeElement?.className, "memory-cancel", "cancel is the default");
  S.popup.keys({ key: "Enter", preventDefault() {} });
  assert.equal(launched, 0, "enter on cancel launches nothing");
  pop.memoryConfirm({ needed: "12 GB", available: "8 GB", ram: { text: "RAM" } }, () => { launched++; });
  const yes = (popup.querySelector(".memory-confirm") || popup).querySelector(".go");
  assert.equal(yes.textContent, "Launch anyway");
  yes.onclick();
  await flush();
  assert.equal(launched, 1);
});

// 16 §2.3: a Steam launch refused for want of a Steam client says why and offers, once, to
// start the game directly: API.LaunchDirect (the launch method becomes direct), then launches.
test("rule16_23: no Steam: one confirmation starts the game directly", async () => {
  const said = [], asked = [], did = [];
  const scope = {
    say: (k, t) => said.push([k, t]), T: (s) => s, errText: String,
    pop: { confirm: (title, lines, yes, run) => asked.push({ title, yes, run }) },
    api: { LaunchDirect: async () => { did.push("direct"); } },
  };
  const { offerDirect } = sourceFunctions("main.js", ["offerDirect"], scope);
  offerDirect({ text: "Steam isn't running or installed." }, async () => { did.push("launch"); });
  assert.deepEqual(said[0], ["fail", "Steam isn't running or installed."]);
  assert.equal(asked.length, 1);
  assert.equal(asked[0].yes, "Start the game directly");
  await asked[0].run();
  assert.deepEqual(did, ["direct", "launch"]);
});

// 16 §2.3: during a Game Config switch only launch and writes to the game wait
// ([data-env-write] disabled, the switch as their tooltip); everything else stays usable, and
// they come back as they were when it ends.
test("rule16_23: a switch disables only the controls that write to the game", async () => {
  const body = new Element("body");
  const write = new Element("button", "", "launch"), nav = new Element("button", "", "library");
  write.dataset.envWrite = "launch";
  body.append(write, nav);
  const S = { busy: {}, envSeq: 0, screenSeq: 0 };
  const env = await loadModules("./environment.js", {
    "./state.js": { S, Tf: (f, a) => f.replace("%s", a), say() {}, $: () => null },
    "./api.js": { setEnvironmentGuard() {} },
  }, { document: { body }, Node: Element, MutationObserver: class { observe() {} disconnect() {} } });
  let during;
  await env.withEnvironmentSwitch("1.7", async () => { during = [write.disabled, write.title, nav.disabled]; });
  assert.deepEqual(during, [true, "Switching to 1.7", false]);
  assert.equal(write.disabled, false, "restored after the switch");
});

// 16 §2.3, §10: leaving Launch drops its background layer, so nothing holds the picture.
test("rule16_23: leaving Launch drops the backdrop", () => {
  const app = new Element("div"); app.id = "app";
  const screen = new Element("div"); screen.id = "screen"; app.append(screen);
  const put = () => { const b = new Element("div"); b.id = "backdrop"; app.append(b); app.classList.add("photo"); };
  const scope = { S: { screen: "home", screenSeq: 0, busy: {} }, pageLoading: () => false,
    $: (s) => (s === "#app" ? app : s === "#screen" ? screen : s === "#backdrop" ? app.querySelector("#backdrop") : null) };
  const f = sourceFunctions("screens.js", [{ raw: "const WARM = new Set(['needs']); const pageCache = new Map(); const pageContexts = new Map(); let fresh = false, onArea = 0;" }, "dropBackdrop", "openScreen", "closeScreen"], scope);
  put();
  f.openScreen("home");
  assert.ok(app.querySelector("#backdrop"), "Launch keeps its picture");
  f.openScreen("library");
  assert.equal(app.querySelector("#backdrop"), null, "another page drops it");
  assert.equal(app.classList.contains("photo"), false);
  put();
  f.closeScreen();
  assert.equal(app.querySelector("#backdrop"), null, "the editor drops it too");
});

test("failed launch check offers retry first and only launches by explicit choice", async () => {
  const calls = [], choices = [];
  const { run } = sourceFunctions("main.js", ["run"], {
    motion: { snapshot() {}, play() {} }, pending: () => () => {}, $$: () => [], T: String,
    api: {
      Run: async () => { calls.push("check"); return { checkFailed: true, text: "Check failed", confirm: ["read error"] }; },
      RunAnyway: async () => { calls.push("launch"); return {}; },
    },
    pop: { choose: (title, labels, pick) => choices.push({ title, labels, pick }), confirm() {} },
    say() {}, reload() {}, S: {},
  });
  assert.equal(await run("launch"), "asked");
  assert.deepEqual(calls, ["check"]);
  assert.deepEqual([...choices[0].labels], ["Retry", "Launch anyway"]);
  await choices[0].pick(0);
  assert.deepEqual(calls, ["check", "check"]);
  await choices[1].pick(1);
  assert.deepEqual(calls, ["check", "check", "launch"]);
});
