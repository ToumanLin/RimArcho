// Examples for the usage guide (16 §2.19): what a page looks like once it has data, for a player
// who has none yet. Each is drawn by the page's own code where that takes data, else in its
// classes, with made-up data held here: nothing is read, asked for or written, and closing the
// stop takes all of it away. Every card says that it is an example.
import { el, T, Tf } from "./state.js";
import { windowView } from "./modsettingswindow.js";
import { historyCard, historyState } from "./version-history.js";
import { switchHTML } from "./copyswitch.js";
import { sourceIcon } from "./icons.js";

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

// ---- Looks: the gallery, then a look in the looks editor (looks.js, lookseditor.js), in their
// classes. Three made-up Mods draw the same two things; the last in the load order covers the others.
const THINGS = { armchair: () => T("armchair"), table: () => T("table"), lamp: () => T("lamp"), plant: () => T("plant pot") };
const modName = (n) => T("Example mod") + " " + "ABC"[n];
const LAST = 2;
let opened = "armchair"; // the look picked in the gallery

export function gallery(picked) {
  const box = sheet("ug-gallery-page"), grid = el("div", "ug-looks"), page = box.firstChild;
  const gal = el("section", "area ug-gallery"), head = el("div", "lk-ghead");
  opened = "armchair";
  head.append(el("b", "mname", modName(0)), el("span", "chip", T("Example")), el("span", "gcnt", Tf("%s looks", 4)), el("span", "gov", Tf("%s overridden", 2)));
  for (const kind of Object.keys(THINGS)) {
    const covered = kind === "armchair" || kind === "table";
    const c = el(covered ? "button" : "div", "lk-card" + (covered ? " two" : "")), th = el("div", "lk-th"), mk = el("div", "lk-mk " + (covered ? "ov" : "in"));
    const pic = (n, tag, own) => { const p = el("div", "lk-tp" + (own ? " own" : "")); p.innerHTML = texture(kind, n); if (tag) p.append(el("span", "lk-tag", tag)); th.append(p); };
    if (covered) pic(LAST, T("In game"));
    pic(0, covered ? T("This Mod") : "", covered);
    if (covered) mk.append(el("span", "w", T("Overridden by")), el("span", "", modName(LAST))); else mk.append(el("span", "", T("In game")));
    c.append(th, el("div", "lk-nm", THINGS[kind]()), mk);
    if (covered) { c.type = "button"; c.onclick = () => { opened = kind; for (const x of grid.children) x.classList.toggle("sel", x === c); picked(); }; }
    grid.append(c);
  }
  gal.append(head, grid);
  page.append(gal);
  return over(box);
}

// look: the looks editor on the look picked: compare, the override chain and Operation. It answers
// as the real one does; did() hears of an apply and an undo.
export function look(did) {
  let sel = 0, chosen = -1; // the Mod selected; the one applied, or none
  const box = sheet("ug-look-page"), l2 = el("div", "lk-l2"), card = (n, name, body, more = "") => {
    const s = el("section", "area"), h = el("div", "head");
    h.append(el("span", "n", String(n)), el("span", "t", name));
    if (more) h.append(el("span", "q", more));
    s.append(h, body);
    return s;
  };
  const cmp = el("div", "ug-cmp"), chain = el("div", "lk-chainbody"), ops = el("div", "lk-opsbody"), right = el("div", "lk-ecol");
  const mid = card(2, T("Compare"), cmp), last = card(3, T("Override chain"), chain, T("Load order"));
  mid.querySelector(".head").append(el("span", "chip", T("Example")));
  right.append(last, card(4, T("Operation"), ops, Tf("For %s", THINGS[opened]())));
  l2.append(mid, right);
  const draw = () => {
    const now = chosen < 0 ? LAST : chosen, other = sel === now ? (now === LAST ? 0 : LAST) : now;
    cmp.replaceChildren(...[[sel, sel === now], [other, other === now]].map(([n, on]) => {
      const p = el("div", "lk-tp"), tag = el("span", "lk-vtag");
      p.innerHTML = texture(opened, n);
      tag.append(el("span", "nm", modName(n)));
      if (on) tag.append(el("b", "ig", T("In game")));
      p.append(tag);
      return p;
    }));
    const row = (tagName, cls, pic, name, line, act) => {
      const r = el(tagName, "lk-cr" + cls), t = el("span", "lk-t" + (pic ? "" : " none")), who = el("div", "who"), l = el("div", "ln2");
      if (pic) t.innerHTML = pic;
      l.append(el("span", "sub", line));
      who.append(el("div", "nm", name), l);
      r.append(t, who, act ? el("b", "ig", T("In game")) : el("span"));
      return r;
    };
    chain.replaceChildren(...[0, 1, 2].map((n) => {
      const r = row("button", n === sel ? " sel" : "", texture(opened, n), modName(n), "#" + [57, 120, 320][n], n === now);
      r.type = "button";
      r.setAttribute("aria-pressed", String(n === sel));
      r.onclick = () => { sel = n; draw(); };
      return r;
    }), el("div", "lk-sep"), row("div", " gen", chosen < 0 ? "" : texture(opened, chosen), "RimArcho Looks Preference",
      chosen < 0 ? T("No choice: the load order decides") : Tf("%s from %s", T("Entire look"), modName(chosen))));
    const line = el("div", "lk-osel"), apply = button(T("Apply"), "btn primary lk-apply"), undo = button(T("Undo"), "btn lk-undo");
    line.append(el("span", "k", T("Selected")), el("span", "v", modName(sel)));
    apply.disabled = sel === now;
    apply.onclick = () => { chosen = sel; draw(); did("apply"); };
    undo.disabled = chosen < 0;
    undo.onclick = () => { chosen = -1; draw(); did("undo"); };
    const add = button(T("Add"), "btn lk-add");
    add.disabled = true;
    ops.replaceChildren(line,
      op(T("Apply in game"), choice(T("Entire look")), apply),
      op(T("Add in game as"), choice(T("Style")), add),
      op("", el("span", "otx", chosen < 0 ? T("No choice for this look") : Tf("This look has a choice for %s", T("This list"))), undo));
  };
  draw();
  box.firstChild.append(l2);
  return over(box);
}
const button = (label, cls) => { const b = el("button", cls, label); b.type = "button"; return b; };
const choice = (text) => el("span", "choice-control ug-choice", text); // the real menus stay shut here
function op(name, ...cells) {
  const o = el("div", "lk-op"), r = el("div", "or");
  if (name) o.append(el("div", "oh", name));
  r.append(...cells);
  o.append(r);
  return o;
}
// over: the example lies on the editor's lists; its head stays in sight, with the way to the real view.
function over(box) { box.classList.add("over-board"); return box; }

// texture: a made-up one: its thing, in the cloth and shape of its Mod.
function texture(kind, n) {
  const [wood, cloth, light, round] = [["#6b4a2f", "#8c5a3c", "#a87350", 3], ["#3d4654", "#4f7a8c", "#73a3b3", 12], ["#4a2f3a", "#a8455a", "#cc6f7f", 20]][n];
  const part = (x, y, w, h, fill, r = round) => `<rect x="${x}" y="${y}" width="${w}" height="${h}" rx="${Math.min(r, w / 2, h / 2)}" fill="${fill}" stroke="#1d1712" stroke-width="2"/>`;
  const dots = (y, xs) => xs.map((x) => `<circle cx="${x}" cy="${y}" r="2.5" fill="#1d1712"/>`).join("");
  const parts = {
    armchair: () => part(26, 78, 7, 12, wood, 2) + part(63, 78, 7, 12, wood, 2) + part(22, 10, 52, 56, cloth) + (n === 1 ? part(30, 17, 36, 30, light) : n === 2 ? dots(28, [34, 48, 62]) : "") +
      part(24, 50, 48, 22, light) + part(12, 40, 16, 42, n ? cloth : wood) + part(68, 40, 16, 42, n ? cloth : wood),
    table: () => part(16, 44, 8, 40, wood, 2) + part(72, 44, 8, 40, wood, 2) + part(8, 28, 80, 22, cloth) + (n === 2 ? dots(39, [28, 48, 68]) : part(18, 33, 60, 6, light, 3)),
    lamp: () => part(44, 40, 8, 40, wood, 2) + part(30, 78, 36, 8, wood, 4) + part(26, 12, 44, 32, light),
    plant: () => `<circle cx="48" cy="32" r="22" fill="#5c8a4a" stroke="#1d1712" stroke-width="2"/>` + part(32, 50, 32, 34, cloth),
  };
  return `<svg viewBox="0 0 96 96" aria-hidden="true">${parts[kind]()}</svg>`;
}

// copies: a Mod's own copies (07 §5.2): the right-click menu makes one, ] and [ or its switch
// change which one the list uses. backup and step are the guide's tries; before a backup
// step makes one, as there is nothing to switch.
export function copies(did) {
  const all = [{ id: "ws", kind: "workshop", label: T("Workshop") }, { id: "own", kind: "copy", label: T("Backup version") }];
  let made = false, on = "ws";
  const card = el("section", "card ug-copies"), list = el("div", "ug-rows"), menu = el("div", "ug-menu"), have = el("div", "ug-have");
  const draw = () => {
    list.replaceChildren(...[0, 1, 2].map((n) => {
      const r = el("div", "row" + (n === 1 ? " cur sel" : ""));
      r.append(el("span", "p", String(12 + n)), el("span", "t", modName(n)));
      if (n === 1 && made) { const sw = el("span"); sw.innerHTML = switchHTML(all, on); r.append(sw); }
      return r;
    }));
    for (const s of list.querySelectorAll(".cs")) s.onclick = () => use(s.dataset.copy);
    menu.replaceChildren(...[T("Tags"), T("Backup this version"), T("Workshop page")].map((label, i) => {
      if (i !== 1) return el("span", "", label);
      const b = button(label, "");
      b.onclick = backup;
      return b;
    }));
    menu.hidden = made;
    have.hidden = !made;
    have.replaceChildren(...all.map((c) => {
      const r = el("div", "ug-copy" + (c.id === on ? " on" : "")), i = el("span", "k");
      i.innerHTML = sourceIcon(c.kind);
      r.append(i, el("span", "t", c.label), el("span", "s", c.id === on ? T("In use") : ""));
      return r;
    }));
  };
  const backup = () => { made = true; draw(); did("backup"); };
  const use = (id) => { if (id !== on) { on = id; draw(); } did("switch"); };
  Object.assign(copies, { backup, step: () => (made ? use(on === "ws" ? "own" : "ws") : backup()) });
  draw();
  const side = el("div", "ug-side");
  side.append(menu, have);
  card.append(title("h2", T("Enabled"), T("Try it: nothing is saved.")), list, side);
  return over(sheet("ug-copies-page", card));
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
