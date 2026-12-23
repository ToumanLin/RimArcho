// Numeric values travel alongside formatted cells so sorting is language independent (16 §3.9).
const text = (key) => (a, b) => (a[key] || "").localeCompare(b[key] || "", undefined, { numeric: true });
const number = (key) => (a, b) => (a[key] || 0) - (b[key] || 0);
const name = { key: "name", title: "Name", w: 220, fixed: true, dir: 1, cmp: text("name") };
export const packColumns = [
  { ...name, title: "Pack name" },
  { key: "mods", title: "Mods", w: 80, dir: -1, num: true, cmp: number("mods") },
  { key: "size", title: "Size", w: 100, dir: -1, num: true, cmp: number("bytes") },
  { key: "versions", title: "Game version", w: 120, dir: -1, cmp: text("versions") },
  { key: "played", title: "Last played", w: 160, dir: -1, cmp: (a, b) => (Date.parse(a.playedAt) || 0) - (Date.parse(b.playedAt) || 0) },
];
export const packModColumns = [
  name,
  { key: "order", title: "Load order", w: 100, dir: 1, num: true, cmp: number("order") },
  { key: "size", title: "Size", w: 100, dir: -1, num: true, cmp: number("bytes") },
  { key: "note", title: "Skipped version folders", w: 240, dir: 1, cmp: text("note") },
];
export const textureRank = (r) => r.stale ? 0 : r.convert ? 1 : 2;
export const textureColumns = [
  name,
  { key: "pngCount", title: "PNG count", w: 90, dir: -1, num: true, cmp: number("pngCount") },
  { key: "currentSize", title: "Current size", w: 120, dir: -1, num: true, cmp: number("pngBytes") },
  { key: "estimate", title: "Estimated size", w: 120, dir: -1, num: true, cmp: number("savedBytes") },
  { key: "state", title: "Progress / state", w: 230, dir: 1, cmp: (a, b) => textureRank(a) - textureRank(b) || (b.stale || 0) - (a.stale || 0) || (b.convert || 0) - (a.convert || 0) },
];
// Mod options › the Config folder's files (16 §2.9 "All files").
export const configFileColumns = [
  { ...name, title: "File", w: 260 },
  { key: "state", title: "Where", w: 120, dir: 1, cmp: text("state") },
  { key: "mod", title: "Mod", w: 160, dir: 1, cmp: text("mod") },
  { key: "size", title: "Size", w: 70, dir: -1, num: true, cmp: number("bytes") },
  { key: "modified", title: "Last written", w: 130, dir: -1, cmp: number("modifiedAt") },
];
// The Mod library's columns (16 §2.9), also Disabled's in the editor when it is wide enough
// (16 §2.5). Go names them (view.LibColumns). A column's width when the player has not set
// one; the name column takes whatever is left (its width here is its least), so the table
// grows with the window. ASC: the columns whose first click sorts A to Z.
const WIDTH = { name: 200, size: 72, state: 104, source: 96, used: 120, updated: 84, added: 84, version: 64, author: 130, tags: 160, played: 84, package: 180, modver: 80 };
const ASC = new Set(["name", "source", "author", "tags", "package"]);
export const libraryColumns = (columns) => (columns || []).map((c) => ({
  ...c, cls: c.key, w: WIDTH[c.key] || 100, fixed: c.key === "name", dir: ASC.has(c.key) ? 1 : -1,
}));
