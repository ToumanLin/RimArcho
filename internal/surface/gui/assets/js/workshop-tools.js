// The row that opened the menu owns the operation, even if the cursor moves.
import { api, S, T, errText, say } from "./state.js";
import * as pop from "./popups.js";

export async function workshopTools(id, code) {
  let ws;
  try {
    const d = await api.Detail(id, false, false, false);
    ws = new URL(d.url).searchParams.get("id");
  } catch (e) { return say("fail", errText(e)); }
  if (S.popup) return;
  if (!/^[1-9]\d*$/.test(ws)) return say("fail", T("Not a Workshop mod"));
  if (code === "steam-verify") return pop.commandPanel("workshop verify " + ws);
  const options = [
    [T("Version history"), () => pop.commandPanel("workshop history " + ws)],
    [T("Download snapshot…"), () => pop.ask(T("Download snapshot…"), T("Manifest ID"), (value) => {
      if (!/^[1-9]\d*$/.test(value)) return say("fail", T("Enter a numeric manifest ID."));
      pop.commandPanel("workshop snapshot " + ws + " " + value);
    })],
  ];
  if (code === "workshop-local-tools") {
    const cmd = "subscribe workshop " + ws;
    options.push(
      [T("Verify files"), () => pop.commandPanel(cmd + " --verify")],
      [T("Repair and verify…"), () => pop.confirm(T("Repair and verify…"), [
        T("Repair replaces local edits with the latest Workshop version.") + "  " + ws,
      ], T("Repair and verify"), () => pop.commandPanel(cmd + " --repair"))],
      [T("Check Steam copy"), () => pop.commandPanel("workshop handoff " + ws)],
      [T("Switch to Steam…"), () => pop.confirm(T("Switch to Steam…") + " · " + ws, [
        T("Requires a Steam-installed copy. Steam may subscribe and download updates."),
        T("Lists switch to Steam. The local copy, including edits, may go to the recycle bin."),
      ], T("Switch to Steam"), () => pop.commandPanel("workshop handoff " + ws + " --apply"))],
    );
  }
  pop.choose(T("Workshop tools") + " · " + ws, options.map(o => o[0]), i => options[i][1]());
}
