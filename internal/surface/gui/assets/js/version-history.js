import { choiceControl } from "./choices.js";
// Full Mod details only. Steam change offsets are not local operation IDs.
import { api, el, T, Tf, errText, say } from "./state.js";
import { button, seg } from "./screens.js";
import * as pop from "./popups.js";
import { notesSection } from "./changenotes.js";

const date = value => new Date(value).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
const title = row => row.Notes?.split("\n")[0]?.replace(/\[\/?[^\]]+\]/g, "").trim() || T("No author notes");
const link = (text, fn) => button(text, "", fn, "link small");
const valid = v => typeof v === "string" && /^[1-9]\d*$/.test(v);
export function historyState(id) {
  return { id, tab: 0, expanded: false, pages: new Map(), offset: 0, index: 0, diffs: new Map() };
}
export function previewRows(page) {
  const rows = page.Rows || [];
  const active = rows.find(r => r.Manifest && r.Manifest === page.Active);
  return [...new Set([...rows.slice(0, 3), ...(active ? [active] : [])])];
}
function badges(host, p, row) {
  if (!row.Manifest) { host.append(el("span", "muted", T("Unavailable"))); return; }
  if (row.Current || (row.Manifest === p.Current && row === p.Rows.find(x => x.Manifest === p.Current))) host.append(el("span", "chip", T("Latest")));
  if (row.Manifest === p.Active) host.append(el("span", "chip cur", T("Active")));
  else if (p.Installed?.includes(row.Manifest)) host.append(el("span", "chip", T("Downloaded")));
}

function fetchPage(h, offset) {
  if (!h.pages.has(offset)) {
    const req = api.WorkshopTimeline(h.id, offset, false);
    h.pages.set(offset, req);
    req.catch(() => h.pages.delete(offset));
  }
  return h.pages.get(offset);
}
function activity(h) {
  if (!h.local) h.local = Promise.all([
    api.Changes(true, h.id).catch(() => null),
    api.WorkshopActivity(h.id).catch(() => []),
  ]).then(([changes, ops]) => {
    const entries = (ops || []).map(o => ({ day: date(o.At), text: o.Label, note: [o.Result, o.Detail].filter(Boolean).join(" · ") }));
    for (const group of [ { day: changes?.since, rows: changes?.rows, arrivals: changes?.arrivals }, ...(changes?.older || []) ]) {
      for (const r of [...(group.rows || []), ...(group.arrivals?.rows || [])]) {
        entries.push({ day: group.day, text: r.text || r.mod, note: (r.details || []).join("\n"), scan: true });
      }
    }
    return entries;
  });
  return h.local;
}
function activities(host, rows, compact, h) {
  if (!rows.length) host.append(el("div", "muted", h.detail?.history || T("No changes recorded")));
  let last;
  for (const r of compact ? rows.slice(0, 4) : rows) {
    if (!compact && last !== !!r.scan) {
      last = !!r.scan;
      host.append(el("h3", "vh-group", r.scan ? T("Detected changes") : T("Local operations")));
    }
    const item = el("div", "vh-event");
    item.append(el("span", "muted", r.day), el("span", "", r.text));
    if (r.note && !compact) item.append(el("div", "vh-note muted", r.note));
    host.append(item);
  }
}
function tabs(h, paint) {
  return seg([T("Versions"), T("Activity")], h.tab, i => { h.tab = i; paint(); });
}

export function historyCard(card, h, copy, detail, expand) {
  h.copy = copy;
  h.detail = detail;
  const body = el("div", "vh-body");
  card.append(body);
  function paint() {
    const slot = el("div", "vh-list");
    body.replaceChildren(tabs(h, paint), slot);
    slot.append(el("div", "muted", T("Loading…")));
    if (h.tab) {
      activity(h).then(rows => {
        slot.replaceChildren();
        activities(slot, rows, true, h);
        slot.append(link(T("View all activity"), expand));
      });
      return;
    }
    fetchPage(h, 0).then(p => {
      slot.replaceChildren();
      for (const row of previewRows(p)) {
        const b = el("button", "vh-row");
        b.append(el("span", "vh-date", date(row.Updated)));
        badges(b, p, row);
        b.append(el("span", "vh-summary", title(row)));
        b.onclick = () => { h.offset = 0; h.index = p.Rows.indexOf(row); expand(); };
        slot.append(b);
      }
      if (p.Active && !p.Rows?.some(r => r.Manifest === p.Active)) slot.append(el("div", "muted", T("Active version is not on this page.")));
      slot.append(link(Tf("View all %d changes", p.Total), () => { h.offset = h.index = 0; expand(); }));
    }).catch(e => {
      const message = errText(e);
      slot.replaceChildren(el("div", "muted", message.includes("select the Steam Connector") ? T("Enable Steam Connector to browse versions.") : message));
      if (detail?.updated && detail.id === h.id) notesSection(slot, h.id, { which: "latest", compact: true });
      slot.append(link(T("Try again"), paint));
    });
  }
  paint();
}

export function versionCommand(ref, manifest, change) {
  if (!/^#[a-z0-9]+$/i.test(ref || "") || !valid(manifest)) return "";
  return "workshop snapshot " + ref + " " + manifest + (change ? " --switch" : " --backup");
}
function versionActions(box, h, p, row) {
  const ref = h.copy?.ref;
  function action(change) {
    const cmd = versionCommand(change ? p.ActiveRef : ref, row.Manifest, change);
    if (!cmd) return;
    const label = change ? T("Switch to") : T("Download as a copy");
    box.append(button(label, "", () => pop.confirm(label + " · " + date(row.Updated) + " · " + (change ? p.ActiveRef : ref),
      [title(row), change ? T("Switch the current list to this version. Keep the original copy.") : T("Save a separate version in the backup library.")],
      label, () => pop.commandPanel(cmd)), change ? "primary small" : "small", "workshop"));
  }
  if (row.Manifest && row.Manifest !== p.Active && p.ActiveRef) action(true);
  if (row.Manifest && !p.Installed?.includes(row.Manifest)) action(false);
}
function comparison(host, h, p, row, previous) {
  const controls = el("div", "vh-controls");
  const result = el("div", "vh-result");
  host.append(controls, result);
  function option(from, label) {
    if (!valid(from) || !valid(row.Manifest)) return;
    const b = link(label, async () => {
      const slot = el("div", "vh-delta", T("Loading…"));
      result.replaceChildren(slot);
      const key = from + ":" + row.Manifest;
      if (!h.diffs.has(key)) h.diffs.set(key, api.WorkshopDiff(p.Item, from, row.Manifest));
      try {
        const d = await h.diffs.get(key);
        const summary = el("div", "vh-controls");
        summary.append(el("span", "", label), el("span", "chip", "+ " + d.Added), el("span", "chip", "~ " + d.Modified), el("span", "chip", "− " + d.Removed));
        slot.replaceChildren(summary, el("div", "muted", T("Estimated download before compression") + " · " + d.Bytes.toLocaleString() + " B"));
        if (d.Files?.length) slot.append(el("pre", "vh-files", d.Files.join("\n")));
        if (d.Added + d.Modified + d.Removed > (d.Files?.length || 0)) slot.append(el("div", "muted", T("Showing the first 1,000 files.")));
      } catch (e) { h.diffs.delete(key); slot.textContent = errText(e); }
    });
    controls.append(b);
  }
  option(previous?.Manifest, T("Compare with previous version"));
  if (row.Manifest !== p.Active) option(p.Active, T("Compare with active version"));
  if (!controls.childNodes.length) controls.append(el("span", "muted", T("File changes unavailable")));
}
function versionPane(pane, h, p, i) {
  const row = p.Rows[i];
  const line = el("div", "vh-controls");
  line.append(el("h2", "", date(row.Updated)));
  badges(line, p, row);
  const actions = el("div", "vh-controls");
  versionActions(actions, h, p, row);
  pane.replaceChildren(line, actions, el("h3", "vh-group", T("Author notes")), el("div", "vh-note", row.Notes?.replace(/\[\/?(?:b|i|u|h[1-6]|list|\*|url)(?:=[^\]]*)?\]/gi, "") || T("No author notes")));
  const diff = el("div", "vh-compare");
  pane.append(el("h3", "vh-group", T("File changes")), diff);
  if (i + 1 === p.Rows.length && p.Next) {
    diff.append(link(T("Load previous version"), async () => {
      try { const next = await fetchPage(h, p.Next); diff.replaceChildren(); comparison(diff,h,p,row,next.Rows?.[0]); }
      catch (e) { say("fail",errText(e)); }
    }));
  } else comparison(diff, h, p, row, p.Rows[i + 1]);
}
function versions(host, h, p, paint) {
  const list = el("div", "card vh-index");
  const pane = el("section", "card pad vh-pane");
  const rows = p.Rows || [];
  const query = el("input", "vh-query");
  query.placeholder = T("Search this page");
  query.setAttribute("aria-label", query.placeholder);
  const items = el("div", "vh-items");
  const nav = el("div", "vh-controls");
  function go(offset) { h.offset = offset; h.index = 0; paint(); }
  if (p.Offset) nav.append(link(T("Newer"), () => go(Math.max(0, p.Offset - 30))));
  nav.append(el("span", "muted", (rows.length ? h.offset + 1 : 0) + "–" + (h.offset + rows.length) + " / " + p.Total));
  if (p.Next) nav.append(link(T("Earlier"), () => go(p.Next)));
  if (p.Total > 30) {
    const pages = [];
    for (let n = Math.max(0, h.offset - 3000); n < Math.min(p.Total, h.offset + 3030); n += 30) pages.push({ value: String(n), label: T("Page") + " " + (1 + n / 30) });
    const jump = choiceControl(T("Page"), pages, String(h.offset));
    jump.onchange = () => go(Number(jump.value));
    nav.append(jump);
  }
  list.append(query, items, nav);
  host.replaceChildren(list, pane);
  for (const [i,row] of rows.entries()) {
    const b = el("button", "vh-row");
    b.append(el("span", "vh-date", date(row.Updated)));
    badges(b, p, row);
    b.append(el("span", "vh-summary", title(row)));
    b.onclick = () => {
      h.index = i;
      for (const x of items.children) x.classList.toggle("on", x === b);
      versionPane(pane, h, p, i);
      pane.scrollTop = 0;
    };
    items.append(b);
  }
  query.oninput = () => {
    for (const [i,b] of [...items.children].entries()) b.hidden = ![b.textContent, rows[i].Notes, rows[i].Manifest].join(" ").toLowerCase().includes(query.value.trim().toLowerCase());
    const visible = [...items.children].filter(b => !b.hidden);
    if (!visible.length) pane.replaceChildren(el("div", "muted", T("No matches")));
    else (items.children[h.index]?.hidden ? visible[0] : items.children[h.index])?.click();
  };
  if (rows.length) { items.children[h.index]?.click(); items.children[h.index]?.scrollIntoView({ block: "nearest" }); }
  else pane.append(el("div", "muted", T("No changes recorded")));
}
export function historyPage(w, h, name, close) {
  const head = el("div", "vh-controls vh-head");
  const body = el("div", "vh-wide");
  w.append(head, body);
  function paint() {
    const host = el("div", h.tab ? "card pad vh-activity" : "vh-grid");
    body.replaceChildren(host);
    head.replaceChildren(link("← " + T("Back"), close), el("strong", "", name), tabs(h, paint));
    host.append(el("div", "muted", T("Loading…")));
    if (h.tab) {
      activity(h).then(rows => { host.replaceChildren(); activities(host,rows,false,h); });
      return;
    }
    fetchPage(h,h.offset).then(p => versions(host,h,p,paint)).catch(e => {
      host.replaceChildren(el("div", "muted", errText(e)), link(T("Try again"),paint));
    });
  }
  paint();
}
