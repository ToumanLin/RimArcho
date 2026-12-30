// The search field's flight (16 §3.5): opened, the sidebar's field goes down to be the search
// panel's input row; closed, it goes back to its place. A picture of the field makes the trip,
// over the window, with transform and opacity only: the real input stands in the panel with the
// focus from the first moment, and a closed panel is gone at once, so nothing waits for it.
import { $, el } from "./state.js";

const MS = 220, EASE = "cubic-bezier(.35, .1, .2, 1)"; // slower off than --ease, or the trip is over before the eye has it
let trip = null; // the picture on its way: { flyer, runs, home: to the field }

const still = () => !!globalThis.matchMedia?.("(prefers-reduced-motion: reduce)").matches || document.documentElement?.dataset?.motion === "reduced";
// a field that is not shown (the first-run guide has no sidebar) has no place to fly from
const place = (n) => { const r = n?.getBoundingClientRect?.(); return r?.width && r.height ? r : null; };

// out: the field goes to row, pop's input row, and pop comes in round it.
export function out(pop, row) {
  const field = $("#find"), at = place(field);
  if (!at || !pop.animate || still()) return land();
  pop.classList.add("flown"); // its own entrance would shift what is measured here
  const to = place(row);
  if (!to) return pop.classList.remove("flown");
  if (trip?.home) turn();
  else { land(); launch(field, at, to, false); }
  field.classList.add("away");
  pop.animate([{ opacity: 0, transform: "translateY(8px)" }, { opacity: 0, offset: .45 }, { opacity: 1, transform: "none" }], { duration: MS });
}

// home: the panel closes; from is where its input row stood (rowPlace, read before it went).
export function home(from) {
  const field = $("#find");
  if (!field?.classList.contains("away")) return;
  if (trip) { if (!trip.home) turn(); return; }
  const to = place(field);
  if (from && to && !still()) launch(field, to, from, true);
  else field.classList.remove("away");
}

export const rowPlace = place;

// land ends a trip where it is: the layout changed under it (ctrl+b, a resized window).
export function land() {
  const t = trip;
  trip = null;
  t?.flyer.remove();
  for (const r of t?.runs || []) { r.onfinish = null; r.cancel(); }
  if (t?.home) $("#find")?.classList.remove("away");
}
globalThis.addEventListener?.("resize", land);

function turn() {
  trip.home = !trip.home;
  for (const r of trip.runs) r.reverse();
}

// launch: the picture lies on the input row (row) and starts as the field (at), or the other
// way round on the way home.
function launch(field, at, row, home) {
  const flyer = el("div", "flyer"), back = el("span", "fly-back"), face = el("span", "fly-face"), label = field.querySelector(".t")?.cloneNode(true);
  flyer.setAttribute("aria-hidden", "true");
  Object.assign(flyer.style, { left: row.left + "px", top: row.top + "px", width: row.width + "px", height: row.height + "px" });
  face.innerHTML = field.querySelector(".ic")?.innerHTML || "";
  if (label) face.append(label);
  flyer.append(back, face);
  $("#app").append(flyer);
  const ic = place(field.querySelector(".ic")) || at, mark = place(face.firstElementChild) || row;
  const run = (n, easing, ...frames) => n.animate(home ? frames.reverse() : frames, { duration: MS, easing, fill: "both" });
  const runs = [
    run(back, EASE, { transform: `translate(${at.left - row.left}px, ${at.top - row.top}px) scale(${at.width / row.width}, ${at.height / row.height})` }, { transform: "none" }),
    run(face, EASE, { transform: `translate(${ic.left - mark.left}px, ${ic.top + ic.height / 2 - mark.top - mark.height / 2}px)` }, { transform: "none" }),
    // the last part hands over to the row itself, where the player may have typed already
    run(flyer, "linear", { opacity: 1 }, ...(home ? [] : [{ opacity: 1, offset: .7 }]), { opacity: home ? 1 : 0 }),
  ];
  if (label) runs.push(run(label, "linear", { opacity: 1 }, { opacity: 0 }));
  trip = { flyer, runs, home };
  runs[0].onfinish = land;
}
