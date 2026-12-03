// The Workshop vote on the details' Workshop row (16 §4.1, 11 §2.3): a thumb up and a thumb
// down, the one the player cast filled. The vote is read once the details have stayed on a
// Mod for a moment (each read starts the Steam worker), and kept for a while; a click casts
// with the player's Steam account. Steam cannot withdraw a vote, so the cast one does nothing.
import { el, api, T, errText, say } from "./state.js";
import { icon } from "./icons.js";

const known = new Map(); // Workshop ID → { vote, at }
const KEEP = 10 * 60 * 1000; // a vote read or cast stays known this long
const DWELL = 700; // the details stay this long on a Mod before its vote is read
let reading = null; // the Workshop ID being read
let next = null; // the Workshop ID to read once that read ends
const waiting = new Set(); // controls waiting for a read
let notice = { state: "", text: "" }; // why the last read had no vote

function fresh(ws) {
  const k = known.get(ws);
  return k && Date.now() - k.at < KEEP ? k : null;
}

// draw shows a control's state: the vote filled, or Steam out of reach dimmed with why.
function draw(box) {
  const ws = box.dataset.ws;
  const k = fresh(ws);
  const vote = k ? k.vote : "";
  const off = !k && notice.state && notice.state !== "failed";
  box.classList.toggle("off", off);
  box.dataset.vote = vote || (off ? notice.state : "unknown");
  for (const b of box.querySelectorAll("button")) {
    const dir = b.dataset.dir;
    const on = vote === dir;
    b.setAttribute("aria-pressed", on ? "true" : "false");
    const what = dir === "up" ? T("vote up") : T("vote down");
    b.title = on ? (dir === "up" ? T("you voted it up") : T("you voted it down")) : off ? notice.text : what;
    b.setAttribute("aria-label", off && !on ? what + ": " + notice.text : b.title);
  }
}

function redraw() {
  for (const box of waiting) {
    // details replaced since: forget them (ones built off screen join within a moment)
    if (!box.isConnected && Date.now() - box.born > 5000) { waiting.delete(box); continue; }
    draw(box);
  }
}

// read asks Steam for ws's vote, one read at a time.
async function read(ws) {
  if (fresh(ws)) return;
  if (reading) { next = ws; return; }
  reading = ws;
  try {
    const r = await api.WorkshopVote(ws);
    if (r.state === "ok") { known.set(ws, { vote: r.vote, at: Date.now() }); notice = { state: "", text: "" }; }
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
  if (fresh(ws)?.vote === dir || box.getAttribute("aria-busy") === "true") return;
  box.setAttribute("aria-busy", "true");
  for (const b of box.querySelectorAll("button")) b.disabled = true;
  try {
    const r = await api.CastWorkshopVote(ws, dir);
    if (r.state === "ok") {
      known.set(ws, { vote: r.vote, at: Date.now() });
      notice = { state: "", text: "" };
      say("ok", r.vote === "up" ? T("voted up on the Workshop") : T("voted down on the Workshop"));
    } else {
      if (r.state !== "failed") notice = { state: r.state, text: r.text || "" };
      say("fail", r.text || T("Steam did not take the vote"));
    }
  } catch (e) {
    say("fail", errText(e));
  }
  box.removeAttribute("aria-busy");
  for (const b of box.querySelectorAll("button")) b.disabled = false;
  redraw();
}

// voteControl is the pair of buttons for Workshop item ws (digits).
export function voteControl(ws) {
  const box = el("span", "vote");
  box.dataset.ws = ws;
  box.setAttribute("role", "group");
  box.setAttribute("aria-label", T("your vote on the Workshop"));
  for (const dir of ["up", "down"]) {
    const b = el("button", "vote-" + dir);
    b.type = "button";
    b.dataset.dir = dir;
    b.innerHTML = dir === "up" ? icon.thumbUp : icon.thumbDown;
    b.onclick = (e) => { e.stopPropagation(); cast(box, dir); };
    box.append(b);
  }
  draw(box);
  box.born = Date.now();
  waiting.add(box);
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
