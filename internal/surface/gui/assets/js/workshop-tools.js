// Bind verification to the selected copies, not the first match for a Workshop ID.
import { api, T, errText, say } from "./state.js";
import * as pop from "./popups.js";

export async function workshopTools(id, code, names = [], skipped = []) {
  if (code !== "steam-verify" && code !== "workshop-local-tools") return;
  let refs = id;
  if (!Array.isArray(id)) {
    try {
      const data = await api.ModCopies(id);
      const copy = data?.row?.insts?.find(i => i.id === id);
      refs = [copy?.ref];
      names = [data?.row?.name || copy?.name || copy?.label];
    } catch (e) { return say("fail", errText(e)); }
  }
  if (!refs.length || !refs.every(ref => /^#[a-z0-9]+$/i.test(ref))) return say("fail", T("Mod not found."));
  const copies = new Map(refs.map((ref, i) => [ref, names[i]]));
  const targets = [...copies.keys()].join(" ");
  return pop.confirm(T("Verify integrity"), [
    T("Repair replaces local edits with the installed version."),
    T("No backup will be made. Back up your edits before continuing."), "",
    ...Array.from(copies, ([ref, name]) => name ? name + " · " + ref : ref), ...skipped,
  ], T("Repair and verify"), async () => {
    try {
      await api.RunCLI("workshop verify " + targets + " --repair");
    } catch (e) { say("fail", errText(e)); }
  }, "library");
}
