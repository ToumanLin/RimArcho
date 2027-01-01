import assert from "node:assert/strict";
import { test } from "node:test";
import { readFileSync } from "node:fs";

// Each load of the page is a new module over the window's one sessionStorage.
const source = readFileSync(new URL("../assets/js/pagerestore.js", import.meta.url), "utf8");
const store = new Map();
globalThis.sessionStorage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v) };
let loads = 0;
const load = () => import("data:text/javascript," + encodeURIComponent(source + "\n// " + ++loads));

// 16 §8.2: a page loaded again after its process ended opens where the player was; a new
// window opens on Start.
test("a new window has no page to come back to", async () => {
  store.clear();
  assert.equal((await load()).lastPage(), null);
});

test("a page loaded again opens the page it was on; forms and details fall back to the one before", async () => {
  store.clear();
  const first = await load();
  for (const id of ["home", "library", "full", "build", "guide"]) first.notePage(id);
  assert.equal((await load()).lastPage(1e6), "library");
  first.notePage("plan:7");
  assert.equal((await load()).lastPage(1e6), "plan:7");
});

test("a page that ends the window again at once is not opened a second time", async () => {
  store.clear();
  (await load()).notePage("settings");
  const second = await load();
  assert.equal(second.lastPage(1e6), "settings");
  second.notePage("settings");
  const third = await load();
  assert.equal(third.lastPage(1e6 + 5e3), "home");
  third.notePage("home");
  third.notePage("saves");
  assert.equal((await load()).lastPage(1e6 + 600e3), "saves");
});

// A new window whose player opens a page before the start has read everything once said "The
// window crashed and was loaded again".
test("a page opened while a new window still starts stays, and is no crash", async () => {
  store.clear();
  const page = await load();
  page.notePage("performance");
  assert.equal(page.lastPage(1e6), "performance");
  assert.equal(page.loadedAgain, false);
  assert.equal((await load()).loadedAgain, true);
});
