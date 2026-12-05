// A stand-in for the feedback relay's /ping and /facts routes in VM tests (16 §2.14 "Usage
// count"): it listens on the guest's loopback, appends every POST as one JSON line (path,
// User-Agent, body) to a file, and answers 204; /mine and /forget answer as the relay would
// for an ID it holds nothing under, and /suspect (a suspicious Mod report, 16 §4.5) as the relay
// does when it stored one. Point RimArcho at it with
// RIMARCHO_USAGE_PING=http://127.0.0.1:<port>/ping so a test install is never counted, and with
// RIMARCHO_SUSPECT_URL=http://127.0.0.1:<port>/suspect so a test report never reaches the relay.
//
//   node scripts/vm/pingsink.mjs [port] [file]     (defaults 8787, pingsink.jsonl)
import http from "node:http";
import fs from "node:fs";
import { fileURLToPath } from "node:url";

export function sink(file) {
  return http.createServer((req, res) => {
    let body = "";
    req.on("data", (c) => (body += c));
    req.on("end", () => {
      if (req.method === "POST") {
        fs.appendFileSync(file, JSON.stringify({ at: new Date().toISOString(), path: req.url, agent: req.headers["user-agent"] || "", body }) + "\n");
      }
      if (req.method !== "POST") return res.writeHead(404).end();
      const json = (o) => res.writeHead(200, { "content-type": "application/json" }).end(JSON.stringify(o));
      if (req.url === "/mine") return json({ days: 0, first: "", last: "", facts: 0, retention_days: 180, rows: [] });
      if (req.url === "/forget") return json({ deleted: 0 });
      if (req.url === "/suspect") return json({ ok: true });
      res.writeHead(204).end();
    });
  });
}

if (process.argv[1] && fileURLToPath(import.meta.url) === fs.realpathSync(process.argv[1])) {
  const port = Number(process.argv[2] || 8787);
  const file = process.argv[3] || "pingsink.jsonl";
  sink(file).listen(port, "127.0.0.1", () => console.log(`pingsink on http://127.0.0.1:${port}, writing ${file}`));
}
