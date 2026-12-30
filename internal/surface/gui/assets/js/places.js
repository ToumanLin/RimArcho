// Going to a place the search found (16 §3.5; view/places.go names them): its page, then the
// section or the setting on it, shown, marked for a moment and with the focus on its first
// control. A place never changes a setting.
import { S } from "./state.js";
import { go } from "./navigation.js";
import { pick, revealSetting } from "./settingspage.js";

const MARK_MS = 1600, WAIT_MS = 4000, STAND_MS = 800;

export async function goPlace(o) {
  const [, page, sort, rest] = /^([^#@]+)(?:([#@])(.*))?$/s.exec(o.id);
  if (!sort) return go(page);
  if (S.screen !== page) await go(page);
  const place = page === "settings" ? () => setting(sort, rest) : () => show(document.querySelector(`#screen [data-place="${CSS.escape(o.id)}"]`));
  // a page draws its cards once their data is in, and may draw them again as more comes: the
  // place is shown again until it has stood for a while or the player took the focus elsewhere
  let at = null, since = Date.now();
  for (const end = since + WAIT_MS; S.screen === page && Date.now() < end; await new Promise((r) => setTimeout(r, 50))) {
    if (at?.isConnected) { if (Date.now() - since > STAND_MS) return; continue; }
    if (at && document.activeElement !== document.body) return;
    at = place();
    since = Date.now();
  }
}

// Each gives the element shown, null while it is not there.
// setting: "@<section>/<row>" is a row, "#<group>" a group, "#<group>/<section>" a section of it.
function setting(sort, rest) {
  if (sort === "@") return revealSetting(`#screen [data-setting-row="${CSS.escape(rest)}"]`);
  const [group, section] = rest.split("/");
  const box = document.querySelector(`#screen .st-group[data-group="${CSS.escape(group)}"]`);
  if (!box) return null;
  pick(group, { focus: !section });
  return !section ? box : show(box.querySelector(`[data-section="${CSS.escape(section)}"]`));
}

function show(box) {
  if (!box) return null;
  box.scrollIntoView({ block: box.offsetHeight < innerHeight / 2 ? "center" : "start" });
  box.classList.add("place-mark");
  setTimeout(() => box.classList.remove("place-mark"), MARK_MS);
  // the first control that is shown; a card without one takes the focus itself, so the keys go on from there
  let f = [...box.querySelectorAll("button, input, select, [tabindex]")].find((n) => !n.disabled && n.offsetParent && !n.matches(".path-copy, .address-copy"));
  if (!f) { f = box; box.tabIndex = -1; }
  f.focus({ preventScroll: true });
  return box;
}
