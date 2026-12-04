// Change notes (16 §2.9, §4.1): what the author wrote about an update, from the Workshop's
// change notes, a repository's releases or commits, or a changelog file in the Mod
// (API.ChangeNotes, view.ChangeNotes). The cache answers at once; "not cached" asks again
// with the network once the cursor has rested. The text is the description's safe blocks.
import { el, api, T, Tf, say, errText } from "./state.js";
import { blocks } from "./detail.js";

const REST = 450; // ms the cursor rests before the network is asked

// notesSection fills host with the notes of an update. A later call for the same host drops
// the earlier answer, and a host taken off the page (the cursor moved on) asks nothing more;
// sections on screen together do not cancel each other. opts: which ("update", "pending",
// "latest"), before, after (an update's snapshots), compact (the Mod details' three lines),
// noLink (the head already opens the change notes).
const gens = new WeakMap(); // host → its newest call
export function notesSection(host, id, opts = {}) {
  const my = (gens.get(host) || 0) + 1;
  gens.set(host, my);
  const live = () => gens.get(host) === my && host.isConnected !== false;
  const ask = async (fetch) => api.ChangeNotes(id, opts.which || "update", opts.before || 0, opts.after || 0, fetch);
  ask(false).then((n) => {
    if (!live()) return;
    draw(host, n, opts);
    if (n && n.state === "not cached") {
      setTimeout(() => {
        if (!live()) return;
        ask(true).then((m) => { if (live()) draw(host, m, opts); }).catch(() => {});
      }, REST);
    }
  }).catch(() => { if (live()) host.replaceChildren(); });
}

function draw(host, n, opts) {
  host.replaceChildren();
  if (!n || (!n.source && !n.entries?.length)) return;
  if (opts.compact) return drawCompact(host, n);
  // the Updates detail: each entry with its date and title above its text, a hairline on
  // the left tying them to the update; long text folds after 8 lines
  const box = el("div", "cn");
  const head = el("div", "cn-head");
  head.append(el("span", "cn-title", T("what the author wrote")));
  // where they come from, whether they are the newest, when read: each its own word
  for (const x of [n.from, n.latest ? T("the newest") : "", n.read]) if (x) head.append(el("span", "cn-from word-facts", x));
  if (n.link && !opts.noLink) head.append(openLink(n));
  box.append(head);
  if (n.say) box.append(el("div", "cn-say word-facts" + (offState(n) ? " off" : ""), n.say));
  if (n.entries?.length) {
    const list = el("div", "cn-list");
    for (const e of n.entries) list.append(fullEntry(e, n));
    box.append(list);
  }
  const more = [moreNotes(n.older || 0), ...(n.more || [])].filter(Boolean);
  if (more.length) box.append(el("div", "cn-more word-facts", more.join(T(", "))));
  host.append(box);
}

// moreNotes words the entries not listed: one count, whoever left them out.
const moreNotes = (k) => (k === 1 ? T("1 more note") : k > 1 ? Tf("%d more notes", k) : "");

const offState = (n) => n.state && n.state !== "not cached" && n.state !== "no range";

function fullEntry(e, n) {
  const x = el("div", "cn-entry");
  const top = el("div", "cn-top");
  if (e.date) top.append(el("span", "cn-date", e.date));
  if (e.title) top.append(el(n.commits ? "span" : "b", "cn-name word-facts", e.title));
  x.append(top);
  if (e.blocks?.length) x.append(body(e.blocks, 8));
  return x;
}

// the Mod details: one line an entry (date, title or first words), the newest open, three
// at most; a click opens another
function drawCompact(host, n) {
  const box = el("div", "cn cn-compact");
  const h = el("div", "sub word-facts", T("latest update notes"));
  if (n.from) h.append(el("span", "desc-note", n.from));
  box.append(h);
  if (!n.entries?.length) {
    if (!n.say) return;
    box.append(el("div", "cn-say word-facts" + (offState(n) ? " off" : ""), n.say));
    host.append(box);
    return;
  }
  const list = el("div", "cn-list cn-lines");
  n.entries.slice(0, 3).forEach((e, i) => list.append(lineEntry(e, i === 0, n)));
  box.append(list);
  const more = [moreNotes(Math.max(0, n.entries.length - 3) + (n.older || 0)), ...(n.more || [])].filter(Boolean);
  if (more.length) box.append(el("div", "cn-more word-facts", more.join(T(", "))));
  host.append(box);
}

function lineEntry(e, open, n) {
  const x = el("div", "cn-line" + (open ? " open" : ""));
  // without a title the row shows the first words: the open text goes on after them
  const rest = e.title ? e.blocks || [] : afterFirst(e.blocks);
  const b = el("button", "cn-row");
  b.type = "button";
  if (e.date) b.append(el("span", "cn-date", e.date)); // a changelog file's sections have none
  b.append(el("span", "cn-first word-facts", e.title || firstWords(e.blocks)));
  const can = rest.length && !n.commits;
  if (can) {
    b.setAttribute("aria-expanded", open ? "true" : "false");
    b.append(el("span", "chev", open ? "▾" : "▸"));
    b.onclick = () => {
      const on = x.classList.toggle("open");
      b.setAttribute("aria-expanded", on ? "true" : "false");
      b.querySelector(".chev").textContent = on ? "▾" : "▸";
      if (on && !x.querySelector(".cn-body")) x.append(body(rest, 0));
    };
  } else b.disabled = true;
  x.append(b);
  if (open && can) x.append(body(rest, 0));
  return x;
}

function body(bs, clampLines) {
  const d = el("div", "cn-body desc");
  blocks(d, bs);
  if (clampLines) {
    d.classList.add("clamp");
    d.style.setProperty("--cn-lines", clampLines);
    requestAnimationFrame(() => {
      if (d.scrollHeight <= d.clientHeight + 2) { d.classList.remove("clamp"); return; }
      const more = el("button", "btn link small cn-unfold", T("show all"));
      more.type = "button";
      more.onclick = () => { d.classList.remove("clamp"); more.remove(); };
      d.after(more);
    });
  }
  return d;
}

// afterFirst: the blocks after the first one with words, without the breaks that follow it.
function afterFirst(bs) {
  const all = bs || [];
  let i = all.findIndex((b) => (b.Spans || []).some((s) => s.Text.trim()));
  if (i < 0) return [];
  i++;
  while (i < all.length && all[i].Kind === 0 && !(all[i].Spans || []).length) i++;
  return all.slice(i);
}

function firstWords(bs) {
  for (const b of bs || []) {
    const t = (b.Spans || []).map((s) => s.Text).join("").trim();
    if (t) return t;
  }
  return "";
}

function openLink(n) {
  const a = el("button", "btn link small cn-open", n.source === "workshop" ? T("on the Workshop") : T("on the website"));
  a.type = "button";
  a.title = n.link;
  a.onclick = () => api.OpenURL(n.link).catch((e) => say("fail", errText(e)));
  return a;
}
