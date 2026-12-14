// The Workshop vote in the details' action area and the full details' page head (16 §4.1, §4.2, 11 §2.4): a thumb up and a thumb
// down, the one the player cast filled. The vote is read once the details have stayed on a
// Mod for a moment (each read starts the Steam worker), and kept for a while; a click casts
// with the player's Steam account. Steam cannot withdraw a vote, so the cast one does nothing.
import { el, api, T, errText, say, fragment } from "./state.js";
import { icon } from "./icons.js";

const known = new Map(); // Workshop ID → { vote, at }
// Workshop ID → when its vote was last read, whatever the answer. Details drawn again (after
// every rescan, GitHub #67) read again only after KEEP: each read starts the Steam worker,
// and while it runs Steam suspends its Workshop downloads.
const asked = new Map();
const KEEP = 10 * 60 * 1000; // a vote read or cast stays known this long
const DWELL = 700; // the details stay this long on a Mod before its vote is read
let reading = null; // the Workshop ID being read
let next = null; // the Workshop ID to read once that read ends
const waiting = new Set(); // controls waiting for a read
let notice = { state: "", text: "" }; // why the last read had no vote
// Steam out of reach in a way that lasts (API.WorkshopVote): the thumbs are dimmed. "failed"
// (Steam refused) and "unsure" (the call did not finish) leave them as they are.
const DIM = new Set(["steam", "signed-out", "offline", "no-dll", "not-valve"]);
const gen = new Map(); // Workshop ID → votes cast so far: a read that started before one is stale
const casting = new Set(); // Workshop IDs with a vote on its way: every pair of thumbs waits

function fresh(ws) {
  const k = known.get(ws);
  return k && Date.now() - k.at < KEEP ? k : null;
}

// draw shows a control's state: the vote filled, or Steam out of reach dimmed with why.
function draw(box) {
  const ws = box.dataset.ws;
  const k = fresh(ws);
  const vote = k ? k.vote : "";
  const off = !k && DIM.has(notice.state);
  const busy = casting.has(ws);
  box.classList.toggle("off", off);
  if (busy) box.setAttribute("aria-busy", "true"); else box.removeAttribute("aria-busy");
  box.dataset.vote = vote || (off ? notice.state : "unknown");
  for (const b of box.querySelectorAll("button")) {
    const dir = b.dataset.dir;
    const on = vote === dir;
    b.setAttribute("aria-pressed", on ? "true" : "false");
    b.disabled = busy;
    const what = dir === "up" ? T("Vote up") : T("Vote down");
    b.title = on ? (dir === "up" ? T("Your vote: up") : T("Your vote: down")) : off ? notice.text : what;
    b.setAttribute("aria-label", off && !on ? what + ": " + fragment(notice.text) : b.title);
  }
}

function redraw() {
  for (const box of waiting) {
    // details replaced since: forget them (ones built off screen join within a moment)
    if (!box.isConnected && Date.now() - box.born > 5000) { waiting.delete(box); continue; }
    draw(box);
  }
}

// read asks Steam for ws's vote, one read at a time; none while a vote for ws is on its way,
// and an answer that started before a vote is dropped (it may predate it).
async function read(ws) {
  if (fresh(ws) || casting.has(ws) || Date.now() - (asked.get(ws) || -KEEP) < KEEP) return;
  if (reading) { next = ws; return; }
  reading = ws;
  asked.set(ws, Date.now());
  const g = gen.get(ws) || 0;
  try {
    const r = await api.WorkshopVote(ws);
    if ((gen.get(ws) || 0) !== g) { /* a vote was cast meanwhile: its answer stands */ }
    else if (r.state === "ok") { known.set(ws, { vote: r.vote, at: Date.now() }); notice = { state: "", text: "" }; }
    else notice = { state: r.state, text: r.text || "" };
  } catch { /* the buttons stay as they are; a click says why */ }
  reading = null;
  redraw();
  const again = next;
  next = null;
  if (again && [...waiting].some((b) => b.isConnected && b.dataset.ws === again)) read(again);
}

async function cast(box, dir) {
  const ws = box.dataset.ws;
  if (fresh(ws)?.vote === dir || casting.has(ws)) return;
  casting.add(ws);
  gen.set(ws, (gen.get(ws) || 0) + 1);
  redraw();
  try {
    const r = await api.CastWorkshopVote(ws, dir);
    if (r.state === "ok") {
      known.set(ws, { vote: r.vote, at: Date.now() });
      notice = { state: "", text: "" };
      say("ok", r.vote === "up" ? T("Voted up on the Workshop") : T("Voted down on the Workshop"));
    } else {
      if (DIM.has(r.state)) notice = { state: r.state, text: r.text || "" };
      // not finished: the vote may have gone through; forget what was known so the next read asks
      if (r.state === "unsure") { known.delete(ws); asked.delete(ws); }
      say("fail", r.text || T("Steam did not take the vote"));
    }
  } catch (e) {
    say("fail", errText(e));
  }
  casting.delete(ws);
  redraw();
}

// voteControl is the pair of buttons for Workshop item ws (digits).
export function voteControl(ws) {
  const box = el("span", "vote");
  box.dataset.ws = ws;
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", T("Your Workshop vote"));
  for (const dir of ["up", "down"]) {
    const b = el("button", "vote-" + dir);
    b.type = "button";
    b.dataset.dir = dir;
    b.dataset.confirm = ""; // the cast vote gets the check (press.js) …
    b.pressOk = (r) => r?.state === "ok"; // … only when Steam took it: a refusal is a reply, not an error
    b.innerHTML = dir === "up" ? icon.thumbUp : icon.thumbDown;
    b.onclick = (e) => { e.stopPropagation(); cast(box, dir); };
    box.append(b);
  }
  box.born = Date.now();
  waiting.add(box);
  draw(box);
  if (!fresh(ws)) {
    // read only when the details stay on this Mod (they may be built off screen first)
    let tries = 0;
    const later = () => {
      if (fresh(ws)) return draw(box);
      if (!box.isConnected) { if (++tries < 3) setTimeout(later, DWELL); return; }
      read(ws);
    };
    setTimeout(later, DWELL);
  }
  return box;
}

// relang: the interface language changed. Why the thumbs are dimmed came in the old one (VM
// V3 2026-12-14: Harmony's thumbs kept their Traditional Chinese reason after a switch to English): it is asked again
// at once for a shown Mod whose vote is not known (the window answers from what it holds
// while Steam is out of reach, without starting Steam's worker), and every Mod's vote is
// read again on its next dwell.
export function relang() {
  asked.clear();
  if (!notice.state) return;
  const box = [...waiting].find((b) => b.isConnected && !fresh(b.dataset.ws));
  if (box) read(box.dataset.ws);
}
