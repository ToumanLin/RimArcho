// A cell of the Mod library's table (16 §2.9): the library's rows and, when it is wide enough,
// Disabled's in the editor (16 §2.5). cells is view.LibCells; most the largest size, for the bar.
import { el } from "./state.js";
import { sizeBar } from "./membar.js";
import { stateMark } from "./rowmarks.js";

// useDots: "in 3 lists" as a dot per list, up to 6 and then +N; the words stay for assistive
// technology and the list names in the tooltip (V8)
function useDots(cell, n, words) {
  cell.textContent = "";
  const d = el("span", "udots");
  d.setAttribute("aria-hidden", "true");
  d.textContent = "●".repeat(Math.min(n, 6)) + (n > 6 ? " +" + (n - 6) : "");
  cell.append(d, el("span", "vis-hidden", words));
}

export function libCell(key, cells, most) {
  const v = cells[key] || "";
  const cell = el("span", "word-facts c " + key + (key === "state" && cells.code ? " " + cells.code : ""), v);
  if (key === "size") { cell.classList.add("num"); sizeBar(cell, cells.bytes, most); }
  // the state's mark before its words (16 §7); the words ellipsize, the mark keeps its size
  if (key === "state" && v && stateMark(cells.code)) { cell.textContent = ""; cell.insertAdjacentHTML("beforeend", stateMark(cells.code)); cell.append(el("span", "", v)); }
  if (key === "used" && cells.uses > 1) useDots(cell, cells.uses, v);
  if (key === "used" && cells.usedTitle) cell.title = cells.usedTitle;
  else if (v) cell.title = v;
  // a copy behind the Workshop (GitHub #80): its date tinted, the count on hover; the
  // text and the column keep their size, so a count that comes late moves nothing
  if (key === "updated" && cells.behind) { cell.classList.add("behind"); cell.title = v ? v + "\n" + cells.behind : cells.behind; }
  return cell;
}
