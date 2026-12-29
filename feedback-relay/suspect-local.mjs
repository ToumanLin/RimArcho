// Synthetic, in-memory bindings shared by the Worker tests and the loopback Go harness.
import fs from "node:fs";
import { DatabaseSync } from "node:sqlite";
import { createHash } from "node:crypto";
import { SendGate, SuspectUpload } from "./worker.mjs";

function d1() {
  const db = new DatabaseSync(":memory:");
  db.exec(fs.readFileSync(new URL("./schema.sql", import.meta.url), "utf8"));
  return {
    db,
    fail: false,
    prepare(sql) {
      const self = this;
      const go = (fn) => { if (self.fail) throw new Error("D1 down"); return fn(); };
      return {
        bind: (...a) => ({
          run: async () => go(() => { const r = db.prepare(sql).run(...a); return { meta: { changes: Number(r.changes), last_row_id: Number(r.lastInsertRowid) } }; }),
          all: async () => go(() => ({ results: db.prepare(sql).all(...a).map((r) => ({ ...r })) })),
        }),
      };
    },
  };
}

function gates(Type = SendGate, bindings) {
  const objects = new Map();
  const storage = () => {
    const m = new Map();
    return { get: async (k) => structuredClone(m.get(k)), put: async (k, v) => void m.set(k, structuredClone(v)), async setAlarm(at) { this.alarmAt = at; }, deleteAll: async () => m.clear() };
  };
  return {
    objects,
    idFromName: (n) => n,
    get: (id) => {
      if (!objects.has(id)) objects.set(id, new Type({ storage: storage() }, bindings));
      const o = objects.get(id);
      return { fetch: (url, init) => o.fetch(new Request(url, init)) };
    },
  };
}

function kv() {
  const m = new Map();
  return { m, get: async (k) => m.get(k) ?? null, put: async (k, v) => void m.set(k, v) };
}

export const env = (over = {}) => ({ GITHUB_APP_KEY: "secret", USAGE: d1(), GATE: gates(), COUNTS: kv(), ...over });

export const reader = "local-synthetic-reader-only-123456789";

export function uploadEnv(over = {}) {
  // Node lacks workerd's crypto.DigestStream.
  crypto.DigestStream ??= class extends WritableStream {
    constructor(algorithm) {
      const hash = createHash(algorithm);
      const { promise, resolve } = Promise.withResolvers();
      super({ write: bytes => hash.update(bytes), close: () => resolve(hash.digest()) });
      this.digest = promise;
    }
  };
  const parts = new Map();
  const e = env({
    SUSPECT_UPLOAD: "on", SUSPECT_SAMPLE_READER: reader,
    SAMPLES: {
      parts,
      async put(k, bytes, options) {
        if (createHash("sha256").update(new Uint8Array(bytes)).digest("hex") !== options.sha256) throw new Error("checksum");
        parts.set(k, bytes.slice(0));
        return {};
      },
      async get(k) {
        return parts.has(k) ? { size: parts.get(k).byteLength, arrayBuffer: async () => parts.get(k).slice(0) } : null;
      },
      async delete(keys) { for (const key of keys) parts.delete(key); },
    },
    ...over,
  });
  e.UPLOADS = gates(SuspectUpload, e);
  return e;
}
