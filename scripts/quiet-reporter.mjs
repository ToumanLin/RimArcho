// A node --test reporter for agents (17 §4 "Tests"): one summary line when everything
// passes; on failure each failing test (file:line, name, message, its frames outside node's
// own code), and what that file wrote to stdout/stderr, capped.
//
//   node --test --test-reporter=./scripts/quiet-reporter.mjs "scripts/*.test.mjs" …
import path from "node:path";
import { fileURLToPath } from "node:url";

const MAX_LINES = 40;

const rel = (f) => {
  if (!f) return "?";
  try { f = f.startsWith("file:") ? fileURLToPath(f) : f; } catch { /* keep as is */ }
  return path.relative(process.cwd(), f).replace(/\\/g, "/");
};

// frames keeps stack lines that point at test or project files, not node internals.
export function frames(stack) {
  return String(stack || "").split("\n").filter((l) => /^\s+at /.test(l) && !/node:|node_modules|\(<anonymous>\)$/.test(l))
    .map((l) => "at " + l.trim().replace(/^at /, "").replace(/\(?(file:\/\/\/?[^)]+)\)?/, (_, u) => rel(u)))
    .slice(0, 4);
}

export function describe(fail) {
  const d = fail.details || {};
  let err = d.error || {};
  if (err.code === "ERR_TEST_FAILURE" && err.cause) err = err.cause;
  const where = fail.file ? `${rel(fail.file)}:${fail.line ?? "?"}` : "?";
  const msg = String(err.message ?? err).split("\n").filter((l) => l.trim());
  return [`✖ ${where} ${fail.name}`, ...[...msg, ...frames(err.stack)].slice(0, MAX_LINES).map((l) => "    " + l)];
}

export default async function* quiet(source) {
  let pass = 0, skip = 0, todo = 0, ms = 0;
  const fails = [], outByFile = new Map();
  for await (const { type, data } of source) {
    if (type === "test:pass") {
      if (data.details?.type === "suite") continue;
      if (data.skip) skip++; else if (data.todo) todo++; else pass++;
    } else if (type === "test:fail") {
      const err = data.details?.error;
      if (err?.failureType === "subtestsFailed") continue; // its failing subtest is listed
      fails.push(data);
    } else if (type === "test:stdout" || type === "test:stderr") {
      const k = rel(data.file);
      outByFile.set(k, (outByFile.get(k) || "") + data.message);
    } else if (type === "test:summary" && !data.file) {
      ms = data.duration_ms || 0;
    }
  }
  const secs = (ms / 1000).toFixed(0);
  if (!fails.length) {
    yield `ok: ${pass} test(s) passed, ${skip} skipped${todo ? `, ${todo} todo` : ""} (${secs} s)\n`;
    return;
  }
  const out = [`FAIL: ${fails.length} failing test(s); ${pass} passed (${secs} s)`];
  for (const f of fails) out.push(...describe(f));
  for (const file of new Set(fails.map((f) => rel(f.file)))) {
    const said = (outByFile.get(file) || "").split(/\r?\n/).filter((l) => l.trim() && !/ExperimentalWarning|--trace-warnings/.test(l));
    if (!said.length) continue;
    out.push(`--- output of ${file}${said.length > MAX_LINES ? ` (last ${MAX_LINES} of ${said.length} lines)` : ""}`);
    out.push(...said.slice(-MAX_LINES).map((l) => "    " + l));
  }
  yield out.join("\n") + "\n";
}
