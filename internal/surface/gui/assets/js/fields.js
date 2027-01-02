// The detail's one field list (16 §4.1, §2.9): the plan editor's detail and a copy's
// detail on Mod library draw view.Field rows with it. Address and identifier rows have a copy icon;
// a row's own action opens the location, the page, or the tag bar.
import { el, esc, api, T, Tf, errText, say, fragment } from "./state.js";
import { icon } from "./icons.js";
import { addressLabel } from "./address.js";
import { tagOrderChips } from "./tagorder.js";
import { tagCSS, tagColors } from "./tagcolor.js";
import * as rt from "/wails/runtime.js";

const Clipboard = rt.Clipboard || { SetText: () => Promise.reject(new Error("no clipboard")) };

// Addresses and identifiers show their value with a trailing copy icon.
const copyable = new Set(["id", "package", "path", "workshop", "subscription-url", "subscription-repo"]);

// Address text stays selectable; only its trailing icon copies the full value.
export function copyablePath(node, path) {
  if (!path) return node;
  const display = node.querySelector(".address-text")?.dataset.address ?? (node.textContent || path);
  node.replaceChildren(addressLabel(display));
  node.classList.add("path-copy");
  node.dataset.path = path;
  node.removeAttribute("tabindex");
  node.removeAttribute("role");
  node.title = path;
  node.append(copyButton(path));
  return node;
}

// copyButton is the copy icon by itself: it copies text.
export function copyButton(text) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "address-copy";
  button.innerHTML = icon.copy;
  button.title = T("Copy");
  button.setAttribute("aria-label", T("Copy") + ": " + text);
  button.addEventListener("mousedown", e => e.stopPropagation());
  button.addEventListener("click", e => { e.preventDefault(); e.stopPropagation(); copy(text, button); });
  button.addEventListener("keydown", e => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault(); e.stopPropagation();
    if (!e.repeat) button.click();
  });
  return button;
}

// Only editable local addresses open a picker; the copy icon remains independent.
export function editablePath(node, choose, file = false) {
  const paths = node.classList.contains("path-copy") ? [node] : node.querySelectorAll(".path-copy");
  for (const path of paths) {
    openableAddress(path, choose, T(file ? "Click to choose a file" : "Click to choose a folder"));
  }
  return node;
}

// openableAddress: a click on the text runs run (what the field's button does, label), selected
// text stays selected; the copy icon remains independent. Player request, 2027-01-02: the
// button is a small icon away from the address it opens.
export function openableAddress(node, run, label) {
  const text = node.querySelector(".address-text");
  if (!text) return node;
  text.classList.add("address-pick");
  text.tabIndex = 0; text.setAttribute("role", "button");
  text.title = node.dataset.path + "\n" + label;
  text.setAttribute("aria-label", text.title);
  text.onclick = e => {
    e.preventDefault(); e.stopPropagation();
    const selection = globalThis.getSelection?.();
    if (!selection || selection.isCollapsed || !text.contains(selection.anchorNode)) run();
  };
  text.onkeydown = e => {
    if (e.key !== "Enter" && e.key !== " ") return;
    e.preventDefault(); e.stopPropagation(); if (!e.repeat) run();
  };
  return node;
}

// Render known paths before splitting facts, preserving spaces (even double spaces)
// inside a filename. Paths may also be { text, path } to resolve a displayed relative
// filename. The fallback recognises rooted paths and web URLs in legacy output.
export function pathContent(node, text, paths = []) {
  text = String(text ?? "");
  node.replaceChildren();
  const known = [...new Map(paths.filter(Boolean)
    .map(p => typeof p === "string" ? { text: p, path: p } : p)
    .filter(p => p.text && p.path).map(p => [p.text, p])).values()]
    .sort((a, b) => b.text.length - a.text.length);
  const append = (value, path = value) => {
    const span = document.createElement("span");
    span.textContent = value;
    node.append(copyablePath(span, path));
  };
  // A web address ends before trailing punctuation and an unmatched ")": the one that closes
  // a Markdown link ([text](https://…/CHANGELOG.md)) or a sentence's parenthesis (VM round
  // 2026-11-05: the release notes' copy button copied ".../CHANGELOG.md)", a 404).
  const urlEnd = url => {
    if (!/^(?:https?|steam):\/\//i.test(url)) return url;
    for (;;) {
      const last = url.slice(-1);
      if (".,;:!?".includes(last)) { url = url.slice(0, -1); continue; }
      if (last === ")" && (url.match(/\(/g) || []).length < (url.match(/\)/g) || []).length) { url = url.slice(0, -1); continue; }
      return url;
    }
  };
  const plain = value => {
    // steam:// is an address too: with no program for it, the player opens it elsewhere (VM
    // round 13, finding 5). Legacy command/task text has no metadata. Rooted paths and web addresses
    // need a clear boundary; shortcuts do not qualify. An address ending in a placeholder
    // port (http://127.0.0.1:<port>) stays whole (regression 2026-12-11 L1 bug 1). An
    // apostrophe is part of a folder's name (C:\Users\O'Brien\saves, C:\Mods\Players' Pack\x; review of 2026-12-04): a path
    // in double quotes ends only at the closing ", one in single quotes at the last ' that a
    // boundary follows, and one without quotes before a quote that opens (" 'Alpha'").
    const rooted = /(^|[\s("'\uff08\uff1a])((?:(?:https?|steam):\/\/[^\s<>"'\uff08\uff1f\u3002\uff1b\uff0c\uff09]+(?:<[a-z]+>)?)|(?:(?:[a-z]:[\\/]|\\\\[^\\\s]+\\|\/[^/\s:]+\/)[^<>"|\n]*?)(?=[:;]\s|:\d+\b|\s'|["?\uff1f\u3002\uff1b\uff0c\uff09]|$))/gi;
    // where a quoted path ends: the index of its closing quote in part, or -1
    const closing = (part, start, quote) => {
      if (quote === '"') return part.indexOf('"', start);
      const opens = part.slice(start).search(/\s'/); // another quoted text begins
      const limit = opens < 0 ? part.length : start + opens;
      let last = -1;
      for (let i = part.indexOf("'", start); i >= 0 && i < limit; i = part.indexOf("'", i + 1)) {
        if (i + 1 === part.length || /[\s.,;:!?)\uff09\uff1f\u3002\uff1b\uff0c]/.test(part[i + 1])) last = i;
      }
      return last;
    };
    for (const part of value.split(/( {2,}|\n| → )/)) {
      if (!part) continue;
      let at = 0, m;
      rooted.lastIndex = 0;
      while ((m = rooted.exec(part))) {
        const start = m.index + m[1].length;
        let hit = urlEnd(m[2]);
        // a path in quotes (a running game's refusal, 09 §4): the marked path shows
        // where it ends, so the quotes are left out of the window's text
        const quote = (m[1] === '"' || m[1] === "'") && !/^(?:https?|steam):/i.test(hit) ? m[1] : "";
        const close = quote ? closing(part, start, quote) : -1;
        if (close > start) hit = part.slice(start, close);
        const quoted = quote !== "" && part[start + hit.length] === quote;
        if (start - (quoted ? 1 : 0) > at) node.append(part.slice(at, start - (quoted ? 1 : 0)));
        append(hit); at = start + hit.length + (quoted ? 1 : 0);
        rooted.lastIndex = Math.max(rooted.lastIndex, at);
        if (m[0] === "") rooted.lastIndex++;
      }
      if (part.slice(at)) node.append(part.slice(at));
    }
  };
  let at = 0;
  while (at < text.length) {
    let next = -1, found;
    for (const p of known) {
      const i = text.indexOf(p.text, at);
      if (i >= 0 && (next < 0 || i < next)) { next = i; found = p; }
    }
    if (next < 0) { plain(text.slice(at)); break; }
    plain(text.slice(at, next)); append(found.text, found.path); at = next + found.text.length;
  }
  return node;
}

// fieldList draws fields; acts.bare leaves out the rows' buttons (the compact details have them
// in their action area, 16 §4.1); acts.tags runs the tag bar, acts.folder opens the location,
// acts.tagOrder(list) saves the tags' order after a drag, acts.openTag(tag) shows a tag in
// the Tag manager (16 §2.9).
export function fieldList(fields, acts = {}) {
  const box = el("div", "fields");
  for (const f of fields || []) {
    const r = el("div", "frow " + f.kind);
    r.append(el("span", "k", f.label));
    const v = el("span", "v");
    if (f.items && f.items.length) {
      for (const x of f.items) {
        const line = el("span", "dep " + x.state);
        // a conflict another enabled Mod makes work together (x.by) is fine (05 §4.3)
        const ok = acts.compact ? "" : icon.ok;
        const ic = { enabled: f.kind === "conflicts" && !x.by ? icon.err : ok, disabled: acts.compact && f.kind === "conflicts" ? "" : icon.warn, missing: f.kind === "conflicts" ? ok : icon.err }[x.state] || "";
        // a translation pack on the Workshop (05 §5.8): its subscribers, the number first
        const note = x.state === "available" ? (x.count ? "  " + T("%s subscribers").replace("%s", x.count.toLocaleString()) : "  " + T("On the Workshop")) :
          x.state === "disabled" ? T(" (not enabled)") : x.state === "missing" ? T(" (not installed)") : x.by ? T(" (made compatible by %s)").replace("%s", x.by) : x.for ? T(" (in place of %s)").replace("%s", x.for) : "";
        line.innerHTML = ic + `<span class="n">${esc(x.name)}</span>` + (note ? `<span class="dim">${esc(note)}</span>` : "");
        v.append(line);
      }
    } else if (f.kind === "security") {
      // Capability (05 §5.7): describe potential actions, not observed activity.
      const ok = acts.compact ? "" : icon.ok;
      const ic = { high: icon.err, medium: icon.warn, info: ok, none: ok }[f.extra] || "";
      const lv = el("span", "dep " + (f.extra || ""));
      lv.innerHTML = ic;
      lv.title = f.value;
      // the sentence only when it says more than the icon and the chips
      if (f.extra === "high" || f.extra === "medium" || f.extra === "unknown" || f.extra === "unscanned" || !(f.list && f.list.length)) lv.append(el("span", f.extra === "unscanned" || f.extra === "unknown" ? "dim" : "", f.value));
      if (ic || lv.firstChild) v.append(lv);
      else v.title = f.value;
      for (const c of f.list || []) v.append(el("span", "field-capability", c));
    } else if (f.kind === "tags") {
      if (!f.list || !f.list.length) { if (!f.auto || !f.auto.length) v.append(el("span", "dim", T("None"))); }
      else if (acts.tagOrder && f.list.length > 1 || acts.openTag) v.append(tagOrderChips(f.list, acts.tagOrder || (() => {}), "chip tag-chip", acts.openTag || null));
      else for (const t of f.list) v.append(tagChip(t));
      // suggested tags after the player's (07 §6.1): outlined, the reason on hover, a click answers
      for (const s of f.auto || []) v.append(autoChip(s, f.target));
    } else {
      const t = el("span", "", f.value || "—");
      if (f.value && copyable.has(f.kind)) {
        copyablePath(t, f.value);
        // the field's first page or folder: the Workshop's web page before the Steam client's
        const open = fieldActions(f).find((a) => a.act === "url" || a.act === "folder" && acts.folder);
        if (open) openableAddress(t, () => runFieldAction(open, f, acts), open.label);
      }
      v.append(t);
      if (f.tracking) v.append(el("span", "field-tracking", f.tracking));
      if (f.extra) v.append(el("span", "dim", `  (${f.extra})`));
    }
    r.append(v);
    // acts.bare: the row shows its value only; its actions are in the details' action area
    // (detail.js), all but a link's own "Show location"
    const actions = fieldActions(f).filter((a) => !acts.bare || a.act === "linked");
    const bar = actions.length > 1 ? el("span", "facts-acts") : r;
    for (const a of actions) {
      const b = el("button", "fact", a.label);
      if (a.act === "tags") b.dataset.envWrite = a.act;
      if (a.act === "steam") b.title = "ctrl+s";
      b.onclick = () => runFieldAction(a, f, acts);
      bar.append(b);
    }
    if (bar !== r) r.append(bar);
    box.append(r);
  }
  return box;
}

// fieldActions: a field's buttons, its own first.
export function fieldActions(f) {
  return [...(f.act ? [{ act: f.act, label: f.actLabel }] : []), ...(f.actions || [])];
}

// runFieldAction runs a field's button a (the row's, or the details' action area's).
export function runFieldAction(a, f, acts = {}) {
  if (a.act === "url") return api.OpenURL(f.url).then(() => say("ok", T("Page opened")), (e) => say("fail", errText(e)));
  if (a.act === "steam") return api.OpenSteamWorkshop("ws:" + f.value).then((t) => say("ok", t), (e) => say("fail", errText(e)));
  // Mod library › Mod settings at this Mod's files (main.js opens it)
  if (a.act === "settings") return document.dispatchEvent(new CustomEvent("open-mod-settings", { detail: f.target }));
  // another manager's link into the game: open where it is and say whose (16 §2.9)
  if (a.act === "linked") return api.ShowLink(f.target).then((t) => say("", t), (e) => say("fail", errText(e)));
  // a translation pack's answers (05 §5.8): user rules, remembered; rules.js does them
  // report a suspicious Workshop Mod (16 §4.5): main.js opens the report dialog
  if (a.act === "suspect") return document.dispatchEvent(new CustomEvent("report-suspect", { detail: a.arg }));
  if (a.act.startsWith("pack-")) return document.dispatchEvent(new CustomEvent("pack-answer", { detail: { act: a.act, target: f.target, arg: a.arg } }));
  if (acts[a.act]) return acts[a.act](f);
}

const copyTimers = new WeakMap();

// Copy feedback stays inside address buttons; other copy actions keep their text tip.
// Without a node the caller says what was copied. Every copy in the window goes through here.
export async function copy(text, node) {
  let ok = false;
  // the window's own clipboard (Wails), else the page's, else the old way
  try { await Clipboard.SetText(text); ok = true; } catch { /* not in the window */ }
  if (!ok) try { await navigator.clipboard.writeText(text); ok = true; } catch {
    const t = el("textarea");
    t.value = text;
    t.style.position = "fixed";
    t.style.opacity = "0";
    document.body.append(t);
    const focused = document.activeElement;
    t.select();
    try { ok = document.execCommand("copy"); } catch { ok = false; }
    t.remove();
    focused?.focus({ preventScroll: true });
  }
  if (!ok) { say("fail", T("Couldn't copy")); return false; }
  if (!node) return true;
  if (node.classList.contains("address-copy")) {
    clearTimeout(copyTimers.get(node));
    node.innerHTML = icon.ok;
    node.title = T("Copied");
    node.setAttribute("aria-label", T("Copied"));
    node.dataset.copied = "true";
    const status = document.createElement("span");
    status.className = "address-status"; status.setAttribute("role", "status");
    status.textContent = T("Copied"); node.append(status);
    copyTimers.set(node, setTimeout(() => {
      node.innerHTML = icon.copy; node.title = T("Copy");
      node.setAttribute("aria-label", T("Copy") + ": " + text);
      delete node.dataset.copied;
      copyTimers.delete(node);
    }, 1600));
    return true;
  }
  const row = node.closest(".frow") || node.parentNode;
  if (!row || !node.isConnected) return;
  const old = row.querySelector(".copied");
  if (old) old.remove();
  const tip = el("span", "copied", T("Copied"));
  tip.setAttribute("role", "status");
  node.after(tip);
  setTimeout(() => tip.remove(), 1600);
}

// autoChip is a suggested tag (07 §6.1): the tag chip outlined instead of filled; the
// reason on hover; a click opens what to do with it (popups.autoTagMenu).
function autoChip(s, ref) {
  const c = el("button", "chip tag-chip auto", s.name);
  c.type = "button";
  const css = s.mapped ? tagCSS(tagColors()[s.name.toLowerCase()]) : "";
  if (css) c.style.setProperty("--tag-c", css);
  // a sub-tag names its top-level tag first: Quality of life › Pawn control
  const why = (s.parent ? s.parent + " › " + s.name + " · " : "") + fragment(s.why);
  c.title = Tf("Suggested: %s", why);
  c.setAttribute("aria-label", Tf("Suggested tag %s: %s", s.name, why));
  c.onclick = async (e) => {
    const r = c.getBoundingClientRect();
    const pop = await import("./popups.js");
    pop.autoTagMenu(r.left, r.bottom + 2, c, ref, s, e.detail === 0);
  };
  return c;
}

// tagChip is a tag in the tag field, in its colour when it has one (16 §2.5).
function tagChip(t) {
  const c = el("span", "chip tag-chip", t);
  const css = tagCSS(tagColors()[t.toLowerCase()]);
  if (css) c.style.setProperty("--tag-c", css);
  return c;
}
