const MAX_TTL = 60;
const DNS_TYPE_HTTPS = 65;
const RESOLVERS = [
  ["cloudflare-doh", "https://cloudflare-dns.com/dns-query"],
  ["google-doh", "https://dns.google/resolve"],
];

function send(status, body, cache = "no-store") {
  return Response.json(body, { status, headers: { "cache-control": cache } });
}

function readConfigs(dns, host) {
  if (dns.Status !== 0 || dns.TC) return [];
  const configs = [];
  for (const rr of dns.Answer || []) {
    if (rr.type !== DNS_TYPE_HTTPS || rr.name?.toLowerCase().replace(/\.$/, "") !== host ||
        !Number.isInteger(rr.TTL) || rr.TTL < 1) continue;
    const data = /^([1-9]\d{0,4})\s+\.\s+(.+)$/.exec(rr.data);
    if (!data || Number(data[1]) > 65535) continue;
    // Match complete SvcParam tokens, not text inside another parameter's quotes.
    const params = data[2].match(/(?:[^\s"\\]|\\.|"(?:[^"\\]|\\.)*")+/g) || [];
    const ech = params.filter((param) => param.startsWith("ech="));
    if (ech.length !== 1) continue;
    const match = /^ech=(?:"([A-Za-z0-9+/]+=*)"|([A-Za-z0-9+/]+=*))$/.exec(ech[0]);
    const encoded = match?.[1] || match?.[2];
    if (!encoded || encoded.length > 4096) continue;
    try {
      const bytes = atob(encoded);
      if (btoa(bytes) !== encoded || bytes.length < 6 ||
          bytes.charCodeAt(0) * 256 + bytes.charCodeAt(1) !== bytes.length - 2) continue;
      configs.push({ encoded, ttl: rr.TTL });
    } catch { /* malformed DNS value */ }
  }
  return configs;
}

export async function echBootstrap(request, host, { fetchFn, now, cache }) {
  const url = new URL(request.url);
  if (!host || url.hostname !== host || url.search) return send(404, { error: "not_found" });
  if (request.method !== "GET") return send(405, { error: "method" });

  const key = new Request(url.origin + "/ech-config");
  if (cache) {
    try {
      const hit = await cache.match(key);
      if (hit && (await hit.clone().json()).expires_at > Math.floor(now() / 1000)) return hit;
    } catch { /* cache unavailable */ }
  }

  let failure = "resolver_failed";
  const attempts = [];
  for (const [source, endpoint] of RESOLVERS) {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 1500);
    try {
      const upstream = new URL(endpoint);
      upstream.searchParams.set("name", host);
      upstream.searchParams.set("type", String(DNS_TYPE_HTTPS));
      const started = Math.floor(now() / 1000);
      const res = await fetchFn(upstream, {
        headers: { accept: "application/dns-json" },
        redirect: "manual", signal: controller.signal,
      });
      attempts.push({ source, status: res.status });
      if (!res.ok) continue;
      const records = readConfigs(await res.json(), host);
      if (!records.length) {
        failure = "no_ech_config";
        continue;
      }
      const age = Number(res.headers.get("age") || 0);
      if (!Number.isSafeInteger(age) || age < 0) continue;
      const { encoded, ttl } = records[0];
      const expires = started + Math.min(ttl - age, MAX_TTL);
      const issued = Math.floor(now() / 1000);
      if (expires <= issued) {
        failure = "no_fresh_ech_config";
        continue;
      }
      const reply = send(200, {
        version: 1, host, source, ech_config_list: encoded,
        issued_at: issued, expires_at: expires,
      }, `public, max-age=${expires - issued}`);
      if (cache) await cache.put(key, reply.clone()).catch(() => {});
      return reply;
    } catch (error) {
      attempts.push({ source, error: controller.signal.aborted ? "timeout" : error.name });
    } finally {
      clearTimeout(timer);
    }
  }
  return send(503, { error: failure, attempts });
}
