// Examples for the usage guide (16 §2.19): what a page looks like once it has data, for a player
// who has none yet. Each is drawn by the page's own code where that takes data, else in its
// classes, with made-up data held here: nothing is read, asked for or written, and closing the
// stop takes all of it away. Every card says that it is an example.
import { el, T, Tf } from "./state.js";
import { windowView } from "./modsettingswindow.js";
import { historyCard, historyState } from "./version-history.js";

// sheet covers the page (#body, outside #screen: a page that is still being read draws under
// it and does not take it away).
function sheet(cls, ...parts) {
  const box = el("div", "ug-example"), page = el("div", "page " + cls);
  page.append(...parts);
  box.append(page);
  return box;
}
// title: the example's name with the word that says what it is, and what that means here
function title(tag, name, why, cls = "") {
  const head = el("div", "ug-ex-head"), h = el(tag, cls, name);
  head.append(h, el("span", "chip", T("Example")), el("p", "muted", why));
  return head;
}

// options: a Mod's settings window with switches and a slider. It answers as the page does; the
// values live in this function.
export function options() {
  const rows = [
    { kind: "checkbox", name: "a", label: T("Show damage numbers"), value: "True", edit: "bool" },
    { kind: "checkbox", name: "b", label: T("Warn before a raid"), value: "False", edit: "bool" },
    { kind: "slider", name: "c", label: T("Crop growth speed"), labelTop: true, value: "1.2", min: "0.5", max: "3", note: "", edit: "number" },
  ];
  const card = el("section", "card ms-inspect"), body = el("div", "ms-body"), win = el("div", "ms-winbox");
  const draw = (focus) => {
    win.replaceChildren(windowView({ layout: { dir: "rows", items: rows.map((row) => ({ row, gap: 8 })) } }, {
      editing: true, change(row, value) { row.value = value; draw(row.name); },
    }));
    if (focus) win.querySelector(`[data-wname="${focus}"]`)?.focus({ preventScroll: true });
  };
  draw();
  const head = el("div", "ms-dhead");
  head.append(title("h2", T("Example mod"), T("Try it: nothing is saved.")));
  body.append(win);
  card.append(head, body);
  return sheet("modsettings", card);
}

// looks: one thing three Mods draw; a press shows another one's texture, as an apply in the
// looks editor does. picked() hears of it.
export function looks(picked) {
  const card = el("section", "card ug-look"), big = el("div", "lk-tp"), chain = el("div", "ug-chain");
  const rows = [0, 1, 2].map((n) => {
    const row = el("button", "lk-cr"), pic = el("span", "lk-t"), who = el("span", "who");
    row.type = "button";
    pic.innerHTML = armchair(n);
    who.append(el("span", "nm", T("Example mod") + " " + "ABC"[n]));
    row.append(pic, who, el("span", "ig", T("In game")));
    row.onclick = () => { show(n); picked(); };
    return row;
  });
  const show = (n) => {
    big.innerHTML = armchair(n);
    rows.forEach((r, i) => { r.classList.toggle("sel", i === n); r.setAttribute("aria-pressed", String(i === n)); });
  };
  show(2); // the last in the load order, until the player chooses
  chain.append(...rows);
  card.append(title("h2", T("Example armchair"), T("Try it: nothing is saved.")), big, chain);
  const box = sheet("ug-looks", card);
  box.classList.add("over-board"); // the editor's head stays in sight: the way to the real view is there
  return box;
}
// armchair: a made-up texture, one a Mod: its wood, its cloth and its shape.
function armchair(n) {
  const [wood, cloth, light, round] = [["#6b4a2f", "#8c5a3c", "#a87350", 3], ["#3d4654", "#4f7a8c", "#73a3b3", 12], ["#4a2f3a", "#a8455a", "#cc6f7f", 20]][n];
  const part = (x, y, w, h, fill, r = round) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${Math.min(r, w / 2, h / 2)}" fill="${fill}" stroke="#1d1712" stroke-width="2"/>`;
  return `<svg viewBox="0 0 96 96" aria-hidden="true">${part(26, 78, 7, 12, wood, 2)}${part(63, 78, 7, 12, wood, 2)}${part(22, 10, 52, 56, cloth)}` +
    `${n === 1 ? part(30, 17, 36, 30, light) : ""}${n === 2 ? [34, 48, 62].map((x) => `<circle cx="${x}" cy="28" r="2.5" fill="#1d1712"/>`).join("") : ""}` +
    `${part(24, 50, 48, 22, light)}${part(12, 40, 16, 42, n ? cloth : wood)}${part(68, 40, 16, 42, n ? cloth : wood)}</svg>`;
}

// history: a Mod's Versions or Activity (tab 1), in the history card of its full details.
export function history(tab = 0) {
  const day = 24 * 60 * 60 * 1000, at = (days) => new Date(Date.now() - days * day).toISOString();
  const copy = { id: "example", ref: "", label: "" };
  const row = (n, days, Notes) => ({ Manifest: String(n), Updated: at(days), Notes, Current: n === 3 });
  const h = Object.assign(historyState(copy.id), {
    tab, pauses: {}, saveWorkshop() {}, // the buttons show; the guide lets no press reach them
    locals: new Map([[copy.id, Promise.resolve([
      { day: shortDay(at(20)), text: T("Switched version"), note: "", shared: false },
      { day: shortDay(at(20)), text: T("code changed"), note: "", shared: false, scan: true },
      { day: shortDay(at(90)), text: T("New subscription from Workshop"), note: "", shared: false, scan: true },
    ])]]),
  });
  h.pages.set(0, Promise.resolve({ Item: "1", Offset: 0, Next: 0, Total: 3, Current: "2", Latest: "3", Installed: ["2"], CanPause: true,
    SourceID: copy.id, SourceRef: copy.id, InPlan: true,
    Rows: [row(3, 4, T("New furniture and textures")), row(2, 20, T("Fixed an error when a save loads")), row(1, 90, T("First release"))] }));
  const card = el("section", "card pad fd-hist");
  card.append(title("h2", T("Example mod"), T("Your own mods have this in their full details.")));
  historyCard(card, h, copy, null, () => {});
  return sheet("mod-page", card);
}
const shortDay = (iso) => new Intl.DateTimeFormat(document.documentElement?.lang || undefined, { year: "numeric", month: "short", day: "numeric" }).format(new Date(iso));

// save: what All saves says about a save: whether it loads, and what each Mod holds in it.
export function save(reading) {
  const mid = el("section", "card sv-mid"), right = el("section", "card sv-right"), grid = el("div", "ug-ex-save");
  const head = el("div", "sv-head"), load = el("div", "sv-sect sv-load"), bar = el("div", "sv-fixbar warn");
  head.append(title("h2", T("Example save"), reading ? T("Your own saves are still being read.") : T("Your own saves show here once you have played."), "sv-name"));
  bar.append(el("span", "t", T("Content will be lost")));
  const issue = el("div", "sv-iss warning"), kept = Tf("Loading without it loses %s", T("buildings"));
  issue.append(el("span", "sign m", "−"), el("span", "h", T("Example mod") + T(": ") + T("not in the list")), el("span", "c", kept));
  load.append(el("h3", "", T("Can it load?")), bar, issue);
  mid.append(head, load);
  const needs = el("div", "sv-sect sv-content"), split = el("div", "sv-nbar"), list = el("div", "sv-needs");
  for (const [key, label, hint, mods] of [
    ["breaks", T("Breaks the save"), T("Removing one can stop the save loading: it holds the mod's pawns, factions or code"), 2],
    ["loses", T("Loses content"), T("The save loads without one, but its buildings, items, floors, biomes and the like are gone"), 5],
    ["safe", T("Safe to remove"), T("Not used in this save."), 14],
  ]) {
    const part = el("i", "k-" + key), group = el("section", "sv-need k-" + key), line = el("div", "gh");
    part.style.flex = String(mods);
    split.append(part);
    line.append(el("i", "dot"), el("span", "l", label), el("span", "k", String(mods)));
    group.append(line, el("p", "hint", hint));
    list.append(group);
  }
  needs.append(el("h3", "", T("What this save needs")), split, list);
  right.append(needs);
  grid.append(mid, right);
  return sheet("saves", grid);
}
