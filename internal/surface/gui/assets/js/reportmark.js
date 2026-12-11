// The report mark (16 §2.4, §2.9, §2.14): a quiet flag on a Can it run item, and on a Mod
// details line that rests on shared-log data or the replacement library. It opens Feedback
// with the template filled in from what the player was looking at: "This is wrong" (the wrong
// diagnosis template with the item's ID) or "Data is outdated" (outdated data with the Mod
// and the item that showed it). Nothing is sent from here: Feedback's form and preview come
// first, as for any report.
import { el, T } from "./state.js";
import { icon } from "./icons.js";

// startReport opens Feedback on a new problem of kind with these answers (feedback.js reads
// S.feedbackPrefill when it opens).
export function startReport(kind, answers) {
  document.dispatchEvent(new CustomEvent("feedback-report", { detail: { kind, answers } }));
}

// reportTranslation opens Feedback's translation fix (16 §2.14) on a suggested name and
// summary (07 §6.1): one line per text shown, "ws:<id> <lang> name: <text>", for the player
// to edit into the wording they suggest (a Workshop ID is no element code, so the line is the
// correction itself); "anything else" keeps the text as shown, for the maintainer to compare.
// An accepted fix goes into data/modtext/overrides.json and wins over the model for everyone.
export function reportTranslation(s) {
  const at = `ws:${s.ws} ${s.lang}`;
  const lines = [];
  if (s.name) lines.push(`${at} name: ${s.name}`);
  if (s.summary) lines.push(`${at} summary: ${s.summary}`);
  startReport("l10n", { fixes: lines.join("\n"), note: lines.join("\n") });
}

// reportMark is the flag. finding: the item's ID (a wrong diagnosis); mod: the Mod's
// packageId when the item rests on the data (outdated data); suspect: ws:<id> when the Mod
// can be reported as suspicious (16 §4.5); translation: a suggested name and summary (07
// §6.1), reported as a translation fix with its Workshop ID, language and words. With more than one, a click opens a small menu of
// them; with one, it starts that report at once.
export function reportMark({ finding = "", mod = "", wrong = true, suspect = "", translation = null } = {}) {
  const b = el("button", "icon report-mark");
  b.type = "button";
  b.innerHTML = icon.report || "";
  const acts = [];
  if (wrong && finding) acts.push({ label: T("This is wrong"), run: () => startReport("diagnosis", { finding }) });
  if (mod) acts.push({ label: T("Data is outdated"), run: () => startReport("data", finding ? { mod, finding } : { mod }) });
  if (translation) acts.push({ label: T("Report translation"), run: () => reportTranslation(translation) });
  if (suspect) acts.push({ label: T("Report suspicious mod…"), run: () => document.dispatchEvent(new CustomEvent("report-suspect", { detail: suspect })) });
  const name = acts.length > 1 ? T("Report") : acts[0]?.label || "";
  b.title = name;
  b.setAttribute("aria-label", name);
  b.onclick = (e) => {
    e.stopPropagation();
    if (acts.length === 1) return acts[0].run();
    const r = b.getBoundingClientRect();
    // popups.js only when the menu opens: the details and Can it run load without it
    import("./popups.js").then((p) => p.menu(r.left, r.bottom + 4, acts, e.detail === 0, { name, opener: b }));
  };
  if (acts.length > 1) b.setAttribute("aria-haspopup", "menu");
  return b;
}
