// The question of a list whose game list was left without mods outside RimArcho (07 §4.3
// "Reset"; view.ResetAsk): keep my list, the default, or use the game's. The editor shows it
// above its lists until it is answered (16 §2.5); save and launch ask it, then go on.
import { el, T, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import * as pop from "./popups.js";

// resetBar fills box with the question, or hides it when there is none; answer(action) runs
// the player's choice. A redraw of the same question keeps its buttons, and so their focus.
export function resetBar(box, ask, answer) {
  const sig = ask ? JSON.stringify(ask) + T("keep my list") : "";
  if (box.dataset.sig === sig) return;
  box.dataset.sig = sig;
  box.hidden = !ask;
  box.replaceChildren();
  if (!ask) return;
  const mark = el("span", "ic");
  mark.innerHTML = icon.warn;
  const words = el("div", "t");
  words.append(el("b", "", ask.title), el("span", "", ask.text));
  const acts = el("div", "acts");
  for (const [act, cls] of [[ask.use, ""], [ask.keep, "primary"]]) {
    const b = el("button", "btn " + cls, act.label);
    b.dataset.envWrite = "reset-question";
    b.onclick = async () => {
      for (const x of acts.children) x.disabled = true;
      try { await answer(act); } finally { for (const x of acts.children) x.disabled = false; }
    };
    acts.append(b);
  }
  box.append(mark, words, acts);
}

// askReset asks which list to save or launch; nothing is written before the answer, and esc
// or cancel writes nothing.
export function askReset(what, ask, answer) {
  const title = what === "save" ? T("which list to save?") : T("which list to launch?");
  pop.open("confirm", title, (box, p) => {
    p.modal = true;
    box.append(el("div", "ttl", title));
    const body = el("div", "body"), lines = el("div", "confirm-lines");
    lines.append(el("div", "line", ask.title), el("div", "line", ask.text));
    body.append(lines);
    const btns = el("div", "btns");
    const button = (label, k, cls, run) => {
      const b = el("button", cls, label);
      if (k) b.append(keyCaps(k));
      b.onclick = () => { pop.close(); run(); };
      btns.append(b);
      return b;
    };
    button(T("cancel"), "esc", "", () => {});
    const use = button(ask.use.label, "", "", () => answer(ask.use));
    const keep = button(ask.keep.label, "enter", "go", () => answer(ask.keep));
    use.dataset.envWrite = keep.dataset.envWrite = what;
    box.append(body, btns);
    p.keys = (e) => {
      if (e.key === "Enter" && !btns.contains(document.activeElement)) { e.preventDefault(); keep.click(); }
      return true;
    };
    setTimeout(() => keep.focus(), 0);
  });
}
