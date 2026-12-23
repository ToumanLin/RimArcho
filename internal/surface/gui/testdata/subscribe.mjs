import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { Element, loadModules, deferred, event, flush } from "./dom.mjs";

// add a subscription (16 §2.9): the paste box recognises the source, asks one decision, shows the dry
// run and only then subscribes; a download-page update needs the player's files.
async function setup(data = null) {
  const calls = [], confirmations = [], messages = [];
  let backs = 0, dones = 0;
  const opened = [];
  const el = (tag, cls, text) => {
    const e = new Element(tag, cls, text);
    e.value = ""; e.checked = false;
    e.prepend = (n) => e.insertBefore(n, e.firstChild);
    return e;
  };
  const api = {
    SubscriptionPage: async () => ({ Name: "Example Colony Tweaks", Version: "1.2", Main: "https://gitgud.io/Example/colony", Repos: ["https://github.com/Example/dependency", "https://gitgud.io/Example/colony"] }),
    SubscribePreview: async (r) => { calls.push(["preview", JSON.parse(JSON.stringify(r))]); return { apply: true, lines: ["dry run, nothing changed", "folder: example"] }; },
    Subscribe: async (r) => { calls.push(["subscribe", JSON.parse(JSON.stringify(r))]); return "queued"; },
    PickFolder: async () => "downloaded-folder", PickSubscriptionZip: async () => "downloaded.zip",
    OpenURL: async (url) => calls.push(["open", url]),
    OpenModsFolder: async () => calls.push(["mods"]),
    SubscriptionFilePage: async () => "",
    SubscriptionReadme: async () => null,
    SubscriptionFromPreview: async (...args) => { calls.push(["from-preview", ...args]); return { title: "update", apply: true, lines: ["old → new"] }; },
    SubscriptionFrom: async (...args) => { calls.push(["from", ...args]); return "queued"; },
  };
  const deps = {
    "./state.js": { el, api, T: (s) => s, Tf: (s, ...a) => { let i = 0; return s.replace(/%[sd]/g, () => a[i++]); }, errText: (e) => e.message, say: (...a) => messages.push(a) },
    "./popups.js": { pickFrom: (...args) => opened.push(args), confirm: (...args) => confirmations.push(args) },
  };
  const mod = await loadModules("./subscribe.js", deps, { URL, setTimeout, clearTimeout, document: { dispatchEvent: e => opened.push(e.detail) }, CustomEvent: class { constructor(type, init) { this.type = type; this.detail = init.detail; } } });
  const form = mod.addForm({ data, back: () => backs++, done: () => dones++ });
  const root = form.el;
  // a button by its own label (key hints are separate children)
  const button = (label, host = root) => host.querySelectorAll("button").find((b) => (b.text || "").toLowerCase() === label.toLowerCase());
  const option = (label, host = root) => host.querySelectorAll(".opt").find((b) => b.querySelector(".nm")?.textContent === label);
  const click = async (label, host = root) => { const b = button(label, host) || option(label, host); assert.ok(b, label); if (!b.disabled) await b.onclick(); await flush(); };
  const paste = async (text) => { form.setText(text); await flush(); await flush(); };
  return { mod, form, root, api, opened, calls, confirmations, messages, button, option, click, paste, el, backs: () => backs, dones: () => dones };
}

// The table is shared with the Go copy (subscribe.Detect), which the TUI and MCP use.
test("pasted text is recognised by its source", async () => {
  const { mod } = await setup();
  const cases = JSON.parse(readFileSync(new URL("../../../subscribe/testdata/detect.json", import.meta.url), "utf8"));
  assert.ok(Object.keys(cases).length > 10);
  for (const [text, kind] of Object.entries(cases)) assert.equal(mod.detect(text), kind, text);
});

test("Git: the default branch previews at once; another ref needs its name; subscribe sends what was previewed", async () => {
  const h = await setup();
  await h.paste("https://github.com/Example/colony");
  assert.deepEqual(h.calls[0], ["preview", { kind: "git", url: "https://github.com/Example/colony", refType: "branch", ref: "" }]);
  assert.ok(h.root.textContent.includes("dry run, nothing changed"));
  assert.equal(h.button("Subscribe").disabled, false);
  await h.click("A tag");
  assert.equal(h.button("Subscribe").disabled, true, "a tag needs its name");
  assert.equal(h.calls.length, 1, "no preview without the name");
  const name = h.root.querySelector(".subscribe-choices input");
  name.value = "v2.2.0"; name.oninput(); await flush(); await flush();
  assert.deepEqual(h.calls.at(-1)[1], { kind: "git", url: "https://github.com/Example/colony", refType: "tag", ref: "v2.2.0" });
  await h.click("subscribe");
  assert.deepEqual(h.calls.at(-1), ["subscribe", { kind: "git", url: "https://github.com/Example/colony", refType: "tag", ref: "v2.2.0" }]);
  assert.equal(h.dones(), 1);
  assert.equal(h.form.el.querySelector(".subscribe-card"), null, "the box is empty again");
});

test("a Mod folder or zip (dropped or chosen) is installed as a local Mod after its dry run", async () => {
  const h = await setup();
  assert.ok(h.mod.localPath("D:\\Downloads\\Colony Tweaks.zip") && h.mod.localPath("\\\\nas\\mods\\Colony") && !h.mod.localPath("https://github.com/a/b"));
  await h.paste("D:\\Downloads\\Colony Tweaks.zip");
  assert.deepEqual(h.calls[0], ["preview", { kind: "local", from: "D:\\Downloads\\Colony Tweaks.zip" }]);
  assert.ok(h.root.textContent.includes("Local mod"));
  assert.ok(!h.button("Subscribe"), "nothing is subscribed");
  assert.equal(h.button("Install it").disabled, false);
  await h.click("Install it");
  assert.deepEqual(h.calls.at(-1), ["subscribe", { kind: "local", from: "D:\\Downloads\\Colony Tweaks.zip" }]);
  // the local line chooses one too: the box is filled and recognised
  await h.paste("");
  h.api.PickSubscriptionZip = async () => "D:\\Downloads\\Other.zip";
  await h.click("Choose zip…");
  await flush();
  assert.deepEqual(h.calls.at(-1), ["preview", { kind: "local", from: "D:\\Downloads\\Other.zip" }]);
});

test("a preview for older text cannot enable subscribe", async () => {
  const h = await setup(), reply = deferred();
  h.api.SubscribePreview = () => reply.promise;
  h.form.setText("https://github.com/Example/old");
  h.api.SubscribePreview = async (r) => { h.calls.push(["preview", r]); return { apply: false, lines: ["refused"] }; };
  await h.paste("https://github.com/Example/new");
  reply.resolve({ apply: true, lines: ["outdated preview"] }); await flush();
  assert.equal(h.button("Subscribe").disabled, true);
  assert.ok(!h.root.textContent.includes("outdated preview"));
});

test("a download page defaults to its repository, or takes downloaded files", async () => {
  const h = await setup();
  await h.paste("https://example.invalid/mods/colony");
  assert.ok(h.root.textContent.includes("Example Colony Tweaks"));
  assert.equal(h.calls.at(-1)[1].git, true);
  await h.click("Use downloaded files");
  assert.equal(h.button("Subscribe").disabled, true, "no files chosen yet");
  await h.click("Choose zip…"); await flush();
  assert.equal(h.calls.at(-1)[1].from, "downloaded.zip");
  await h.click("subscribe");
  assert.deepEqual(h.calls.at(-1), ["subscribe", { kind: "page", url: "https://example.invalid/mods/colony", from: "downloaded.zip" }]);
});

test("a page's preview: picture, name and version above the choices; none leaves the card as it was", async () => {
  const h = await setup();
  h.api.SubscriptionPage = async () => ({ Name: "Harbor Inn", Version: "2.3.0", DateModified: "2026-12-14T09:45:00Z", Repos: [], preview: { image: "https://www.loverslab.com/cover.png", blocks: [{ Kind: 0, Spans: [{ Text: "An inn." }] }] } });
  h.api.LoverFiles = async () => ({ files: [{ id: "f", name: "inn.zip" }] });
  await h.paste("https://www.loverslab.com/files/file/1-inn/");
  const peek = h.root.querySelector(".subscribe-peek");
  assert.equal(peek.hidden, false);
  assert.equal(peek.querySelector("img").src, "/img?u=" + encodeURIComponent("https://www.loverslab.com/cover.png"), "through the image cache, never the page's address");
  assert.equal(peek.querySelector(".ttl").textContent, "Harbor Inn");
  assert.equal(peek.querySelector(".facts").textContent, "2.3.0 · 2026-12-14");
  assert.equal(h.root.querySelector(".subscribe-info").hidden, true, "the name line moved into the preview");
  assert.ok(h.option("Download from LoversLab") && h.option("Use downloaded files"), "the choices stay");

  const g = await setup();
  await g.paste("https://example.invalid/mods/colony");
  assert.equal(g.root.querySelector(".subscribe-peek").hidden, true);
  assert.ok(g.root.querySelector(".subscribe-info").textContent.includes("Example Colony Tweaks"));

  // Git: the README arrives beside the choices
  const r = await setup();
  r.api.SubscriptionReadme = async (url) => { r.calls.push(["readme", url]); return { image: "https://raw.githubusercontent.com/E/c/HEAD/p.png", blocks: [] }; };
  await r.paste("https://github.com/E/c");
  assert.deepEqual(r.calls.find(c => c[0] === "readme"), ["readme", "https://github.com/E/c"]);
  assert.equal(r.root.querySelector(".subscribe-peek").hidden, false);
  assert.ok(r.option("Default branch"));
  await r.click("A tag");
  assert.equal(r.root.querySelector(".subscribe-peek").hidden, true);
  const name = r.root.querySelector(".subscribe-choices input");
  const reads = [];
  r.api.SubscriptionReadme = async (...args) => { reads.push(args); return null; };
  name.value = "old"; name.oninput();
  name.value = "current"; name.oninput();
  await new Promise(resolve => setTimeout(resolve, 550));
  assert.deepEqual(reads, [["https://github.com/E/c", "tag", "current"]]);
});

test("Workshop items carry the SteamCMD choice", async () => {
  const h = await setup();
  await h.paste("2009463077");
  assert.equal(h.calls.at(-1)[1].steamcmd, false);
  await h.click("Download with SteamCMD");
  assert.deepEqual(h.calls.at(-1)[1], { kind: "workshop", url: "2009463077", steamcmd: true });
});

test("LoversLab: a refused session keeps the manual route; consent and install each need the player", async () => {
  const h = await setup();
  h.api.SubscriptionPage = async () => { throw new Error("public challenge"); };
  h.api.LoverFiles = async () => ({ reason: "login required; download a zip in your browser" });
  await h.paste("https://www.loverslab.com/files/file/123-fixture/");
  assert.ok(h.option("Download from LoversLab").className.includes("on"), "no repository: LoversLab first");
  assert.ok(h.root.textContent.includes("login required"));
  assert.ok(h.button("Open the page"));
  assert.ok(h.option("Use downloaded files"));

  const g = await setup();
  g.api.SubscriptionPage = async () => ({ Name: "Fixture" });
  g.api.LoverFiles = async () => ({ files: [{ id: "opaque-choice", name: "fixture.zip" }], agreement: "I agree to the author rules" });
  let agreed = 0, installed = 0;
  g.api.LoverFollow = async (page, id, agree) => { assert.equal(id, "opaque-choice"); assert.equal(agree, true); agreed++; return { ready: "opaque-ready" }; };
  g.api.LoverInstallPreview = async () => ({ title: "Install subscription", lines: ["fixture subscription folder"], apply: true });
  g.api.LoverInstall = async () => { installed++; return "done"; };
  await g.paste("https://www.loverslab.com/files/file/123-fixture/");
  await g.click("fixture.zip");
  assert.equal(agreed, 0); assert.equal(installed, 0);
  assert.equal(g.confirmations[0][1][0], "I agree to the author rules");
  await g.confirmations[0][3](); assert.equal(agreed, 1); assert.equal(installed, 0);
  assert.equal(g.confirmations.length, 1, "download must not interrupt with a popup");
  await g.click("Install subscription");
  await g.confirmations[1][3](); assert.equal(installed, 1);
  assert.equal(g.dones(), 1);
});

test("esc clears the box first, then goes back", async () => {
  const h = await setup();
  await h.paste("https://github.com/Example/colony");
  h.root.onkeydown(event("Escape"));
  assert.equal(h.root.querySelector(".subscribe-card"), null);
  assert.equal(h.backs(), 0);
  h.root.onkeydown(event("Escape"));
  assert.equal(h.backs(), 1);
});

test("the empty box shows the source cards with account lines and the local route", async () => {
  const h = await setup({ sources: [{ key: "page", account: "logged in, until Nov 30" }, { key: "steamcmd", account: "rim_player" }], recent: [{ name: "Performance Fish", source: "Git", added: "2026-10-12" }] });
  assert.ok(h.root.textContent.includes("logged in, until Nov 30"));
  assert.ok(h.root.textContent.includes("Performance Fish"));
  await h.click("Open the Mods folder");
  assert.deepEqual(h.calls.at(-1), ["mods"]);
});

test("a download-page update previews the chosen files and replaces only after confirming", async () => {
  const h = await setup(), host = h.el("section");
  const panel = h.mod.updateFromForm(host, "#example", () => {});
  assert.equal(host.firstChild, panel);
  await h.click("Choose folder…", panel); await h.click("Update from these files", panel);
  assert.equal(h.calls.at(-1)[0], "from-preview");
  assert.equal(h.confirmations.length, 1);
  assert.ok(!h.calls.some(([method]) => method === "from"));
  await h.confirmations[0][3]();
  assert.deepEqual(h.calls.at(-1), ["from", "#example", "downloaded-folder"]);
});

test("recent names open the exact installed instance when names match", async () => {
  const h = await setup({ recent: [{id:"copy-a",name:"Same name",source:"Git",added:"today"},{id:"copy-b",name:"Same name",source:"Git",added:"yesterday"}] });
  const links = h.root.querySelectorAll(".subscribe-recent button");
  assert.equal(links.length,2);
  assert.ok(links.every(x => x.type === "button"), "native buttons support Tab and Enter");
  links[1].onclick(); links[0].onclick();
  assert.deepEqual(h.opened,["copy-b","copy-a"]);
});

test("enter twice while subscribing sends one request", async () => {
  const h = await setup(), reply = deferred();
  await h.paste("https://github.com/Example/colony");
  h.api.Subscribe = (r) => { h.calls.push(["subscribe", r]); return reply.promise; };
  const field = h.root.querySelector("input");
  field.onkeydown(event("Enter")); field.onkeydown(event("Enter")); await flush();
  assert.equal(h.calls.filter((c) => c[0] === "subscribe").length, 1);
  reply.resolve("queued"); await flush();
});

test("16 §2.9 Steam favorites fill a Workshop preview without downloading", async () => {
  const t = await setup();
  const host = t.el("div");
  host.append(t.root);
  t.api.WorkshopFavorites = async () => [{ id: "1234567890", title: "Example" }];
  await t.click("Steam favorites");
  const [, , entries, select] = t.opened.at(-1);
  select(entries[0]);
  await flush();
  assert.equal(t.calls[0][0], "preview");
  assert.equal(t.calls[0][1].kind, "workshop");
  assert.ok(!t.calls.some(([method]) => method === "subscribe"));
});
