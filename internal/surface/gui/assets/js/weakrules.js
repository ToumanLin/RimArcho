// The weaker order preferences one by one (GitHub #82, 08 §1.3): Can it run's weaker item
// and a sort's "show which" open this. Each says who asks for it, why it counts as weaker
// (so it is neither counted nor warned about), whether the sort meets it, and what making
// it the player's own rule would make the sort give up; its button makes it one.
import { api, el, T, say, errText } from "./state.js";
import { needText, needParts } from "./needtext.js";
import * as pop from "./popups.js";

// showWeakRules opens the panel for keys (order.violated keys); changed runs after each rule
// added, so the page behind shows it strong. line: a line above the list (the sort's own).
export function showWeakRules(keys, changed, line = "") {
  const body = el("div", "weak-rules");
  if (line) body.append(el("div", "sub", line));
  const list = el("div", "weak-list");
  list.append(el("div", "muted", T("Checking each one…")));
  body.append(list);
  pop.panel(T("Weaker order preferences"), body, "", null, "weak-rules-pop", "", null);
  const closed = () => !body.isConnected;
  const draw = (panel) => {
    list.replaceChildren();
    if (!panel.rules?.length) { list.append(el("div", "muted", T("None left: the list meets them"))); return; }
    for (const r of panel.rules) list.append(ruleRow(r, async (b) => {
      b.disabled = true;
      try {
        say("ok", await api.DoAction(r.raise, 0));
        const fresh = await api.WeakRules(keys);
        if (!closed()) draw(fresh);
        changed?.();
      } catch (e) { b.disabled = false; say("fail", errText(e)); }
    }));
  };
  api.WeakRules(keys).then((p) => { if (!closed()) draw(p); }, (e) => {
    if (!closed()) list.replaceChildren(el("div", "warn", errText(e)));
  });
}

// ruleRow: the sentence with its Mods as links, then who asks, why weaker, and what making
// it the player's rule costs; raise runs the button.
function ruleRow(r, raise) {
  const row = el("div", "weak-rule");
  row.append(needText("div", "title word-facts", r.text, r.content, () => pop.close()));
  row.append(el("div", "why", r.source));
  row.append(el("div", "why sub", r.why));
  if (!r.met) row.append(el("div", "why sub", T("The sort gives it up: it closes a loop with stronger rules")));
  const foot = el("div", "weak-foot");
  if (r.raised) foot.append(el("span", "muted", T("Already your rule")));
  else if (r.raise) {
    const cost = el("div", "weak-cost");
    if (!r.breaks?.length) cost.append(el("span", "ok", T("Making it your rule breaks no other rule")));
    else {
      cost.append(el("span", "warn", T("Making it your rule makes the sort give up:")));
      cost.append(needParts({ parts: r.breaks, content: { parts: r.breaksContent } }, () => pop.close()));
    }
    row.append(cost);
    const b = el("button", "btn" + (r.breaks?.length ? "" : " primary"), r.raise.label);
    b.title = r.raise.tip || "";
    b.dataset.envWrite = "raise-rule";
    b.onclick = () => raise(b);
    foot.append(b);
  }
  if (foot.children.length) row.append(foot);
  return row;
}
