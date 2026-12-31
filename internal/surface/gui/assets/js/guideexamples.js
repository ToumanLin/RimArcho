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

// looks: what the looks view reads from (looks.js visit) when the player's list has no look that one
// Mod covers for another: three made-up Mods in view.LooksOverview, LooksGallery and LookDetail's
// shape, so the real gallery and looks editor draw them. The last in the load order covers the others.
const THINGS = { armchair: () => T("armchair"), table: () => T("table"), lamp: () => T("lamp"), plant: () => T("plant pot") };
const modName = (n) => T("Example mod") + " " + "ABC"[n];
const LAST = 2;
const CHAINS = { armchair: [0, 1, 2], table: [0, 2], lamp: [0], plant: [0] }; // the Mods that draw each

export function looks() {
  const ids = Object.keys(CHAINS), of = (n) => ids.filter((id) => CHAINS[id].includes(n)), top = (id) => CHAINS[id].at(-1);
  const none = { applied: 0, notNeeded: 0, asleep: 0, broken: 0, active: 0, skipped: 0, files: 0, bytes: 0, size: "", linked: 0, copied: 0, entry: 0, dir: "" };
  const mod = (n) => ({ pos: n, no: n + 1, id: "example-" + n, ref: "", name: modName(n), kind: "workshop" });
  const overview = { stamp: "example", plan: "", looks: ids.length, overridden: 2, mixed: 0, chosen: 0, noDef: 0, scope: "plan", warnings: 0,
    mods: [0, 1, 2].map((n) => ({ ...mod(n), looks: of(n).length, overridden: of(n).filter((id) => top(id) !== n).length, overriding: 0 })),
    generated: { name: "RimArcho Looks Preference", ...none }, styles: { name: "RimArcho Styles Preference", ...none } };
  const thumb = (n, own) => ({ p: n, s: "single", own });
  const row = (id, n) => ({ id, kind: "plain", title: THINGS[id](), n: CHAINS[id].length, inGame: top(id) === n, overriddenBy: top(id) === n ? "" : modName(top(id)),
    thumbs: top(id) === n ? [thumb(n)] : [thumb(top(id)), thumb(n, true)] });
  return {
    LooksOverview: async () => overview, LooksRefresh: async () => overview, LooksProgress: async () => ({}), BarFilter: async () => null,
    async LooksGallery(pos, filter) {
      const n = +pos || 0, every = of(n).map((id) => row(id, n)), covered = every.filter((r) => r.overriddenBy);
      const rows = filter === "overridden" ? covered : every;
      return { stamp: "example", mod: n, filter, counts: { all: every.length, overridden: covered.length }, rows: rows.length, groups: [{ category: "Things/Building/Furniture", rows }] };
    },
    async LookDetail(id, pos) {
      const chain = CHAINS[id], now = top(id), sel = chain.includes(pos) ? pos : now;
      const file = { rel: `Textures/${id}.png`, format: "PNG", w: 256, h: 256, bytes: 24576, sameAs: -1, preview: true };
      return { stamp: "example", id, kind: "plain", category: "", title: THINGS[id](), selected: sel, scope: "plan",
        providers: chain.map((n) => ({ ...mod(n), slots: ["single"], inGame: n === now })),
        axes: { bodies: [{ body: "", facings: [{ facing: "single", slot: "single", contested: chain.length > 1 }] }], open: "single" },
        slots: [{ slot: "single", facing: "single", inGame: now, maskInGame: -1, contested: chain.length > 1, chain: chain.map((n) => ({ pos: n, file })) }],
        targets: [{ kind: "all", slots: [], preview: { outcome: sel === now ? "inGame" : "apply" } }],
        add: { styles: [{ kind: "style", target: "Animalist", label: "Animalist", ok: true }], variants: [{ kind: "variant", target: "default", label: T("Default look"), ok: true }], entries: [] } };
    },
    texURL: (id, n) => "data:image/svg+xml," + encodeURIComponent(texture(id, n)),
  };
}
const button = (label, cls) => { const b = el("button", cls, label); b.type = "button"; return b; };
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
  return `<svg xmlns="http://www.w3.org/2000/svg" width="256" height="256" viewBox="0 0 96 96">${parts[kind]()}</svg>`;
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
