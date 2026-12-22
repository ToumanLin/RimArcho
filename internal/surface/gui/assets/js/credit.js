// Steam credit (11 §1): mods a "subscribe all" downloaded with SteamCMD give their authors no
// subscription. After three game sessions that used them, ask once whether to replace that
// batch with Steam subscriptions, little by little in the background; no thanks never asks again.
import { S, api, T, Tf, say, errText } from "./state.js";
import * as pop from "./popups.js";

// getChoices: the two ways a "subscribe all" gets Workshop items; index 1 is SteamCMD.
export const getChoices = () => [
  T("From Steam (slow, credits the modder, managed by Steam)"),
  T("From SteamCMD (fast, no credit to the modder, managed by RimArcho)"),
];

let asking = null; // the check in flight, so the triggers share one

// checkCredit asks the backend whether a batch is due (it says null while the game runs or
// Steam is not there) and shows the question; called when the window is ready, gets the
// focus, and when the game exits. Another popup open: wait for the next check. Closed with
// esc: not answered, so a later check asks again.
export function checkCredit() {
  if (!asking) asking = ask().finally(() => { asking = null; });
  return asking;
}

async function ask() {
  if (S.popup) return;
  let p;
  try { p = await api.CreditPrompt(); } catch { return; }
  if (!p || !p.batchIDs?.length || S.popup) return;
  const what = p.examples?.length
    ? Tf("%d mods, such as %s", p.modCount, p.examples.join(T(", ")))
    : Tf("%d mods", p.modCount);
  pop.choose(T("Credit the modders by subscribing on Steam?") + "  " + what, [
    T("Replace these SteamCMD mods with Steam subscriptions gradually"),
    ...(p.canSeed ? [reuseLabel()] : []),
    T("Dismiss"),
  ], async (i) => {
    try {
      if (p.canSeed && i === 1) return confirmReuse([], p.batchIDs);
      const r = await api.CreditAnswer(p.batchIDs, i === 0);
      if (i === 0) say("ok", r.taskID ? T("Replacing with Steam subscriptions in the background. See the Tasks page.") : T("Already replaced"));
    } catch (e) { say("fail", errText(e)); }
  });
}

const reuseLabel = () => T("Reuse the SteamCMD files (exit Steam first)…");

export function switchSteam(refs) {
  if (!refs.length) return;
  pop.choose(Tf("Switch to Steam… (%d)", refs.length), [
    T("Use cached Steam copies only (keep Steam open)"),
    reuseLabel(),
  ], (i) => i === 0 ? pop.confirm(T("Switch to Steam…"), [
    T("RimArcho will subscribe on the signed-in Steam account, switch your Mod lists to the Steam copies and recycle the old SteamCMD copies."),
  ], T("Switch to Steam"), () => startSwitch(refs, [], false), "steam-switch") : confirmReuse(refs, []));
}

function confirmReuse(refs, batches) {
  pop.confirm(T("Reuse the SteamCMD files?"), [
    T("Exit Steam completely before confirming. RimArcho will prepare the Workshop files while Steam is closed."),
    T("Steam may still download files."),
    T("Open Steam only when the background task asks you to. You will have 90 seconds."),
    T("RimArcho will subscribe on the signed-in Steam account, switch your Mod lists to the Steam copies and recycle the old SteamCMD copies."),
  ], T("Reuse files and switch"), () => startSwitch(refs, batches, true), "steam-switch");
}

async function startSwitch(refs, batches, reuse) {
  try {
    const id = await api.StartSteamSwitch(refs, batches, reuse);
    say("ok", id ? T("Replacing with Steam subscriptions in the background. See the Tasks page.") : T("Already replaced"));
  } catch (e) { say("fail", errText(e)); }
}
