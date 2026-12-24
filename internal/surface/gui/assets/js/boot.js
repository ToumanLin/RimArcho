// The start-up screen's figure (its loop, or its still with motion still or reduced), chosen before main.js and Init (16 §7.1 "Archo figure"):
// the cached ui.archo.motion and the round-robin expression come from localStorage. CSS shows
// the screen only after 0.21 s, so a fast start never sees it; js/archo.js takes over from here.
(() => {
  const box = document.getElementById("boot");
  if (!box) return;
  let mode = "live", turn = 0;
  try { mode = localStorage.getItem("ui.archo.motion") || "live"; turn = +localStorage.getItem("archo.turn") || 0; } catch { /* defaults */ }
  if (mode === "off") { document.documentElement.dataset.archo = "off"; box.remove(); return; } // Archo off
  const pool = ["neutral", "smug", "laugh", "wink", "think", "ponder", "yum"];
  const expr = pool[turn % pool.length];
  try { localStorage.setItem("archo.turn", (turn + 1) % 1000); } catch { /* storage can be off */ }
  const img = new Image();
  img.alt = ""; img.decoding = "async"; img.draggable = false;
  img.dataset.expr = expr;
  img.onload = () => { img.dataset.t0 = performance.now(); }; // when its loop began (js/holiday.js)
  // with motion the loop itself (no still ever shows then); theme.js has set data-motion
  const live = mode === "live" && !matchMedia("(prefers-reduced-motion: reduce)").matches && document.documentElement.dataset.motion !== "reduced";
  img.dataset.live = live ? "1" : "";
  import("./holiday.js").then((h) => h.dressBoot(img), () => {}); // the hat, before main.js is there
  img.src = live ? "/archo/archo-s/anim/" + expr + ".webp" : "/archo/archo-s/stills/" + expr + "@360.webp";
  box.querySelector(".archo-slot").append(img);
})();
