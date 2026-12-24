// Another process (the TUI, the CLI, an agent through MCP) may have changed the data: the
// window looks again when it gets the focus (G8). The board and the sidebar are read
// again; when that moved the list the window has open (an outside `plan use` while the open
// list was the current one, 07 §1.3), the visible page is drawn again as well, as after a
// Game Config switch. Without that, Launch and Can it run kept the list from before until
// a later background event (VM round 2026-11-23: Can it run one switch behind).

// openListKey: the Game Config and the list the window has open, and whether it is current.
export function openListKey(S) {
  const p = S.shell && S.shell.plan;
  return [S.board && S.board.env, p && p.id, !!(p && p.current)].join("|");
}

// lookAgain reads again when the data's stamp changed; redraw draws the visible page again
// when the open list changed. It answers whether anything was read.
export async function lookAgain(S, stamp, reload, redraw) {
  if (!S.board || (await stamp()) === S.board.stamp) return false;
  const was = openListKey(S);
  if (!(await reload())) return false;
  // the guide is not redrawn (that would restart it); the editor is the board itself
  if (S.screen && S.screen !== "guide" && openListKey(S) !== was) await redraw();
  return true;
}

// followOutside: the live poll says another process chose another current Game Config or
// list (Live.follow; `archo env use`, `env remove`, `plan use`, the TUI) without the window
// getting the focus. The window follows as the TUI does at its poll (16 §9.1; VM V2
// 2026-12-14: it kept a removed Game Config until restarted, its pages saying
// "no Game Config named"). A switch of the window's own is left to finish (S.busy.env), and
// each move is followed once. A Game Config switch goes as one made in the window: the
// columns' searches and selections reset, the visible page is opened again and the status
// line says where it went; a list switch redraws the page when the open list moved; an edit
// of the open list (`archo disable`, an agent) is handed to edited, for a page that shows what
// the list holds (VM V1 2026-12-23: Can it run kept the list from before until left).
// It answers whether it read.
let followed = "";
export async function followOutside(S, l, { reload, refresh, redraw, edited, said }) {
  if (!l || !l.follow) { followed = ""; return false; }
  if (S.busy && S.busy.env) return false;
  if (followed === l.follow) return false;
  followed = l.follow;
  if (l.followEnv) {
    for (const c of S.cols || []) { c.query = ""; c.cursor = 0; c.sel && c.sel.clear(); }
    if (!(await reload())) return false;
    await refresh();
    said(l.followEnv);
    return true;
  }
  const was = openListKey(S);
  if (!(await reload())) return false;
  if (S.screen && S.screen !== "guide" && S.screen !== "plan-import" && openListKey(S) !== was) await redraw();
  else if (l.follow.startsWith("list:")) edited();
  return true;
}
