import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { test } from "node:test";
import { runInNewContext } from "node:vm";
import { setImmediate as settle } from "node:timers/promises";

const source = readFileSync(new URL("../../internal/surface/gui/assets/js/feedback.js", import.meta.url), "utf8")
  .replace(/^import .*;\r?$/gm, "").replace(/^export \{.*\};\r?$/gm, "").replace(/\bexport /g, "");
const file = { path: "Media/Quiet Night.png", size: 2048, kind: "program", rule: "program-files", sha256: "a".repeat(64) };
const workshop = "900000001";
const kind = "suspect-upload";

// Exercise the real picker, checkbox, preview and task listener without a relay or a game.
function fixture(options = {}) {
  const files = options.files || [file];
  const uploadBody = JSON.stringify({ format: 1, workshop, files, truncated: options.truncated, updated: 1234567890 }, null, 2);
  const body = JSON.stringify({ ...JSON.parse(uploadBody), files: files.map((f,i) => ({ ...f, path: "file-" + (i+1) })) }, null, 2);
  const d = { name: "Night", workshop, body, uploadBody, files, canUpload: true, ...options };
  const calls = [], messages = [], document = new EventTarget();
  const row = { id: "job", kind, state: "run" };
  const api = {
    SuspectPreview: async () => d,
    SuspectSend: async (...args) => { calls.push(["send", ...args]); return { done: "Sent" }; },
    SuspectUpload: async (...args) => { calls.push(["upload", ...args]); return row.id; },
    TaskAct: async (...args) => { calls.push(["act", ...args]); return "Uploading files…"; },
    Tasks: async () => ({ rows: [row] }),
    FeedbackReports: async () => ({ reports: [] }),
  };
  const el = (tag, cls = "", textContent = "") => ({
    tag, cls, textContent, children: [], setAttribute() {},
    append(...items) { this.children.push(...items); },
    set innerHTML(v) { assert.equal(v, ""); this.children = []; },
  });
  const card = el("section");
  const all = n => [n, ...n.children.flatMap(all)];
  const get = name => all(card).find(n => n.cls.split(" ").includes(name));
  const ui = runInNewContext(source + `
    F.side = SUS;
    function render() { card.innerHTML = ""; drawSuspect(card); }
    drawMain = render;
    Object.assign(F.sus, { d, mod: d.workshop });
    render();
    ({ susPick, susRead, susDraw, render });
  `, {
    d, card, api, el, document, S: { screen: "feedback" }, T: x => x, errText: String,
    say: (...args) => messages.push(args), $: selector => get(selector.split(".").at(-1)),
    button: (label, key, onclick, cls) => Object.assign(el("button", cls, label), { onclick }),
    area() {}, archoSpot: () => ({ stand() {} }), ARCHO_PAGE: 0, clearTimeout, setTimeout,
  });
  const tick = () => { const box = get("fb-sus-upload"); box.checked = true; box.onchange(); };
  const send = () => get("fb-send").onclick();
  const end = async (state, detail = {}) => {
    row.state = state;
    document.dispatchEvent(new CustomEvent("task-ended", { detail: { id: row.id, kind, ok: state === "done", ...detail } }));
    await settle();
  };
  return { ...ui, api, get, row, body, uploadBody, tick, send, end, calls, messages, text: () => all(card).map(n => n.textContent).join(" ") };
}

test("16 §2.14: file contents are opt-in per preview; metadata and sizes stay visible", async () => {
  const f = fixture();
  assert.equal(f.get("fb-sus-upload").checked, false);
  assert.equal(f.get("fb-sus-path").textContent, file.path);
  assert.match(f.text(), /2.0 KiB/);
  assert.match(f.text(), /File contents are sent only if you choose to include them\./);
  assert.match(f.text(), /Keep personal information out of your note/);
  assert.match(f.text(), /encrypts only the files below/);
  assert.match(f.text(), /Attachments are retained for up to 30 days\./);
  assert.equal(f.get("fb-sus-lines").textContent, f.body);
  f.tick();
  assert.equal(f.get("fb-sus-lines").textContent, f.uploadBody);
  assert.match(f.text(), /File contents are sent only if you choose to include them\./);
  assert.doesNotMatch(f.text(), /not file contents/);
  assert.match(f.text(), /Attachments are retained for up to 30 days\./);
  assert.equal(f.get("fb-send").textContent, "Send report and files");
  f.render();
  assert.equal(f.get("fb-sus-upload").checked, false);
  await f.send();
  assert.deepEqual(f.calls, [["send", workshop, "", f.body]]);
  assert.equal(f.get("fb-send").disabled, true);
});

test("16 §4.5: large, incomplete, empty or unavailable samples still permit report-only sends", async () => {
  for (const options of [{ tooLarge: true }, { truncated: true }, { files: [] }, { canUpload: false },
    { files: [{ ...file, size: 20 * 1048576 }, file] }]) {
    const f = fixture(options);
    assert.equal(f.get("fb-sus-upload"), undefined);
    assert.doesNotMatch(f.text(), /Attachments are retained/);
    if (options.tooLarge) assert.match(f.text(), /20 MiB/);
    if (options.truncated) assert.match(f.text(), /incomplete/);
    await f.send();
    assert.deepEqual(f.calls, [["send", workshop, "", f.body]]);
  }
});

test("16 §4.5: upload passes the untouched preview and separate note, waits for its own task", async () => {
  const f = fixture({ files: [{ ...file, size: 20 * 1048576 }] });
  f.tick();
  const note = f.get("fb-sus-note");
  note.value = "  one\n two  ";
  note.oninput();
  assert.equal(JSON.parse(f.get("fb-sus-lines").textContent).note, "one two");
  await f.send();
  await f.send();
  assert.deepEqual(f.calls, [["upload", workshop, note.value, f.uploadBody]]);
  assert.equal(f.get("fb-sus-mod-in").disabled, true);
  await f.end("done", { id: "other" });
  await f.end("done", { kind: "scan" });
  assert.equal(f.get("fb-send").disabled, true);
  assert.match(f.text(), /uploading the encrypted files/);
  await f.end("done");
  assert.match(f.text(), /files uploaded/);
  assert.equal(f.get("fb-sus-upload"), undefined);
});

test("16 §4.5: retry uses only the accepted task, never resubmits the report or displays secrets", async () => {
  const f = fixture();
  f.tick();
  await f.send();
  f.row.acts = [{ id: "retry", label: "Retry file upload" }];
  await f.end("part", { text: "PRIVATE_TOKEN" });
  assert.match(f.text(), /Report sent.*failed/);
  assert.doesNotMatch(f.text(), /PRIVATE_TOKEN/);
  assert.equal(f.get("fb-sus-upload"), undefined);
  await f.get("fb-sus-retry").onclick();
  assert.deepEqual(JSON.parse(JSON.stringify(f.calls[1])), ["act", "retry", ["job"], ""]);
  assert.match(f.text(), /Follow the file upload in Background tasks/);
  assert.equal(f.get("fb-sus-retry"), undefined);
  assert.equal(f.calls.length, 2);
});

test("16 §4.5: an early completion, old relay, or rejected start never leaves a checked draft", async () => {
  const early = fixture();
  early.row.state = "done";
  early.tick();
  await early.send();
  await settle();
  assert.match(early.text(), /files uploaded/);
  const old = fixture();
  old.row.line = "Report sent, but the files were not uploaded.";
  old.tick();
  await old.send();
  await old.end("part");
  assert.match(old.text(), /Report sent, but the files were not uploaded/);
  assert.equal(old.get("fb-sus-retry"), undefined);
  assert.equal(old.get("fb-send").disabled, true);
  const f = fixture();
  f.api.SuspectUpload = async () => { throw Error("PRIVATE_PATH"); };
  f.tick();
  await f.send();
  assert.equal(f.get("fb-sus-upload").checked, false);
  assert.doesNotMatch(f.text() + JSON.stringify(f.messages), /PRIVATE_PATH/);
  assert.match(f.text(), /Could not start/);
  await f.send();
  assert.deepEqual(f.calls, [["send", workshop, "", f.body]]);
});

test("16 §4.5: failure before acceptance does not claim success or reuse consent", async () => {
  const f = fixture();
  f.tick();
  await f.send();
  await f.end("fail", { text: "PRIVATE_PATH" });
  assert.doesNotMatch(f.text(), /PRIVATE_PATH|Report sent/);
  assert.equal(f.get("fb-sus-upload").checked, false);
  assert.equal(f.get("fb-sus-retry"), undefined);
  assert.equal(f.get("fb-send").disabled, false);
});

test("16 §4.5: changing the picker revokes consent immediately, even before the next preview", async () => {
  const f = fixture();
  f.tick();
  const picker = f.get("fb-sus-mod-in");
  picker.value = "900000002";
  picker.oninput();
  clearTimeout(picker._t);
  assert.equal(f.get("fb-sus-upload"), undefined);
  assert.equal(f.get("fb-send").disabled, true);
  await f.susRead();
  f.susDraw();
  assert.equal(f.get("fb-sus-upload").checked, false);
});
