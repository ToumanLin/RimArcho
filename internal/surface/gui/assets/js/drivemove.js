// Mods beside the game (09 §3): the notice after an update when an older RimArcho left its
// Mod folders (backup library, packs, Archo Monitor, downloads) on another drive than the
// game's. Asked once per window start once the other start popups are closed (api.DriveMoveAsk
// answers once), and from the start page's line (openDriveMove). Move starts one background
// task; later asks on a later day; keep never asks again for these drives.
import { S, el, api, T, errText, say, keyCaps } from "./state.js";
import { icon } from "./icons.js";
import * as pop from "./popups.js";

let asking = null;
const ICON = { lock: "library", packs: "packs", monitor: "log", subscribed: "workshop", "steamcmd-mods": "io" };

// checkDriveMove asks at this start, after any popup open now closes.
export function checkDriveMove() {
  if (!asking) asking = ask().finally(() => { asking = null; });
  return asking;
}

async function ask() {
  while (S.popup) await new Promise((r) => setTimeout(r, 1000));
  if (S.screen === "guide") return;
  let offer;
  try { offer = await api.DriveMoveAsk(); } catch { return; }
  while (S.popup) await new Promise((r) => setTimeout(r, 1000));
  if (offer) show(offer);
}

// openDriveMove is the start page line's click.
export async function openDriveMove() {
  if (S.popup) return;
  let offer;
  try { offer = await api.DriveMoveOffer(); } catch (e) { say("fail", errText(e)); return; }
  if (offer) show(offer);
}

function show(o) {
  let decided = false;
  pop.open("ask", o.title, (box, p) => {
    box.classList.add("drivemove");
    box.append(el("div", "ttl", o.title));
    // the drives, the way the folders go: C: → D:\RimArcho
    const way = el("div", "dm-way");
    way.append(el("span", "dm-drive", o.from), el("span", "dm-arrow", "→"), el("span", "dm-drive to", o.root));
    const list = el("div", "fbox dm-list");
    for (const f of o.folders) {
      const row = el("div", "dm-row");
      row.title = f.from + "  →  " + f.to;
      const ic = el("span", "fic");
      ic.innerHTML = icon[ICON[f.id]] || icon.local;
      const bar = el("span", "dm-bar");
      const fill = el("span", "dm-fill");
      fill.style.width = Math.max(2, Math.round((f.share || 0) * 100)) + "%";
      bar.append(fill);
      row.append(ic, el("span", "t", f.name), bar, el("span", "dm-size", f.size || ""));
      list.append(row);
    }
    const sum = el("div", "dm-sum");
    sum.append(el("span", "t", o.size || ""), el("span", o.room ? "d" : "d full", o.free || ""));
    box.append(way, list, sum, el("div", "dm-why", o.text));
    const btns = el("div", "btns");
    const keep = el("button", "", o.keep);
    keep.onclick = async () => {
      decided = true;
      try { await api.DriveMoveKeep(); } catch (e) { say("fail", errText(e)); }
      pop.close();
    };
    const later = el("button", "", T("Ask later"));
    later.append(keyCaps("esc"));
    later.onclick = () => pop.close();
    const go = el("button", "go", o.move);
    go.append(keyCaps("enter"));
    go.disabled = !o.room;
    go.onclick = async () => {
      decided = true;
      try { say("ok", await api.DriveMoveStart()); } catch (e) { say("fail", errText(e)); }
      pop.close();
      S.driveSaved?.();
    };
    btns.append(keep, el("span", "sp"), later, go);
    box.append(btns);
    p.onclose = () => { if (!decided) api.DriveMoveLater().catch(() => {}); };
    p.keys = (e) => {
      if (e.key === "Enter" && !btns.contains(document.activeElement) && !go.disabled) { e.preventDefault(); go.click(); }
      return true;
    };
  });
}
