// node feedback-relay/suspect-harness.mjs [port] — no account, files or outbound calls.
import { createServer } from "node:http";
import { Readable } from "node:stream";
import { handle } from "./worker.mjs";
import { uploadEnv, reader } from "./suspect-local.mjs";

const env = uploadEnv();
const server = createServer(async (req, res) => {
  try {
    if (!/^\/suspect(?:$|\/upload\/|\/status\/)/.test(req.url)) return res.writeHead(404).end();
    const url = new URL("http://127.0.0.1" + req.url);
    if (url.pathname !== "/suspect" && !url.pathname.startsWith("/suspect/")) return res.writeHead(404).end();
    const headers = new Headers(req.headers);
    headers.set("cf-connecting-ip", "192.0.2.1");
    const request = new Request(url, {
      method: req.method, headers, duplex: "half",
      body: ["POST", "PUT"].includes(req.method) ? Readable.toWeb(req) : undefined,
    });
    const response = await handle(request, env);
    res.writeHead(response.status, Object.fromEntries(response.headers));
    res.end(Buffer.from(await response.arrayBuffer()));
  } catch {
    if (!res.headersSent) res.writeHead(500);
    res.end();
  }
});
server.listen(Number(process.argv[2] ?? 8787), "127.0.0.1", () => {
  console.log("RIMARCHO_SUSPECT_URL=http://127.0.0.1:" + server.address().port + "/suspect");
  console.log("SUSPECT_SAMPLE_READER=" + reader);
});
