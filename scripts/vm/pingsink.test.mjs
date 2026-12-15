import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { sink } from "./pingsink.mjs";

test("pingsink records each POST and answers 204", async () => {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "pingsink-"));
  const file = path.join(dir, "p.jsonl");
  const srv = sink(file);
  await new Promise((r) => srv.listen(0, "127.0.0.1", r));
  const url = `http://127.0.0.1:${srv.address().port}/ping`;
  const res = await fetch(url, { method: "POST", headers: { "user-agent": "RimArcho/1.2.0" }, body: '{"kind":"ping"}' });
  assert.equal(res.status, 204);
  assert.equal((await fetch(url)).status, 404);
  const base = `http://127.0.0.1:${srv.address().port}`;
  assert.deepEqual(await (await fetch(base + "/forget", { method: "POST", body: "{}" })).json(), { deleted: 0 });
  assert.equal((await (await fetch(base + "/mine", { method: "POST", body: "{}" })).json()).days, 0);
  srv.closeAllConnections(); // fetch keeps its connection alive: close() alone can wait on it
  await new Promise((r) => srv.close(r));
  const lines = fs.readFileSync(file, "utf8").trim().split("\n").map((l) => JSON.parse(l));
  assert.equal(lines.length, 3);
  assert.equal(lines[0].path, "/ping");
  assert.equal(lines[0].agent, "RimArcho/1.2.0");
  assert.equal(lines[0].body, '{"kind":"ping"}');
  fs.rmSync(dir, { recursive: true });
});
