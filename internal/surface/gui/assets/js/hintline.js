// The hint line's groups (16 §2.2, §3.1 rule 4): at most 7, ending with ? all keys. Each
// page's provider lists its actions most useful first and ends with ? itself
// (TestUIHintLines); when renderHints adds groups of its own (tail: the editor's esc that
// clears the selection), the actions before ? give way, never ?.
export const HINT_MAX = 7;

export function hintLine(list, tail = []) {
  const help = list.filter((a) => a.key === "?").slice(0, 1);
  const acts = list.filter((a) => a.key !== "?");
  const room = Math.max(0, HINT_MAX - tail.length - help.length);
  return [...acts.slice(0, room), ...tail, ...help];
}

// entersKeyboardMode: the keys that show the hint line (16 §3.1 rule 4): navigation only —
// tab, an arrow, Page Up / Down, Home / End anywhere, and ? outside a text field. A shortcut
// (a letter, del, enter, esc, a ctrl or alt combination, a function key) acts and shows
// nothing new, so the bar does not flash after it. A key the page sends itself (the bar's
// own ? button) is not the player's and starts nothing.
export function entersKeyboardMode(e, typing = false) {
  if (!e.isTrusted || e.ctrlKey || e.metaKey || e.altKey) return false;
  if (/^(Tab|ArrowUp|ArrowDown|ArrowLeft|ArrowRight|PageUp|PageDown|Home|End)$/.test(e.key)) return true;
  return e.key === "?" && !typing;
}

// helpOf: the bar's ? group, shown at its right end in both modes: the page's own (its
// label), else the window's.
export function helpOf(list, fallback) {
  return list.find((a) => a.key === "?") || fallback;
}
