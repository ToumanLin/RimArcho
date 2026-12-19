// Bind verification to the selected copies, not the first match for a Workshop ID.
import { api, T, errText, say } from "./state.js";


export async function workshopTools(id, code) {
  if (code !== "steam-verify" && code !== "workshop-local-tools") return;
  let refs = id;
  if (!Array.isArray(id)) {
    try {
      const data = await api.ModCopies(id);
      refs = [data?.row?.insts?.find(i => i.id === id)?.ref];
    } catch (e) { return say("fail", errText(e)); }
  }
  if (!refs.length || !refs.every(ref => /^#[a-z0-9]+$/i.test(ref))) return say("fail", T("Mod not found."));
  try {
    await api.RunCLI("workshop verify " + refs.join(" ") + " --repair");
    say("ok", T("Background tasks") + " · " + T("Verify integrity"));
  } catch (e) { say("fail", errText(e)); }
}
