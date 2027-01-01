// A Mod as its preview picture, with its initials until the picture comes or when it has none.
import { el } from "./state.js";

export const initials = (name) => (String(name).match(/[\p{L}\p{N}]+/gu) || []).slice(0, 2).map((w) => [...w][0].toUpperCase()).join("");

// modPic: lib is the Mod's copy in the library ("" none).
export function modPic(name, lib, cls = "") {
  const pic = el("span", "mod-pic " + cls);
  pic.setAttribute("aria-hidden", "true");
  pic.append(el("span", "ini", initials(name)));
  if (!lib) return pic;
  const img = el("img");
  img.alt = "";
  img.decoding = "async";
  img.onerror = () => img.remove();
  img.src = "/preview/" + encodeURIComponent(lib) + "?w=thumb";
  pic.append(img);
  return pic;
}
