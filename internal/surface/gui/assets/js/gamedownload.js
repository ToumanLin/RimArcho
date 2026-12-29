// Download a RimWorld version with SteamCMD (11 §3): the form and its progress, shown by the
// first-run guide (guide.js) and by Add game config (gamesetup.js). There is one download at
// a time; the page that shows it is the host, and the page that started it adds the game.
import { progress } from "./feedbacksemantics.js";
import { editablePath, copyablePath } from "./fields.js";
import { S, el, api, T, Tf, errText, say } from "./state.js";
import { steamHint } from "./steamhint.js";
import { button, chooseLocalPath } from "./screens.js";
import * as pop from "./popups.js";
import { on } from "./api.js";
import { held } from "./press.js";

// D: SteamCMD's info (DownloadInfo), the choices and a run's progress; C: SteamCMD's own
// download, a background task.
export const D = { info: null, loading: false, branch: "", dir: "", dirTyped: false, account: "", run: null, owner: null };
export const C = { id: "", row: null, submitting: false };

// host: draw(), footer(card, ...buttons), fail(text) ("" clears it), showing(), added(env);
// section(card, text) heads each part (else the rows have labels), preview the guide's.
let host = null;
export function hostDownload(h) { host = h; }
export function initDownload() { on("tasks", () => updateSteamCMD()); }

export const freeText = (n) => n < 0 ? T("Free space unknown") : sizeText(n);

// The guide follows the same durable task as the background page (16 §2.15, 16 §2.16).
async function updateSteamCMD() {
  if (!C.id) return;
  const id = C.id;
  let tasks;
  try { tasks = await api.Tasks(); } catch (e) { host.fail(errText(e)); host.draw(); return; }
  if (id !== C.id) return;
  const row = tasks?.rows?.find(t => t.id === id);
  if (!row) return;
  C.row = row;
  if (row.state === "queue" || row.state === "run") return host.draw();
  C.id = "";
  if (row.state !== "done") { host.fail(row.line || row.stateText); host.draw(); return; }
  host.fail("");
  D.info = null;
  loadDownload();
}

// ---- 1b. download a version (SteamCMD, 11 §3) ----

export async function loadDownload(legacy = false) {
  D.info = null;
  D.loading = true;
  host.draw();
  try { D.info = legacy ? await api.GuideSteamCMDInfo() : await api.GuideDownloadInfo(); } catch (e) { D.info = { error: errText(e) }; }
  D.loading = false;
  applyDownloadInfo();
  if (D.info?.refreshing) refreshDownload(D.info);
}

function applyDownloadInfo() {
  const bs = (D.info && D.info.branches) || [];
  if (bs.length && !bs.some((b) => b.name === D.branch)) D.branch = bs[0].name;
  if (!D.dirTyped) D.dir = suggestDir();
  host.draw();
}

async function refreshDownload(info) {
  const deadline = Date.now() + 120000;
  let delay = 250;
  while (D.info === info && info.refreshing && host.showing() && !D.run && Date.now() < deadline) {
    await new Promise(resolve => setTimeout(resolve, Math.min(delay, deadline - Date.now())));
    delay = Math.min(delay * 2, 5000);
    if (D.info !== info || !host.showing() || D.run || Date.now() >= deadline) return;
    let next;
    try { next = info.legacy ? await api.GuideSteamCMDInfo() : await api.GuideDownloadInfo(); } catch { return; }
    if (D.info !== info || !host.showing() || D.run || Date.now() >= deadline) return;
    D.info = info = next;
    if (!info.refreshing) applyDownloadInfo();
  }
}

function branchLabel(b) {
  if (b.name === "public") return T("Current version");
  if (b.name === "unstable") return T("Test version (unstable)");
  if (b.version) return "RimWorld " + b.name.replace(/^version-/, "");
  return b.name;
}

// suggestDir is <games folder>/RimWorld <version> for the chosen branch, joined with the
// games folder's own separator (D:\Games\RimWorld on Windows, ~/Games/RimWorld on Linux).
function suggestDir() {
  const b = ((D.info && D.info.branches) || []).find((x) => x.name === D.branch);
  const games = (D.info && D.info.games) || "";
  const v = b && D.info.connector && b.version ? b.name.slice(8) : b ? (b.version || (b.name === "public" ? "" : b.name)) : "";
  const sep = games.startsWith("/") ? "/" : "\\";
  return games ? games + sep + "RimWorld" + (v ? " " + v : "") : "";
}

export function download(card) {
  if (C.id || C.submitting) {
    const row = C.row;
    card.append(el("div", "dl-state", row ? row.say : T("Downloading…")));
    const prog = el("div", "prog");
    const bar = el("div", "bar" + (row?.pct > 0 ? "" : " busy"));
    const fill = el("i");
    fill.style.width = (row?.pct || 0) + "%";
    bar.append(fill); progress(bar, card.querySelector(".dl-state"), row?.count || row?.pct > 0 ? row.pct : undefined); prog.append(bar); card.append(prog);
    return host.footer(card);
  }
  if (D.run) return downloading(card, D.run);
  if (!D.info) {
    card.append(el("div", "dl-note", T("Looking for RimWorld versions on Steam…")));
    const prog = el("div", "prog");
    const b = el("div", "bar busy");
    progress(b, card.querySelector(".dl-note"));
    b.append(el("i"));
    prog.append(b);
    card.append(prog);
    return host.footer(card);
  }
  const info = D.info;
  if (info.consent) {
    card.append(el("div", "dl-note", T("Improve network stability")), el("div", "dl-note", info.consent));
    const enable = button(T("Enable and use RSC"), "", held(async () => {
      if (host.preview?.on()) {
        D.info = { ...info, consent: "", connector: true, branches: host.preview.branches };
        return applyDownloadInfo();
      }
      try { await api.OptInsSave(["network.research"], ["network.research"]); }
      catch (e) { host.fail(errText(e)); return host.draw(); }
      await loadDownload();
    }), "primary");
    return host.footer(card, button(T("Use SteamCMD"), "", held(() => loadDownload(true))), enable);
  }
  if (!info.connector && !info.steamcmd && !info.error) {
    if (host.section) host.section(card, T("SteamCMD"));
    const o = info.offer || {};
    const size = o.bytes > 0 ? sizeText(o.bytes) : T("Size unknown");
    card.append(el("div", "dl-note", Tf("Download SteamCMD from Valve (%s) to install RimWorld?", size)));
    if (o.dir) card.append(copyablePath(el("div", "dl-destination", o.dir), o.dir));
    const get = button(T("Download SteamCMD"), "", held(async () => {
      if (host.preview?.on()) { D.info = { ...info, steamcmd: "preview", games: info.games || "C:\\Games", branches: host.preview.branches }; return applyDownloadInfo(); }
      get.disabled = true;
      C.submitting = true; C.row = null;
      host.draw();
      try {
        C.id = await api.GuideInstallSteamCMD();
        say("ok", Tf("%s, %s: in the %s queue", T("Download SteamCMD"), "RimArcho", "RimArcho"));
      } catch (e) { host.fail(errText(e)); }
      finally { C.submitting = false; }
      if (!C.id) return host.draw();
      host.fail("");
      updateSteamCMD();
    }), "primary");
    return host.footer(card, get);
  }
  if (info.error && !(info.branches || []).length) {
    card.append(el("div", "dl-note err", info.error));
    return host.footer(card, button(T("Ask again"), "", () => { D.info = null; loadDownload(); }));
  }
  if (info.refreshing) card.append(el("div", "dl-note muted", T("Refreshing branch list…")));
  if (info.error) card.append(el("div", "dl-note err", info.error));
  if (host.section) host.section(card, T("Version"));
  const list = el("div", "branches");
  for (const b of info.branches || []) {
    const row = el("button", "branch" + (b.name === D.branch ? " on" : ""));
    row.append(el("span", "v", branchLabel(b)), el("span", "muted", b.description || b.name));
    if (b.updated && !b.updated.startsWith("0001")) row.append(el("span", "when", b.updated.slice(0, 10)));
    row.onclick = () => { D.branch = b.name; if (!D.dirTyped) D.dir = suggestDir(); host.draw(); };
    list.append(row);
  }
  card.append(list);
  const where = el("div", "typed");
  const choose = () => chooseLocalPath(D.dir, path => { D.dir = path; D.dirTyped = true; host.draw(); });
  if (host.section) host.section(card, T("Game folder"));
  else where.append(el("span", "muted lbl", T("Game folder")));
  where.append(editablePath(copyablePath(el("span", "", D.dir), D.dir), choose),
    button(T("Change…"), "", choose));
  card.append(where);
  if (info.connector) return connectorForm(card, info);
  const who = el("div", "typed");
  const acc = el("input", "field");
  const saved = (info.account || "").trim();
  const named = name => name && !/^(anonymous|\u533f\u540d)$/i.test(name);
  acc.placeholder = named(saved) ? Tf("Empty: %s (from settings)", saved) : T("Steam account name");
  acc.required = !named(saved);
  acc.spellcheck = false;
  acc.autocomplete = "username";
  acc.value = D.account;
  const accountLabel = T("Steam account name");
  acc.setAttribute("aria-label", accountLabel);
  if (host.section) host.section(card, accountLabel);
  else who.append(el("span", "muted lbl", accountLabel));
  who.append(acc);
  card.append(who);
  card.append(el("div", "dl-note", T("Use a Steam account that owns RimWorld. Enter your password and Steam Guard code only in SteamCMD.")));
  // a signed-in download opens SteamCMD's window for the password: what it needs (11 §3)
  const steam = steamHint();
  card.append(steam);
  const account = () => D.account || saved;
  const ready = () => D.branch && D.dir && named(account());
  const download = async (login) => {
    let ok;
    try { ok = await api.GuideDownload(D.branch, D.dir, login, ""); } catch (e) { host.fail(errText(e)); return host.draw(); }
    if (!ok) { host.fail(T("A download is already running")); return host.draw(); }
    host.fail("");
    D.owner = host;
    D.run = { state: "starting", percent: 0, line: "", end: false };
    host.draw();
  };
  const start1 = button(T("Download and add"), "", held(async () => {
    if (!ready()) return;
    if (host.preview?.on()) return host.preview.run();
    // the Steam client's own account: SteamCMD signs the client out, so ask first (11 §3)
    const login = account();
    const note = await api.SteamSignOutNote(login).catch(() => "");
    if (note) pop.confirm(T("Download and add"), [note], T("Download and add"), () => download(login));
    else await download(login);
  }), "primary");
  const sync = () => {
    steam.hidden = !named(account());
    start1.disabled = !ready();
  };
  acc.oninput = () => { D.account = acc.value.trim(); sync(); };
  sync();
  acc.onkeydown = (e) => { if (e.key === "Enter") { e.stopPropagation(); start1.click(); } };
  host.footer(card, start1);
}

function connectorForm(card, info) {
  if (host.section) host.section(card, T("RimArcho Steam Connector"));
  else card.append(el("div", "dl-note", T("RimArcho Steam Connector")));
  card.append(el("div", "dl-note", T("Approve your saved Steam account or scan a QR code. The game and owned DLC go into a separate folder.")));
  if (info.donor) card.append(el("div", "dl-note muted", Tf("Reuse matching files from %s. Your old version stays available.", info.donor)));
  const legacy = button(T("Use SteamCMD"), "", held(() => loadDownload(true)));
  const go = button(T("Download and add"), "", held(async () => {
    if (!D.branch || !D.dir || D.run) return;
    if (host.preview?.on()) return host.preview.run();
    host.fail("");
    D.owner = host;
    D.run = { state: "qr", percent: 0, line: "", end: false };
    host.draw();
    try {
      if (await api.GuideConnectorDownload(D.branch, D.dir)) return;
      host.fail(T("A download is already running"));
    } catch (e) { host.fail(errText(e)); }
    D.run = null;
    host.draw();
  }), "primary");
  go.disabled = !D.branch || !D.dir;
  host.footer(card, legacy, go);
}

const DL_STATES = { connector: "RimArcho Steam Connector", qr: "Confirm Steam sign-in in RimArcho", reconnect: "Reconnecting to Steam…", starting: "Starting SteamCMD…", login: "Logging in (in the SteamCMD window)…", downloading: "Downloading", verifying: "Checking files", done: "Done" };

function downloading(card, r) {
  const t = r.stopped ? T("Download stopped") : r.end ? (r.ok ? Tf("Downloaded · game %s added", r.env) : T("The download did not finish")) : T(DL_STATES[r.state] || r.state);
  const head = el("div", "dl-state");
  head.append(el("span", "t", t));
  if (!r.end && r.total > 0) head.append(el("span", "muted", Tf("%s of %s", sizeText(r.done), sizeText(r.total))));
  card.append(head);
  const prog = el("div", "prog");
  const bar = el("div", "bar" + (r.end || r.total > 0 ? "" : " busy"));
  const fill = el("i");
  fill.style.width = (r.end && r.ok ? 100 : Math.round(r.percent || 0)) + "%";
  bar.append(fill);
  progress(bar, head, r.end && r.ok ? 100 : r.total > 0 ? r.percent : undefined);
  prog.append(bar);
  card.append(prog);
  if (r.error) card.append(el("div", "dl-note err", r.error));
  else if (r.line) card.append(el("div", "dl-line", r.line));
  if (r.end && !r.ok) return host.footer(card, button(T("Try again"), "", () => { D.run = null; host.draw(); }));
  if (!r.end && r.task) return host.footer(card, button(T("Stop"), "", held(async () => {
    try { say("ok", await api.TaskAct("stop", [r.task], "")); }
    catch (e) { if (!r.end) say("fail", errText(e)); }
  })));
  host.footer(card);
}

// downloadEvent is a "download" event: SteamCMD's progress, then the end.
export function downloadEvent(ev) {
  if (!D.run || D.run.end || D.run.preview) return;
  if (ev.end) {
    Object.assign(D.run, { end: true, stopped: ev.stopped, ok: ev.ok, error: ev.error || "", env: ev.env || "" });
    host.draw();
    if (ev.ok) (D.owner || host).added(ev.env);
    return;
  }
  Object.assign(D.run, ev);
  host.draw();
}

export function sizeText(n) {
  if (!(n > 0)) return "0";
  const u = ["B", "KB", "MB", "GB"];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return (i ? n.toFixed(1) : String(n)) + " " + u[i];
}
