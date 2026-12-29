// Shared search/CLI panel (16 §3.5); closing preserves draft and the last output.
import { fieldError } from "./feedbacksemantics.js";
import { S, el, api, T, errText, keyCaps } from "./state.js";
import { copy } from "./fields.js";
let draft = "", result = null, paint = null, polling = false, afterRun = null;
let retryDelay = 0;
async function poll() {
  if (polling) return;
  polling = true;
  try {
    const r = await api.CommandStatus();
    const accepted = r.sequence && r.sequence >= (result?.sequence || 0);
    const ended = accepted && result?.running && r.sequence === result.sequence && !r.running;
    retryDelay = 0;
    if (accepted) result = r;
    paint?.();
    if (result?.running) setTimeout(() => { polling = false; poll(); }, 250);
    else { polling = false; if (ended) await afterRun?.(); }
  } catch {
    if (!result?.running) { polling = false; return; }
    retryDelay = Math.min(4000, (retryDelay || 250) * 2);
    paint?.();
    setTimeout(() => { polling = false; poll(); }, retryDelay);
  }
}
// page and parts: the page it opens on and that page's places ({ name, key, run }), whose
// own commands and areas the empty input suggests first (16 §3.5).
export function buildCommandPanel(pop, p, { initial = "", onRepair, close, pick, reload, uninstall, page = "", parts = [], renew }) {
  const previous = document.activeElement, live = () => S.popup === p;
  pop.classList.add("command-panel");
  const head = el("div", "command-head"), output = el("pre", "command-output"), list = el("div", "opts"), row = el("div", "in"), input = el("input"), foot = el("div", "command-foot");
  const copyButton = el("button", "btn"), dismiss = el("button", "btn", "×");
  const title = el("span"); title.id = "command-panel-title";
  const repair = el("button", "btn");
  repair.hidden = true;
  head.append(title, copyButton, repair, dismiss);
  list.id = "command-results"; list.setAttribute("role", "listbox"); list.setAttribute("aria-labelledby", title.id);
  input.setAttribute("role", "combobox"); input.setAttribute("aria-controls", list.id);
  input.setAttribute("aria-autocomplete", "list"); input.setAttribute("aria-expanded", "false");
  dismiss.onclick = close;
  output.tabIndex = 0; input.spellcheck = false; input.value = draft;
  const words = () => {
    title.textContent = p.title = T("Command palette");
    copyButton.textContent = T("Copy");
    repair.textContent = T("Repair and verify…");
    dismiss.setAttribute("aria-label", T("Close"));
    input.placeholder = T("Command, mod or game config"); input.setAttribute("aria-label", input.placeholder);
  };
  words();
  foot.setAttribute("role", "status"); row.append(el("span", "pr", "❯"), input);
  pop.append(head, output, list, row, foot);
  let options = [], selected = 0, sequence = 0, historyAt = -1, historyDraft = "", completion = null, error = "";
  fieldError(input, foot, () => !!error || !!(result && !result.running && result.code));
  const paintResult = () => {
    if (!live()) return;
    const item = /^workshop verify ((?:#[a-zA-Z0-9]+|[1-9][0-9]*)(?: (?:#[a-zA-Z0-9]+|[1-9][0-9]*))*)$/.exec(result?.line || "")?.[1];
    repair.hidden = !onRepair || !item || result.running || result.code !== 0 || !result.output?.includes("missing or changed files");
    repair.onclick = () => { if (!repair.hidden) { close(); onRepair(item); } };
    output.hidden = !result?.output; output.textContent = result?.output || ""; copyButton.hidden = !result?.output;
    foot.classList.toggle("err", !!error || !!retryDelay || !!(result && !result.running && result.code));
    const text = error || (retryDelay && T("Command status unavailable, retrying…")) || (result?.running ? T("Running…") : result ? `exit ${result.code}` : "Tab " + T("Complete") + "  ↑↓ " + T("History") + "  Ctrl+N/P  Enter  Esc");
    foot.setAttribute("role", foot.classList.contains("err") ? "alert" : "status");
    foot.setAttribute("aria-busy", String(!!result?.running));
    if (text !== foot.textContent) foot.textContent = text;
  };
  copyButton.onclick = () => copy(result?.output || "", copyButton);
  const run = async () => {
    error = "";
    try {
      const submitted = input.value;
      const r = await api.RunCLI(submitted);
      if (initial === submitted && /^workshop snapshot /.test(submitted) && input.value === submitted) input.value = "";
      if (initial === submitted && /^workshop verify [#a-zA-Z0-9 ]+ --repair$/.test(submitted) && input.value === submitted)
        input.value = submitted.replace(" --repair", "");
      // uninstall --yes: the progress page takes over (16 §2.14).
      if (r.uninstall) { draft = ""; close(); await uninstall?.(); return; }
      retryDelay = 0; result = r; draft = input.value; historyAt = -1; paintResult(); afterRun = reload; poll();
    }
    catch (e) { error = errText(e); paintResult(); }
  };
  const applyCompletion = c => {
    const chars = Array.from(completion.original);
    let insert = c.insert;
    if (!c.open && !/^\s/.test(chars.slice(completion.to).join(""))) insert += " ";
    input.value = chars.slice(0, completion.from).join("") + insert + chars.slice(completion.to).join("");
    const cursor = chars.slice(0, completion.from).join("").length + insert.length;
    input.setSelectionRange(cursor, cursor); draft = input.value;
  };
  const choose = o => {
    if (o.cli) return run();
    if (o.completion) { applyCompletion(o.completion); completion = null; options = []; draw(); refresh(); input.focus(); return; }
    if (o.id === "cli") { input.value = "archo "; changed(); input.focus(); return; }
    if (o.kind === 4) { const part = parts[+o.id]; close(); part?.run(); return; }
    close(); pick(o);
  };
  const draw = () => {
    list.replaceChildren();
    options.forEach((o, i) => {
      // a hairline after the page's own entries, before the rest
      const last = o.own && options[i + 1] && !options[i + 1].own;
      const item = el("button", "opt" + (i === selected ? " on" : "") + (last ? " own-end" : "")); item.type = "button";
      item.id = "command-result-" + i;
      item.setAttribute("role", "option"); item.setAttribute("aria-selected", String(i === selected));
      item.setAttribute("aria-posinset", String(i + 1)); item.setAttribute("aria-setsize", String(options.length));
      item.append(el("span", "", o.name));
      // right: a part's key, or a command's English name where the name is translated; never
      // the name again
      if (o.key) item.append(keyCaps(o.key));
      else if (o.desc && o.kind !== 2 && o.desc.toLowerCase() !== o.name.toLowerCase()) item.append(el("span", "d", o.desc));
      item.onclick = () => choose(o); item.onmousemove = () => { if (selected !== i) { selected = i; draw(); } }; list.append(item);
    });
    const active = list.querySelector("#command-result-" + selected);
    input.setAttribute("aria-expanded", String(options.length > 0));
    if (active) input.setAttribute("aria-activedescendant", active.id); else input.removeAttribute("aria-activedescendant");
    active?.scrollIntoView({ block: "nearest" });
  };
  const refresh = async (keep = false) => {
    const n = ++sequence, text = input.value;
    try {
      const found = await api.Palette(text, page, parts.map(x => x.name));
      if (!live() || n !== sequence || text !== input.value) return;
      options = (found || []).map(o => ({ ...o, desc: o.kind === 0 ? o.alias : o.desc, key: o.kind === 4 ? parts[+o.id]?.key : "" }));
      if (text.trim()) {
        const c = { cli: true, name: "archo " + text.replace(/^archo\s+/, ""), desc: T("Run") };
        if (/\s/.test(text.trim()) || !options.length) options.unshift(c); else options.push(c);
      }
      selected = keep ? Math.min(selected, Math.max(0, options.length - 1)) : 0; draw();
    } catch (e) { if (live() && n === sequence) { error = errText(e); paintResult(); } }
  };
  const changed = () => { draft = input.value; completion = null; historyAt = -1; error = ""; paintResult(); refresh(); };
  input.oninput = changed;
  const complete = async back => {
    if (completion) { selected = (selected + (back ? -1 : 1) + options.length) % options.length; applyCompletion(options[selected].completion); draw(); return; }
    const n = ++sequence, original = input.value, c = S.cols[S.focus];
    const current = c?.items[c.view[c.cursor]]?.id || "", ids = c ? c.items.filter(x => c.sel.has(x.id)).map(x => x.id) : [];
    try {
      const r = await api.CommandComplete(original, Array.from(original.slice(0, input.selectionStart)).length, current, ids);
      if (!live() || n !== sequence || input.value !== original || !r.candidates.length) return;
      completion = { original, from: r.from, to: r.to };
      options = r.candidates.map(x => ({ name: x.label, desc: x.note, completion: x })); selected = back ? options.length - 1 : 0;
      applyCompletion(options[selected].completion); draw();
      if (options.length === 1) { completion = null; options = []; draw(); refresh(); }
    } catch (e) { error = errText(e); paintResult(); }
  };
  p.keys = e => {
    if (e.isComposing) return false;
    if (e.key === "Tab" && document.activeElement === input && (!e.shiftKey || completion)) { e.preventDefault(); complete(e.shiftKey); return true; }
    if (["ArrowUp", "ArrowDown"].includes(e.key) && document.activeElement === input) {
      e.preventDefault(); const n = ++sequence;
      api.CommandHistory(historyAt, e.key === "ArrowUp" ? -1 : 1, input.value, historyDraft).then(r => {
        if (!live() || n !== sequence) return;
        historyAt = r.at; historyDraft = r.draft; input.value = draft = r.text; completion = null; refresh();
      }).catch(e => { error = errText(e); paintResult(); }); return true;
    }
    if (e.ctrlKey && ["n", "p"].includes(e.key.toLowerCase())) { e.preventDefault(); selected = Math.max(0, Math.min(options.length - 1, selected + (e.key.toLowerCase() === "n" ? 1 : -1))); draw(); return true; }
    if (e.ctrlKey && e.key.toLowerCase() === "u") { e.preventDefault(); input.value = ""; changed(); return true; }
    if (e.key === "Enter" && document.activeElement === input) {
      e.preventDefault(); if (completion) { completion = null; options = []; draw(); refresh(); } else if (e.ctrlKey || !options.length) run(); else choose(options[selected]); return true;
    }
    return true; // native controls keep their default keys; the page beneath does not.
  };
  // The language can change in the panel itself (config set ui.lang): its words and its
  // list follow; the text typed, the result and the entry picked stay.
  p.relang = () => {
    parts = renew?.() || parts;
    words(); paintResult();
    if (!completion) refresh(true); // a completion's candidates are command words
  };
  p.onclose = () => { draft = input.value; sequence++; paint = null; if (previous?.isConnected) previous.focus(); };
  paint = paintResult; paintResult();
  if (initial) { input.value = initial; run(); } else { refresh(); poll(); }
  setTimeout(() => { if (live()) { input.focus(); input.setSelectionRange(input.value.length, input.value.length); } }, 0);
}
