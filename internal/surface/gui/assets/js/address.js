// Fit a display label without changing the full value used by hover and copy.
// A computed width comes rounded to three decimals ("147.656px" for a text of 147.65625), so a
// box exactly as wide as its text can read a hair narrower: that still fits.
export function middleEllipsis(text, width, measure) {
  if (measure(text) <= width + .01) return text;
  if (measure("…") > width) return "";
  const chars = Array.from(text);
  const candidate = count => {
    const head = Math.ceil(count * .4), tail = count - head;
    return chars.slice(0, head).join("") + "…" + (tail ? chars.slice(-tail).join("") : "");
  };
  let lo = 0, hi = chars.length - 1;
  while (lo < hi) {
    const mid = Math.ceil((lo + hi) / 2);
    if (measure(candidate(mid)) <= width) lo = mid;
    else hi = mid - 1;
  }
  // Prefer whole directories when they use most of the available space: the widest that
  // fits, of up to three leading and four trailing directories.
  const cuts = [...text.matchAll(/[\\/]/g)].map(m => m.index + 1);
  const start = /^https?:\/\//i.test(text) ? cuts.findIndex(n => n > text.indexOf("://") + 3) : 0;
  let best = "", bestWidth = -1;
  for (const head of [cuts[start + 2], cuts[start + 1], cuts[start]]) {
    for (const tail of [cuts.at(-4), cuts.at(-3), cuts.at(-2), cuts.at(-1)]) {
      if (!head || !tail || head >= tail) continue;
      const value = text.slice(0, head) + "…" + text.slice(tail);
      if (Array.from(value).length < lo * .7) continue;
      const w = measure(value);
      if (w <= width && w > bestWidth) { best = value; bestWidth = w; }
    }
  }
  // ...only when they leave the label nearly as wide as its box: the copy icon after the box
  // then stays by the text (16 §3.1 rule 12)
  return best && bestWidth >= width - 8 ? best : candidate(lo);
}

let resize, mutations, canvas;
function fit(node) {
  // the layout width, not the drawn one: a dialog opens at scale(.98) (pop-in), and the
  // observer measured "D:\RimArcho" then and kept "D:\R…Archo" (1.1.11 VM round V3, Bug 5)
  const style = getComputedStyle(node);
  const label = node.firstElementChild;
  // an address flowing inside a sentence wraps with it: whole, never shortened
  if (style.display === "inline") { if (label.textContent !== node.dataset.address) label.textContent = node.dataset.address; return; }
  const width = layoutWidth(node, style);
  if (!width) return;
  canvas ||= document.createElement("canvas").getContext("2d");
  // Chromium leaves the font shorthand empty when inherited font-variant is set.
  canvas.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  const spacing = parseFloat(style.letterSpacing) || 0;
  const measure = text => canvas.measureText(text).width + Array.from(text).length * spacing;
  const text = middleEllipsis(node.dataset.address, width, measure);
  if (label.textContent !== text) label.textContent = text;
  // the copy button sits right after the text: a shortened label leaves its box's spare
  // width after it, which the button is drawn across (translate, so the layout and this
  // observer never see it; 2026-12-16: "folder: D:\RimArch…\rjw" then a gap, then the icon)
  const copy = node.nextElementSibling;
  if (copy?.classList.contains("address-copy")) {
    // the text as drawn (the canvas can measure a few pixels short), in layout pixels
    let textWidth = measure(text);
    const range = document.createRange?.(), drawn = node.getBoundingClientRect?.().width;
    if (range && drawn) {
      range.selectNodeContents(label);
      textWidth = range.getBoundingClientRect().width * width / drawn;
    }
    const shift = copyShift(width, textWidth);
    if (shift) copy.style.setProperty("--copy-shift", shift + "px");
    else copy.style.removeProperty("--copy-shift");
  }
}

// copyShift is how far the copy button moves back over a label's spare width: whole pixels,
// never forward.
export function copyShift(width, textWidth) {
  return Math.max(0, Math.floor(width - textWidth));
}

// layoutWidth is a box's width as laid out, which a transform on it or an ancestor does not
// change; the drawn width only when the computed one is not a length.
export function layoutWidth(node, style) {
  const w = parseFloat(style.width);
  return Number.isFinite(w) ? w : node.getBoundingClientRect().width;
}

// One observer for visible labels; detached pages release their observations. The
// sizing pseudo-element keeps the original intrinsic width when a label is shortened.
export function addressLabel(text) {
  const node = document.createElement("span");
  node.className = "address-text";
  node.dataset.address = text;
  const label = document.createElement("span");
  label.className = "address-label";
  label.textContent = text;
  node.append(label);
  if (!resize) {
    resize = new ResizeObserver(entries => entries.forEach(e => fit(e.target)));
    const visit = (root, fn) => {
      if (root.nodeType !== Node.ELEMENT_NODE) return;
      if (root.matches(".address-text")) fn(root);
      root.querySelectorAll(".address-text").forEach(fn);
    };
    mutations = new MutationObserver(records => {
      for (const record of records) {
        for (const root of record.removedNodes) visit(root, n => { if (!n.isConnected) resize.unobserve(n); });
        for (const root of record.addedNodes) visit(root, n => { if (n.isConnected) resize.observe(n); });
      }
    });
    mutations.observe(document.documentElement, { childList: true, subtree: true });
    document.fonts?.ready.then(() => document.querySelectorAll(".address-text").forEach(fit));
  }
  return node;
}
