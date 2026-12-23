// Mod library › add a subscription (16 §2.9): one paste box. What is pasted is recognised (a Git repository,
// a LoversLab file page, another web page, Workshop links or IDs); the card below asks only
// the one decision that source needs and shows the --dry-run text before subscribe. Also the
// file choice a download-page update needs (pageUpdate, in the updates detail).
import { linkError } from "./feedbacksemantics.js";
import { pathContent, editablePath } from "./fields.js";
import { el, api, T, Tf, errText, say, keyCaps } from "./state.js";
import * as pop from "./popups.js";
import { libraryLink } from "./librarylink.js";
import { held } from "./press.js";

// button runs an action once at a time: disabled with "…" while it runs.
const button = (label, run, cls = "", enabled = () => true) => {
  const b = el("button", "btn " + cls, label);
  b.type = "button";
  b.onclick = async () => {
    // Enter calls onclick directly: a disabled (or running) button does nothing, as a click
    if (b.disabled) return;
    b.disabled = true; b.classList.add("busy");
    try { await run(); } catch (e) { say("fail", errText(e)); }
    finally { b.disabled = !enabled(); b.classList.remove("busy"); }
  };
  return b;
};

// option is one choice of a card: a round mark, its name and a line under it.
const option = (name, desc, on, pick) => {
  const b = el("button", "opt" + (on ? " on" : ""));
  b.type = "button";
  b.append(el("span", "rd"), el("span", "nm word-facts", name));
  if (desc) b.append(el("span", "ds word-facts", desc));
  b.onclick = pick;
  return b;
};

const GIT_HOSTS = ["github.com", "gitlab.com", "codeberg.org", "gitgud.io", "bitbucket.org", "gitee.com"];
export const loversLabPage = value => /^https:\/\/(www\.)?loverslab\.com\/files\/file\/[^?#]+$/.test(value);

// detect says what a pasted text is: "git", "loverslab", "page", "workshop", "bad", or "" for
// nothing. Repositories are recognised on known Git hosts (owner/name, nothing more) or by
// a .git ending; any other https page is a download page that is read first.
export function detect(text) {
  const t = text.trim();
  if (!t) return "";
  if (/^\d{5,}(\s+\d{5,})*$/.test(t) || /^https:\/\/steamcommunity\.com\/(sharedfiles|workshop)\/filedetails\/\?(.*&)?id=\d+/.test(t)) return "workshop";
  if (/\s/.test(t)) return "bad";
  if (loversLabPage(t)) return "loverslab";
  let u;
  try { u = new URL(t); } catch { return "bad"; }
  if (u.protocol !== "https:" && u.protocol !== "http:") return "bad";
  const parts = u.pathname.split("/").filter(Boolean);
  if (u.pathname.endsWith(".git") || (GIT_HOSTS.includes(u.hostname.replace(/^www\./, "")) && parts.length === 2)) return "git";
  return u.protocol === "https:" ? "page" : "bad";
}

// localPath: a full path (a Mod folder or zip dropped on the window, or chosen) is installed
// as a local Mod: a Windows path, or off Windows (the Linux window, 16 §8.1) an absolute
// path. Kept out of detect, whose table the TUI and MCP share (subscribe.Detect).
const posix = !/Windows/.test(globalThis.navigator?.userAgent || "Windows");
export const localPath = (text) => {
  const t = String(text || "").trim();
  return /^([A-Za-z]:[\\/]|\\\\)[^\r\n]+$/.test(t) || (posix && /^\/[^\r\n]+$/.test(t));
};

// peek is what a page says about the Mod, above the card's choices (16 §2.9): its picture,
// its name and version, and the start of its text, the rest a click away. Only the blocks the
// details lay out reach it (subscribe.PageText), never the page's HTML; the picture comes
// through /img like Workshop pictures and goes when it cannot be shown.
function peek() {
  const root = el("div", "subscribe-peek");
  root.hidden = true;
  let filled = false;
  // fill shows p ({image, blocks}) under a title and facts; the first preview stays
  const fill = (p, title = "", facts = []) => {
    if (filled || (!p?.image && !p?.blocks?.length)) return false;
    filled = true;
    root.replaceChildren();
    if (p.image) {
      const img = el("img", "pic");
      img.alt = ""; img.loading = "lazy"; img.decoding = "async";
      img.onerror = () => { if (img.parentNode !== root) return; img.remove(); root.classList.add("nopic"); };
      img.src = "/img?u=" + encodeURIComponent(p.image);
      root.append(img);
    } else root.classList.add("nopic");
    const side = el("div", "side");
    if (title) side.append(el("div", "ttl word-facts", title));
    if (facts.filter(Boolean).length) side.append(el("div", "facts muted", facts.filter(Boolean).join(" · ")));
    // a description that opens with the Mod's name says it once, as the title
    const said = (b) => b.Kind === 1 && (b.Spans || []).map(s => s.Text).join("").trim().toLowerCase() === title.trim().toLowerCase();
    const bs = (p.blocks || []).filter((b, i) => !(i === 0 && title && said(b)));
    if (bs.length) {
      const text = el("div", "desc tx");
      // the details' block layout, loaded when a preview first shows (detail.js is large)
      import("./detail.js").then(m => { m.blocks(text, bs); fits(); }, () => {});
      side.append(text);
      const more = el("button", "btn link small more", T("Show all"));
      more.type = "button";
      more.onclick = () => { text.classList.add("open"); more.remove(); };
      side.append(more);
      // "show all" only when the text is cut
      const fits = () => requestAnimationFrame(() => { if (text.scrollHeight <= text.clientHeight + 2) { text.classList.add("open"); more.remove(); } });
    }
    root.append(side);
    root.hidden = false;
    return true;
  };
  return { el: root, fill, reset() { filled = false; root.hidden = true; root.replaceChildren(); root.classList.remove("nopic"); } };
}

const KIND = { git: "Git repository", loverslab: "LoversLab", page: "Web page", workshop: "Workshop item", local: "Local mod" };

// LoversLab files: the site's statements stay text; every selection and agreement is the
// player's click, and opaque IDs bind the choices (no CSRF or signed URL reaches the page).
// ref: the subscription an update replaces ("" for a new one); done after installing.
// onPreview: the file page's preview from the same read, for a card that has none yet.
export function loversLabFiles(pageURL, ref, done, onPreview = () => {}) {
  const root = el("div", "subscribe-ll");
  const current = () => root.isConnected !== false;
  const info = el("div", "muted word-facts"), choices = el("div", "subscribe-files");
  info.setAttribute("role", "status");
  let active = false;
  const show = p => {
    info.textContent = p?.reason || p?.agreement || (p?.files?.length ? T("Choose a file. Site agreements are shown before downloading.") : T("No files on this page"));
    choices.replaceChildren();
    const files = [...(p?.files || [])];
    if (p?.browser && !p.agreement) files.push({ id: "webview2", name: "Choose a ZIP file in WebView2" });
    for (const file of files) choices.append(button([T(file.name), file.size, file.date].filter(Boolean).join("  "), held(async () => {
      const follow = async () => {
        if (active || !current()) return;
        active = true;
        info.textContent = T("Background tasks");
        try {
          const result = await api.LoverFollow(pageURL, file.id, !!p.agreement);
          if (!result.ready) {
            if (current()) show(result.page);
            else if (result.page?.reason) say("fail", result.page.reason);
            return;
          }
          const sitePreview = result.task ? (await import("./tasks.js")).sitePreview : () => {};
          const previewFile = async () => {
            const preview = await api.LoverInstallPreview(pageURL, result.ready, ref);
            pop.confirm(preview.title, preview.lines, ref ? T("Update subscription") : T("Subscribe"), preview.apply ? async () => {
              try { say("ok", await api.LoverInstall(pageURL, result.ready, ref)); sitePreview(result.task, null); if (current()) done(); } catch (e) { say("fail", errText(e)); }
            } : null);
          };
          sitePreview(result.task, previewFile);
          info.textContent = T("Download complete");
          if (current()) choices.replaceChildren(button(T("Install subscription"), previewFile));
          say("ok", T("Download complete"), { label: T("Install subscription"), run: () => previewFile().catch(e => say("fail", errText(e))) });
        } catch (e) {
          if (current()) info.textContent = errText(e);
          else say("fail", errText(e));
        } finally {
          active = false;
        }
      };
      if (p.agreement) pop.confirm(T("Site download agreement"), [p.agreement], T("Agree and continue"), follow);
      else await follow();
    }), "line"));
    if (p?.reason) choices.append(button(T("Open the page"), () => api.OpenURL(pageURL)));
  };
  const read = async () => { info.textContent = T("Reading the files…"); const p = await api.LoverFiles(pageURL); if (current()) { show(p); if (p?.preview) onPreview(p.preview); } };
  root.append(info, choices);
  read().catch(e => { info.textContent = errText(e); });
  return root;
}

// importPicker chooses files downloaded in the browser: a zip or a folder.
export function importPicker(onChange = () => {}) {
  const row = el("div", "subscribe-pick");
  const shown = el("span", "muted word-facts", T("Nothing chosen yet"));
  let value = "";
  const choose = async (folder) => {
    const v = folder ? await api.PickFolder(value) : await api.PickSubscriptionZip();
    if (v) { value = v; pathContent(shown, v, [v]); editablePath(shown, () => choose(folder).catch(e => say("fail", errText(e))), !folder); onChange(v); }
  };
  row.append(button(T("Choose zip…"), () => choose(false), "line"), button(T("Choose folder…"), () => choose(true)), shown);
  return { el: row, value: () => value };
}

// pageUpdate is the updates detail's file choice for a download-page subscription: the
// LoversLab files with the session, or files downloaded in the browser (previewed, then
// confirmed: it replaces the installed one).
export function pageUpdate(ref, done) {
  const root = el("div", "subscribe-update");
  const files = importPicker();
  const fromFiles = button(T("Update from these files"), held(async () => {
    const from = files.value();
    if (!from) return say("fail", T("Choose downloaded files first."));
    const p = await api.SubscriptionFromPreview(ref, from);
    pop.confirm(p.title, p.lines, T("Update subscription"), p.apply ? async () => {
      try { say("ok", await api.SubscriptionFrom(ref, from)); done(); } catch (e) { say("fail", errText(e)); }
    } : null);
  }), "line");
  const manual = el("div", "subscribe-manual");
  manual.append(el("div", "muted", T("Or files downloaded in the browser")), files.el, fromFiles);
  root.append(manual);
  api.SubscriptionFilePage(ref).then(pageURL => {
    if (pageURL && root.isConnected !== false) root.insertBefore(loversLabFiles(pageURL, ref, done), manual);
  }).catch(() => {});
  return root;
}

// addForm is the add a subscription page's body. ctx: data (the updates page data, for the account
// lines and the recent subscriptions), back() (esc on an empty box), done() after queuing.
export function addForm(ctx = {}) {
  const root = el("div", "subscribe-add");
  const box = el("label", "subscribe-omni");
  const field = el("input");
  field.type = "text"; field.spellcheck = false;
  field.placeholder = T("Paste a GitHub repository, a LoversLab file page, a Workshop link or ID");
  field.setAttribute("aria-label", T("Add a subscription")); // the page title; the placeholder says what to paste
  box.append(field);
  const result = el("div", "subscribe-result");
  const below = el("div", "subscribe-below");
  root.append(box, result, below);
  // the paste box is described by what refuses it: "not recognised", or a dry run that cannot go
  const refusal = () => linkError(field, result.querySelector(".subscribe-bad, [data-field-error]"));
  new MutationObserver(refusal).observe(result, { childList: true, subtree: true, attributes: true, attributeFilter: ["data-field-error"] });
  let seq = 0, timer = 0, shown = "";

  const account = (key) => ((ctx.data?.sources || []).find(s => s.key === key) || {}).account || "";
  const tile = (title, what, shape, status) => {
    const t = el("button", "subscribe-tile");
    t.type = "button";
    t.append(el("span", "t", T(title)), el("span", "w word-facts", T(what)), el("code", "", shape));
    if (status) t.append(el("span", "st word-facts", status));
    t.onclick = () => { field.placeholder = shape; field.focus(); };
    return t;
  };
  const tiles = el("div", "subscribe-tiles");
  tiles.append(
    tile("Git repository", "Mods published on GitHub, or development versions. Updates download only the changes.", "https://github.com/<author>/<repository>", T("No account needed")),
    tile("LoversLab", "Mods published only on LoversLab. Paste the file page and choose a file. RimArcho reports new versions.", "https://www.loverslab.com/files/file/…", account("page")),
    tile("Workshop item", "Subscribe with Steam; without the Steam client, download with SteamCMD.", "https://steamcommunity.com/sharedfiles/filedetails/?id=…", account("steamcmd")));
  const local = el("div", "subscribe-local");
  // a local Mod: chosen (or dropped on the window) as a folder or zip, it fills the box
  const pickLocal = (folder) => async () => {
    const v = folder ? await api.PickFolder("") : await api.PickSubscriptionZip();
    if (v) { field.value = v; recognise(); }
  };
  local.append(el("span", "word-facts", T("Local mods need no subscription: drop a Mod folder or zip on the window, or choose one, to install it.")),
    button(T("Choose zip…"), pickLocal(false), "link"), button(T("Choose folder…"), pickLocal(true), "link"),
    button(T("Open the Mods folder"), held(async () => { await api.OpenModsFolder(); say("ok", T("Folder opened")); }), "link"));
  const favorites = button(T("Steam favorites"), async () => {
    const items = await api.WorkshopFavorites();
    if (!root.isConnected || field.value || !Array.isArray(items)) return;
    if (!items.length) { say("ok", T("Steam favorites") + " · 0"); return; }
    pop.pickFrom(T("Steam favorites"), T("Search"), items.map((x) => ({
      label: x.title || x.id, note: x.id, id: x.id,
    })), (x) => { field.value = x.id; recognise(); field.focus(); });
  }, "link");
  below.append(tiles, favorites, local);
  const recent = ctx.data?.recent || [];
  if (recent.length) {
    const list = el("div", "subscribe-recent");
    list.append(el("div", "subscribe-sub", T("Recently added")));
    for (const r of recent) {
      const row = el("div", "r");
      row.append(libraryLink(r.id, r.name), el("span", "muted", r.source), el("span", "faint", r.added));
      list.append(row);
    }
    below.append(list);
  }

  // card: what was recognised, its one decision, the dry run and subscribe.
  const recognise = () => {
    clearTimeout(timer);
    const my = ++seq, text = field.value.trim(), kind = localPath(text) ? "local" : detect(text);
    shown = text;
    result.replaceChildren();
    below.hidden = !!kind;
    if (!kind) return;
    if (kind === "bad") {
      result.append(el("div", "subscribe-card subscribe-bad", T("Not recognised. Paste a GitHub or GitLab repository, a LoversLab file page, a web page with a download, Workshop links or IDs, or drop a Mod folder or zip.")));
      return;
    }
    const live = () => my === seq;
    const card = el("section", "subscribe-card");
    const head = el("div", "subscribe-head");
    head.append(el("span", "pill", T(KIND[kind])), el("span", "word-facts", text));
    const choices = el("div", "subscribe-choices");
    const preview = el("pre", "subscribe-preview");
    const look = peek();
    const foot = el("div", "subscribe-foot");
    let ready = "", args = () => null, own = false;
    const sub = button(kind === "local" ? T("Install it") : T("Subscribe"), held(async () => {
      const req = args();
      if (!req || ready !== JSON.stringify(req)) return;
      say("ok", await api.Subscribe(req));
      field.value = ""; recognise(); ctx.done?.();
    }), "primary", () => !!ready && ready === JSON.stringify(args()));
    sub.disabled = true;
    sub.append(keyCaps("enter"));
    const cancel = button(T("Cancel"), () => { field.value = ""; recognise(); field.focus(); });
    cancel.append(keyCaps("esc"));
    foot.append(cancel, sub);
    // refresh: the dry run of the current choice; a reply for an older choice is dropped.
    const refresh = async () => {
      ready = ""; sub.disabled = true; delete preview.dataset.fieldError; preview.replaceChildren(); preview.hidden = true;
      sub.hidden = own;
      const req = args();
      if (!req || own) return;
      const key = JSON.stringify(req);
      let p;
      try { p = await api.SubscribePreview(req); } catch (e) { if (live() && key === JSON.stringify(args())) { preview.hidden = false; preview.dataset.fieldError = "true"; preview.textContent = errText(e); } return; }
      if (!live() || key !== JSON.stringify(args())) return;
      preview.hidden = false;
      pathContent(preview, (p.lines || []).join("\n"), [req.from].filter(Boolean));
      if (!p.apply) preview.dataset.fieldError = "true";
      ready = p.apply ? key : "";
      sub.disabled = !ready;
    };
    card.append(head, look.el, choices, preview, foot);
    result.append(card);

    if (kind === "git") {
      let type = "default", ref = "";
      const name = el("input");
      name.type = "text"; name.spellcheck = false;
      let revision = 0, wait;
      const read = () => {
        clearTimeout(wait);
        const token = ++revision;
        look.reset();
        const get = () => {
          if (!live() || token !== revision) return;
          api.SubscriptionReadme(text, type, ref).then(p => { if (live() && token === revision) look.fill(p); }, () => {});
        };
        if (type === "default") get();
        else if (ref) wait = setTimeout(get, 500);
      };
      name.oninput = () => { ref = name.value.trim(); refresh(); read(); };
      const draw = () => {
        choices.replaceChildren(el("div", "subscribe-sub", T("Track")));
        for (const [k, label, desc] of [["default", "Default branch", "Follows the branch the repository shows first"], ["branch", "A branch", ""], ["tag", "A tag", ""], ["commit", "One commit", "Never updates"]]) {
          choices.append(option(T(label), desc ? T(desc) : "", type === k, () => { type = k; name.value = ""; ref = ""; draw(); refresh(); read(); if (k !== "default") name.focus(); }));
        }
        if (type !== "default") { name.placeholder = T(type === "commit" ? "Full commit SHA" : type + " name"); choices.append(name); }
      };
      args = () => (type === "default" ? { kind: "git", url: text, refType: "branch", ref: "" } : ref ? { kind: "git", url: text, refType: type, ref } : null);
      draw(); refresh();
      read();
      return;
    }
    if (kind === "local") {
      // a Mod folder or zip: copied into the game's Mods folder, no subscription; the dry run
      // says where, and "install" is the player's yes
      choices.append(el("div", "subscribe-info muted word-facts", T("Copied into the game's Mods folder as a local mod. No subscription, no update checks.")));
      args = () => ({ kind: "local", from: text });
      refresh();
      return;
    }
    if (kind === "workshop") {
      let steamcmd = false;
      const draw = () => {
        choices.replaceChildren();
        choices.append(option(T("Subscribe with Steam"), T("Steam downloads it and keeps it updated"), !steamcmd, () => { steamcmd = false; draw(); refresh(); }),
          option(T("Download with SteamCMD"), [T("No Steam client needed. RimArcho checks for updates."), account("steamcmd")].filter(Boolean).join("  "), steamcmd, () => { steamcmd = true; draw(); refresh(); }));
      };
      args = () => ({ kind: "workshop", url: text, steamcmd });
      draw(); refresh();
      return;
    }
    // a web page (LoversLab or another): read it, then Git, LoversLab files or downloaded files
    let mode = "", main = "", ll = null, named = "", facts = [];
    const files = importPicker(() => refresh());
    const info = el("div", "subscribe-info muted", T("Reading the page…"));
    const draw = () => {
      choices.replaceChildren(info);
      const modes = [];
      if (main) modes.push(["git", Tf("Subscribe with Git: %s", main), T("Updates come from the repository. No file to choose.")]);
      if (kind === "loverslab") modes.push(["loverslab", T("Download from LoversLab"), account("page")]);
      modes.push(["files", T("Use downloaded files"), T("A zip or folder downloaded in the browser. This page is kept for update checks.")]);
      if (!mode) mode = modes[0][0];
      for (const [k, label, desc] of modes) choices.append(option(label, desc, mode === k, () => { mode = k; draw(); refresh(); }));
      own = mode === "loverslab";
      if (mode === "files") choices.append(files.el);
      if (mode === "loverslab") choices.append(ll ||= loversLabFiles(text, "", () => { field.value = ""; recognise(); ctx.done?.(); },
        p => { if (live() && look.fill(p, named, facts)) info.hidden = true; }));
    };
    args = () => mode === "git" ? { kind: "page", url: text, git: true } : mode === "files" && files.value() ? { kind: "page", url: text, from: files.value() } : null;
    api.SubscriptionPage(text).then(p => {
      if (!live()) return;
      const date = p.DateModified && !p.DateModified.startsWith("0001-") ? p.DateModified.slice(0, 10) : "";
      info.textContent = [p.Name, p.Version, date].filter(Boolean).join("  ") || text;
      main = p.Main || ((p.Repos || []).length === 1 ? p.Repos[0] : "");
      named = p.Name || ""; facts = [p.Version, date];
      // the preview carries the name and version: the line above the choices goes
      if (look.fill(p.preview, named, facts)) info.hidden = true;
    }, e => {
      if (!live()) return;
      info.textContent = kind === "loverslab" ? T("Couldn't read the public page. Use the LoversLab session or downloaded files.") : errText(e);
    }).finally(() => { if (live()) { mode = ""; draw(); refresh(); } });
    draw(); refresh();
  };

  field.oninput = () => { clearTimeout(timer); timer = setTimeout(recognise, 250); };
  field.onkeydown = (e) => {
    if (e.key !== "Enter") return;
    e.preventDefault();
    if (field.value.trim() !== shown) return recognise();
    result.querySelector(".subscribe-foot .btn.primary")?.onclick();
  };
  root.onkeydown = (e) => {
    if (e.key !== "Escape") return;
    e.preventDefault(); e.stopPropagation();
    if (field.value) { field.value = ""; recognise(); field.focus(); } else ctx.back?.();
  };
  return {
    el: root,
    focus: () => field.focus(),
    // setText fills the box (a paste on updates) and recognises it at once.
    setText: (t) => { field.value = t || ""; recognise(); },
  };
}

// updateFromForm opens pageUpdate in place at the top of host (Mod library and the details, where a
// download-page copy's update needs the new files); esc or close closes it.
export function updateFromForm(host, ref, close, onApplied = () => {}) {
  host.querySelector(".subscribe-form")?.remove();
  const root = el("section", "subscribe-form");
  const head = el("div", "subscribe-formhead");
  head.append(el("span", "word-facts", T("Choose new files for this subscription")), button(T("Close"), close));
  root.append(head, pageUpdate(ref, () => { close(); onApplied(); }));
  root.onkeydown = (e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(); } };
  host.prepend(root);
  root.querySelector("button")?.focus();
  return root;
}
