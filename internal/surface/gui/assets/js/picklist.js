// An ordered choice of several (a settings row of Edit "picks", 16 §2.14): Settings › interface
// › Archo's quick buttons. One row per choice: its number in the order, a check box, its icon
// (or key cap) and name with its key, and what it writes, if anything. The ticked ones come
// first, in their order; the number is the key in Archo's menu. A row is moved by dragging it,
// or with J / K (alt+up / down) when it has the focus; at most `max` are ticked.
import { el, T, Tf, keyCaps } from "./state.js";
import { icon } from "./icons.js";

// parsePicks: the ticked choices of value ("a,b" or "none"), known ones only, each once.
export function parsePicks(value, choices) {
  const out = [];
  for (const id of String(value || "").split(",")) if (choices.includes(id) && !out.includes(id)) out.push(id);
  return out;
}

// movePick moves id one place (dir -1 up, 1 down) among the ticked ones; the order unchanged
// at an end or for one not ticked.
export function movePick(picked, id, dir) {
  const i = picked.indexOf(id), j = i + dir;
  if (i < 0 || j < 0 || j >= picked.length) return picked;
  const out = [...picked];
  [out[i], out[j]] = [out[j], out[i]];
  return out;
}

// pickList draws the list for item it (view.SettingItem); look(id) gives a choice's icon, cap
// and key; save(value) stores the new value ("none" for nothing ticked).
export function pickList(it, look, save) {
  const choices = it.choices || [], max = it.pickMax || choices.length;
  let picked = parsePicks(it.value, choices);
  const box = el("div", "picks");
  box.setAttribute("role", "list");
  box.setAttribute("aria-label", it.label);
  const store = () => save(picked.join(",") || "none");
  const draw = (focus) => {
    const order = [...picked, ...choices.filter((c) => !picked.includes(c))];
    box.replaceChildren(...order.map((id) => row(id)));
    if (focus) box.querySelector(`[data-pick="${focus}"]`)?.focus({ preventScroll: true });
  };
  const row = (id) => {
    const i = choices.indexOf(id), n = picked.indexOf(id), on = n >= 0, a = look(id) || {};
    const r = el("div", "pick" + (on ? "" : " off"));
    r.dataset.pick = id;
    r.setAttribute("role", "listitem");
    r.tabIndex = -1;
    r.append(el("span", "pick-n num", on ? String(n + 1) : ""));
    const cb = el("input");
    cb.type = "checkbox";
    cb.checked = on;
    cb.disabled = !on && picked.length >= max;
    cb.setAttribute("aria-label", it.choiceLabels?.[i] || id);
    if (cb.disabled) cb.title = Tf("At most %d", max);
    cb.onchange = () => {
      picked = cb.checked ? [...picked, id] : picked.filter((x) => x !== id);
      store();
      draw(id);
    };
    r.append(cb);
    const ic = el("span", "pick-ic");
    if (a.icon) ic.innerHTML = icon[a.icon] || "";
    else if (a.cap) ic.append(keyCaps(a.cap));
    r.append(ic, el("span", "pick-name", it.choiceLabels?.[i] || id));
    if (a.key) r.append(keyCaps(a.key));
    const note = it.pickNotes?.[i];
    if (note) {
      const w = el("span", "pick-note");
      w.innerHTML = icon.warn;
      w.append(el("span", "", note));
      r.append(w);
    }
    let cancelDrag;
    if (on) {
      // Composition-hosted WebView2 has no native drop target. Capture the pointer
      // on the pressed row; only a release over another checked row saves.
      let press = null;
      const cancel = () => {
        if (!press) return;
        const { pointer } = press;
        press = null;
        r.classList.remove("drag");
        if (r.hasPointerCapture(pointer)) r.releasePointerCapture(pointer);
      };
      r.onpointerdown = e => {
        if (press || e.button !== 0 || e.isPrimary === false || e.target === cb) return;
        e.preventDefault();
        r.focus({ preventScroll: true });
        r.setPointerCapture(e.pointerId);
        press = { pointer: e.pointerId, y: e.clientY, moving: false };
      };
      r.onpointermove = e => {
        if (press?.pointer !== e.pointerId || press.moving || Math.abs(e.clientY - press.y) < 4) return;
        press.moving = true;
        r.classList.add("drag");
      };
      r.onpointerup = e => {
        if (press?.pointer !== e.pointerId) return;
        const target = press.moving && document.elementFromPoint(e.clientX, e.clientY)?.closest(".pick");
        cancel();
        if (!target || target.parentNode !== box || target === r) return;
        const to = picked.indexOf(target.dataset.pick);
        if (to < 0) return;
        picked = picked.filter(x => x !== id);
        picked.splice(to, 0, id);
        store();
        draw(id);
      };
      r.onlostpointercapture = r.onpointercancel = cancel;
      cancelDrag = cancel;
    }
    r.onkeydown = (e) => {
      if (e.key === "Escape") cancelDrag?.();
      const dir = e.key === "J" || (e.altKey && e.key === "ArrowDown") ? 1 : e.key === "K" || (e.altKey && e.key === "ArrowUp") ? -1 : 0;
      if (dir && on) {
        e.preventDefault();
        e.stopPropagation();
        const next = movePick(picked, id, dir);
        if (next === picked) return;
        picked = next;
        store();
        draw(id);
        return;
      }
      const step = e.key === "ArrowDown" ? 1 : e.key === "ArrowUp" ? -1 : 0;
      if (step && !e.altKey) {
        e.preventDefault();
        e.stopPropagation();
        const rows = [...box.children], at = rows.indexOf(r);
        rows[Math.max(0, Math.min(rows.length - 1, at + step))]?.focus({ preventScroll: true });
      }
      if (e.key === " " && e.target === r && !cb.disabled) { e.preventDefault(); e.stopPropagation(); cb.click(); }
    };
    return r;
  };
  draw();
  return box;
}
