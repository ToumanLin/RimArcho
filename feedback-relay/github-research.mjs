// The GitHub study (17 §2.2 "GitHub study"): one run's fetches of the same file from GitHub,
// plainly and with each technique, in one report. That report is the pairing: it carries no run
// ID, address, URL or error text. transport-research.mjs admits, counts and expires it.
export const githubLegs = ["plain", "record1", "seg", "nosni", "ip2"];
const outcomes = {
  connect: ["error", "timeout", "canceled"],
  tls: ["error", "timeout", "canceled"],
  headers: ["error", "timeout", "canceled"],
  http: ["status"],
  body: ["ok", "invalid", "error", "timeout", "canceled"],
};
const bands = ["lt250ms", "lt1s", "lt3s", "gte3s"];
const exact = (o, keys) => o && typeof o === "object" &&
  Object.keys(o).length === keys.length && keys.every(k => Object.hasOwn(o, k));
const slot = t => t.result === "ok" ? "ok" : t.result === "skipped" ? "skip" : "fail";

export const isGithubStudy = o => o?.study === "github";

export function validGithubStudy(o) {
  const keys = ["study", "version", "sample", "dns", "dns_latency", "legs"];
  const optional = {
    install_id: v => typeof v === "string" && /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(v),
    lang_group: v => ["zh-Hans", "other"].includes(v),
    unsent: v => ["0", "1", "2+"].includes(v),
    upload_via: v => ["tcp-ech", "quic", "tcp", "bj"].includes(v),
  };
  for (const [k, ok] of Object.entries(optional)) {
    if (!Object.hasOwn(o, k)) continue;
    if (!ok(o[k])) return false;
    keys.push(k);
  }
  if (o.dns === "ok") {
    if (!["v4", "v6"].includes(o.family)) return false;
    keys.push("family");
  }
  if (!exact(o, keys) || o.version !== 1 || !["normal", "fallback"].includes(o.sample) ||
      !["ok", "error", "timeout", "other"].includes(o.dns) || !bands.includes(o.dns_latency) ||
      !Array.isArray(o.legs) || o.legs.length !== githubLegs.length) return false;
  const ran = [];
  for (const [i, t] of o.legs.entries()) {
    if (t?.leg !== githubLegs[i]) return false;
    if (t.stage === "skipped") {
      if (!exact(t, ["leg", "stage", "result", "latency"]) || t.result !== "skipped" || t.latency !== "none") return false;
      continue;
    }
    if (!exact(t, ["leg", "order", "gap", "stage", "result", "latency"]) || !Object.hasOwn(outcomes, t.stage) ||
        !outcomes[t.stage].includes(t.result) || !bands.includes(t.latency) ||
        !(t.order === 1 ? ["first"] : ["short", "clear"]).includes(t.gap)) return false;
    ran.push(t.order);
  }
  // Positions are 1 to n, each once; a name that did not resolve to GitHub ran nothing.
  return ran.sort().every((n, i) => n === i + 1) && (o.dns === "ok" ? ran.length > 0 : ran.length === 0);
}

export const githubPattern = o => o.legs.map(slot).join("/");
export const githubOrder = o => o.legs.map(t => t.order ?? 0).join("");

export function githubBins(o) {
  const bins = [["accepted", "all"], ["dns", o.dns], ["dns:latency", o.dns_latency]];
  if (o.unsent) bins.push(["unsent", o.unsent]);
  if (o.upload_via) bins.push(["upload-via", o.upload_via]);
  if (o.dns !== "ok") return bins;
  bins.push(["family", o.family], ["paired", githubPattern(o)]);
  const control = o.legs[0];
  for (const t of o.legs) {
    if (t !== control) {
      // The four-cell table: control, then technique. Pairs with a skip are incomplete.
      const pair = slot(control) + "/" + slot(t);
      bins.push(["pair:" + t.leg, pair]);
      if (control.order && t.order) {
        bins.push(["pair-order:" + t.leg, (control.order < t.order ? "control-first/" : "technique-first/") + pair]);
      }
    }
    if (!t.order) continue;
    bins.push([t.leg + ":result", t.stage + "/" + t.result], [t.leg + ":latency", t.result + "/" + t.latency],
      [t.leg + ":order", t.order + "/" + slot(t)], [t.leg + ":gap", t.gap + "/" + slot(t)]);
  }
  return bins;
}
