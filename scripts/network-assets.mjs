import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

export function stage(root, feed, zip, digest, helper, pin) {
  const size = 16 * 1024 * 1024;
  const envelope = readFileSync(feed);
  const meta = JSON.parse(Buffer.from(JSON.parse(envelope).payload, "base64"));
  if (meta.product !== "rimarcho/windows-amd64/network/1" || meta.sha256 !== digest)
    throw Error("wrong preview descriptor");
  mkdirSync(root);
  for (const [file, hash] of [[zip, digest], [helper, pin]]) {
    const bytes = readFileSync(file);
    if (!bytes.length || bytes.length > 200 * 1024 * 1024 ||
        createHash("sha256").update(bytes).digest("hex") !== hash ||
        (file === zip && meta.bytes !== bytes.length)) throw Error("asset mismatch");
    mkdirSync(join(root, hash));
    for (let i = 0; i * size < bytes.length; i++)
      writeFileSync(join(root, hash, i + ".bin"), bytes.subarray(i * size, (i + 1) * size));
  }
  writeFileSync(join(root, "network.json"), envelope);
  writeFileSync(join(root, "_headers"), "/network.json\n  Cache-Control: no-store\n");
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href)
  stage(...process.argv.slice(2));
