// The editor's launch (its button, L and the command panel's launch, 16 §2.5): it starts the
// game from the editor, so a player testing a list again and again stays on it (issue #6).
// A running game is refused first, as Launch's ▶ is disabled then: the VM round of
// 2026-11-22 made another list current and asked about RAM the running game itself was
// using. Ask about unsaved changes before making the open list current. Then the same checks as Launch's ▶: the RAM
// estimate's severe warning asks once (09 §2), run asks about missing required Mods and gives
// a refusal (outside changes not loaded) in the status line.
//
// The window's poll of the running game is up to two seconds old, so with none in it the
// launch asks once more (live): a game started meanwhile is refused all the same, before the
// open list becomes current (VM round 119-rest: L did not always say why it did nothing).
//
// d: { S, T, say, unsavedConfirm(count, go), usePlan(id), homeMemory(), memoryConfirm(m, go),
// run(id), busy(), live() } — busy is the window's own reason to refuse, or ""; live reads
// the running game now (api.Live).
export function editorLauncher(d) {
  let launching = false;
  async function start(approved) {
    if (approved) {
      let m = null;
      try { m = await d.homeMemory(); } catch { /* unknown */ }
      if (!m || m.token !== approved) return d.say("busy", d.T("The list changed. Review the updated estimate before launching."));
    }
    d.say("busy", d.T("Starting…"));
    // a question is open: nothing starts until it is answered, and cancelling it says nothing
    if (await d.run("launch") === "asked") d.say("", "");
  }
  return async function launch(confirmed = false) {
    const busy = d.busy();
    if (busy) return d.say("busy", busy);
    if (launching) return;
    const runs = (l) => !!(l && (l.running || l.blocked));
    let live = d.S.live;
    if (!runs(live) && d.live) {
      try { live = (await d.live()) || live; } catch { /* the poll's state stands */ }
    }
    if (runs(live)) return d.say("fail", live.blocked || d.T("Game running. Close it first."), false, live.blocked ? live.paths || [] : []);
    const unsaved = d.S.board?.unsaved;
    // a list not chosen yet (S.board.reset) is asked about by run itself: one question
    if (!confirmed && unsaved > 0 && !d.S.board.reset) {
      d.unsavedConfirm(unsaved, () => launch(true));
      return;
    }
    launching = true;
    try {
      const open = d.S.shell && d.S.shell.plan;
      if (open && !open.current && !(await d.usePlan(open.id))) return;
      let m = null;
      try { m = await d.homeMemory(); } catch { /* unavailable means unknown, as on Launch */ }
      if (m?.assessment?.ramSeverity === "severe") {
        d.memoryConfirm(m, () => start(m.token));
        return;
      }
      await start(null);
    } finally { launching = false; }
  };
}
