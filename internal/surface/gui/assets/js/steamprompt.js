// A Steam operation can be waiting inside another popup. Use the browser's modal
// layer for focus, Tab and Escape without replacing that popup or its callbacks.
import { api, el, keyCaps, say, T } from "./state.js";
import { icon } from "./icons.js";

let current = null;
let revision = 0;

function dismiss() {
  if (!current) return;
  current.querySelector("img")?.removeAttribute("src");
  current.close();
  current.remove();
  current = null;
}

// One read per notification, including QR replacement and withdrawal. A slow
// earlier reply must never bring a withdrawn challenge back.
export async function refreshSteamPrompt() {
  const read = ++revision;
  let prompt;
  try {
    prompt = await api.SteamPrompt();
  } catch {
    if (read === revision) {
      dismiss();
      say("fail", T("Could not load the Steam prompt."));
    }
    return;
  }
  if (read !== revision) return;
  dismiss();
  if (prompt?.Stage === "approval" || prompt?.Stage === "qr") show(prompt);
}

function show({ ID, Stage, Purpose, Account, Setup, CanRemember, Image }) {
  const dialog = el("dialog", "pop");
  const title = Setup ? T("Set up Steam sign-in") : T("Steam sign-in");
  dialog.setAttribute("aria-label", title);
  // .pop supplies the card; showModal supplies the backdrop and centered
  // top layer, independent of #popup's top-aligned flex layout.
  dialog.style.margin = "auto";
  dialog.style.padding = "0";
  dialog.style.color = "inherit";
  const heading = el("div", "ttl");
  const head = el("div", "steam-hint-head");
  head.innerHTML = Stage === "qr" ? icon.phone : icon.key;
  head.append(el("span", "", title));
  heading.append(head);
  const body = el("div", "body stack");
  body.id = "steam-prompt-message";
  dialog.setAttribute("aria-describedby", body.id);
  body.style.gap = "10px";
  body.style.overflowWrap = "anywhere";
  if (Purpose) body.append(el("div", "", Purpose));
  if (Account) body.append(el("strong", "", Account));
  const error = el("div", "steam-ask-err");
  error.setAttribute("role", "alert");
  const buttons = el("div", "btns");
  buttons.style.flexWrap = "wrap";
  let sending = false;
  async function answer(choice) {
    if (sending || current !== dialog) return;
    sending = true;
    dialog.setAttribute("aria-busy", "true");
    try {
      const accepted = await api.AnswerSteamPrompt(ID, choice);
      if (accepted === false && current === dialog) return refreshSteamPrompt();
      if (current === dialog) dismiss();
    } catch {
      sending = false;
      dialog.removeAttribute("aria-busy");
      error.textContent = T("Could not send your choice. Try again.");
    }
  }
  function button(choice, label, cls = "") {
    const b = el("button", cls, label);
    b.onclick = () => answer(choice);
    buttons.append(b);
    return b;
  }
  const cancel = button("cancel", T("Cancel"));
  cancel.append(keyCaps("esc"));
  dialog.onkeydown = (e) => e.stopPropagation();
  dialog.oncancel = (e) => { e.preventDefault(); answer("cancel"); };
  if (Stage === "qr") {
    body.style.textAlign = "center";
    body.append(el("div", "", T("Scan this QR code with the Steam Mobile app.")));
    const img = el("img");
    img.alt = T("Steam sign-in QR code");
    img.draggable = false;
    img.style.width = "min(100%, 36vh, 300px)";
    img.style.flexShrink = "0";
    img.style.imageRendering = "pixelated";
    img.style.margin = "auto";
    img.setAttribute("src", "data:image/png;base64," + Image);
    body.append(img);
  } else if (Account && !Setup) {
    button("forget", T("Forget saved account"));
    button("saved", T("Approve"), "go");
  } else {
    if (CanRemember) {
      const note = el("div", "muted", T("Only remember your account on a trusted PC."));
      if (Setup && Account) note.append(el("div", "", T("Signing in will replace the saved account on this PC.")));
      body.append(note);
      button("remember", T("Remember this account"), Setup ? "go" : "");
    }
    if (!Setup) button("once", T("Sign in once"), "go");
  }
  body.append(error);
  dialog.append(heading, body, buttons);
  document.body.append(dialog);
  current = dialog;
  dialog.showModal();
  cancel.focus({ preventScroll: true });
}
