// New features to turn on (16 §2.15): the switches only the player turns on (cmds.OptIns),
// asked once per window start of a player who has not chosen them, as the first-run guide
// asks a new one, and from the start page's line while any is undecided (openOptIns). Each
// row starts at off; save decides every row shown, the ones left off too; later (esc, a
// click outside) asks again on a later day.
import { S, el, api, T, errText, say, keyCaps } from "./state.js";
import { seg, setSeg } from "./screens.js";
import { icon } from "./icons.js";
import * as pop from "./popups.js";

let asking = null; // the check in flight, so the triggers share one
let skip = false; // a start that showed the first-run guide asks nothing
let asked = false; // the backend answered this start: later calls ask nothing

// announceSaved tells the start page (home.js sets S.optInsSaved) to drop its line.
const announceSaved = () => S.optInsSaved?.();

// openOptIns is the start page line's click: every undecided switch, "later" or not.
export async function openOptIns() {
  if (S.popup) return;
  let rows;
  try { rows = await api.OptInsUndecided(); } catch (e) { say("fail", errText(e)); return; }
  if (rows?.length) show(rows);
  else announceSaved();
}

// turnOnRSC is "Turn on" where RSC is missing (a version history, Settings' download
// engine): what it brings, everything it sends (the same words as the guide's switch), then
// the player's yes turns on Improve network stability, which RSC needs. Cancel decides
// nothing. offer is view.RSCOffer; done runs after a yes; save stores it.
export function turnOnRSC(offer, done, save = () => api.OptInsSave(["network.research"], ["network.research"])) {
  if (S.popup) return;
  const body = el("div", "rsc-ask");
  body.append(el("p", "", offer.gain), el("p", "", T("This turns on Improve network stability. SteamCMD stays the backup. Settings › Privacy turns it off.")),
    el("p", "k", T("What is sent")), el("p", "muted", offer.terms));
  pop.panel(T("Turn on RimArcho Steam Connector (RSC)?"), body, T("Turn on"), async () => {
    try { await save(); } catch (e) { say("fail", errText(e)); return; }
    done?.();
  }, "optins");
}

// skipThisStart: the first-run guide is showing; it asks the same switches itself.
export function skipThisStart() { skip = true; }

// checkOptIns asks the backend for the undecided switches and shows them. Called when the
// window is ready and when it gets the focus. Another popup open (the start-up folder panel,
// the credit question): it asks once that one closes; on a guide page it waits for the next
// call. The backend answers rows only once per start.
export function checkOptIns() {
  if (!asking) asking = ask().finally(() => { asking = null; });
  return asking;
}

let waiting = false;
// afterPopup asks again once the open popup closes; rows already read show then.
function afterPopup(rows = null) {
  if (waiting) return;
  waiting = true;
  const tick = () => {
    if (S.popup) return setTimeout(tick, 1000);
    waiting = false;
    if (rows) show(rows); else checkOptIns();
  };
  setTimeout(tick, 1000);
}

async function ask() {
  if (skip || asked || S.screen === "guide") return;
  if (S.popup) return afterPopup();
  let rows;
  try { rows = await api.OptInsAsk(); } catch { return; }
  asked = true;
  if (!rows?.length) return;
  // something opened meanwhile: the rows wait for it to close (not a "later")
  if (S.popup) return afterPopup(rows);
  show(rows);
}

function show(rows) {
  const title = T("Turn on these new features from RimArcho updates?");
  const on = new Set(); // nothing turns on unless the player picks on
  let saved = false;
  pop.open("ask", title, (box, p) => {
    box.classList.add("optins");
    box.append(el("div", "ttl", title));
    const body = el("div", "body");
    const list = el("div", "fbox settings");
    for (const r of rows) {
      const row = el("div", "set"), l = el("div", "l"), rr = el("div", "r");
      row.dataset.optin = r.key;
      const i = el("span", "fic");
      i.innerHTML = icon[r.icon] || "";
      // a note of two lines: what the switch brings, then what it sends (ResearchNote)
      const [terms, gain] = r.note.split("\n").reverse();
      const note = el("span", "d", gain ? "" : terms);
      if (gain) note.append(el("span", "gain", gain), el("span", "", terms));
      note.id = "optin-" + r.key.replace(/\W/g, "-");
      l.append(i, el("span", "t", r.label), note);
      const control = seg([T("On"), T("Off")], 1, (k) => {
        if (k === 0) on.add(r.key); else on.delete(r.key);
        setSeg(control, k);
      });
      control.setAttribute("role", "group");
      control.setAttribute("aria-label", r.label);
      control.setAttribute("aria-describedby", note.id);
      rr.append(control);
      row.append(l, rr);
      list.append(row);
    }
    body.append(list);
    const btns = el("div", "btns");
    const later = el("button", "", T("Ask later"));
    later.append(keyCaps("esc"));
    later.onclick = () => pop.close();
    const save = el("button", "go", T("Save"));
    save.append(keyCaps("enter"));
    save.onclick = async () => {
      save.disabled = later.disabled = true;
      try {
        await api.OptInsSave(rows.map((r) => r.key), [...on]);
        saved = true;
        pop.close();
        say("ok", T("Choices saved"));
        announceSaved();
      } catch (e) {
        save.disabled = later.disabled = false;
        say("fail", errText(e));
      }
    };
    btns.append(later, save);
    box.append(body, btns);
    p.onclose = () => { if (!saved) api.OptInsLater().catch(() => {}); };
    p.keys = (e) => {
      if (e.key === "Enter" && !btns.contains(document.activeElement) && !e.target.closest?.("button")) { e.preventDefault(); save.click(); }
      return true;
    };
  });
}
