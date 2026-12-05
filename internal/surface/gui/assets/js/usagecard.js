// The daily usage count's one-time question (16 §2.14 "Usage count"): for an install that
// never chose, one quiet card in the corner, drawn as the slow-check card: the question, what
// would be sent and its exact record, and "count it" / "no thanks" of equal weight. Closing
// it is not an answer and it never comes back (the window recorded that it asked); Settings ›
// About changes the choice. It never takes focus.
import { el, T, api } from "./state.js";
import { icon } from "./icons.js";

let card = null;

export function usageCard(ev) {
  card?.remove();
  card = el("section", "slow-check usage-card");
  card.setAttribute("role", "status");
  card.setAttribute("aria-label", ev.ask);
  const head = el("div", "slow-check-head usage-card-head");
  const ask = el("span", "slow-check-ask usage-card-ask", ev.ask);
  const close = el("button", "btn quiet icon slow-check-close");
  close.innerHTML = icon.close;
  close.title = T("decide later in Settings");
  close.setAttribute("aria-label", close.title);
  head.append(ask, close);
  const text = el("div", "usage-card-text", ev.text);

  const pre = el("pre", "slow-check-preview", ev.preview);
  pre.hidden = true;
  const btns = el("div", "slow-check-btns");
  const yes = el("button", "btn", T("count it"));
  const no = el("button", "btn", T("no thanks"));
  const show = el("button", "btn quiet slow-check-show");
  show.innerHTML = icon.chev;
  show.append(el("span", "", T("what is sent")));
  show.setAttribute("aria-expanded", "false");
  show.onclick = () => {
    pre.hidden = !pre.hidden;
    show.setAttribute("aria-expanded", String(!pre.hidden));
    card.classList.toggle("open", !pre.hidden);
  };
  btns.append(yes, no, show);
  card.append(head, text, btns, pre);

  const done = () => { card?.remove(); card = null; };
  close.onclick = done;
  const answer = async (on) => {
    yes.disabled = no.disabled = true;
    const why = await api.UsageChoice(on).catch((e) => String(e));
    if (!why) return done();
    yes.disabled = no.disabled = false;
    card.querySelector(".slow-check-err")?.remove();
    btns.after(el("div", "slow-check-err", why));
  };
  yes.onclick = () => answer(true);
  no.onclick = () => answer(false);
  document.body.append(card);
}
