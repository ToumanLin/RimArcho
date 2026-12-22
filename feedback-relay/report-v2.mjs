const DAY = 86400_000;
const KEY_WINDOW = 7 * DAY;
const CLOCK_LEEWAY = 5 * 60_000;
const JOB_WINDOW = 60 * 60_000;
const RETRY_DELAY = 30_000;

function reply(status, body) {
  return Response.json(body, { status, headers: { "cache-control": "no-store" } });
}

// The timestamp bounds the replay window even after the receipt's alarm has removed it.
export function deliveryKeyTime(id, now) {
  if (!/^[0-9a-f]{12}-[0-9a-f]{32}$/.test(id)) return null;
  const t = parseInt(id.slice(0, 12), 16);
  return t >= now - KEY_WINDOW && t <= now + CLOCK_LEEWAY ? t : null;
}

export class ReceiptDelivery {
  constructor(state, ops) {
    this.storage = state.storage;
    this.ops = ops;
  }

  async fetch(request) {
    if (request.method === "POST") {
      const body = await request.json();
      const current = await this.storage.transaction(async (txn) => {
        const saved = await txn.get("delivery");
        if (saved) return saved;
        const data = {
          digest: body.digest, key: body.key, created: body.now,
          expires: Math.max(body.keyTime + KEY_WINDOW + CLOCK_LEEWAY, body.now + JOB_WINDOW),
          phase: "queued", sender: body.sender, day: body.day,
          items: body.reports.map((report) => ({ report, state: "queued" })),
        };
        await Promise.all([txn.put("delivery", data), this.storage.setAlarm(body.now + RETRY_DELAY)]);
        return data;
      });
      if (current.digest !== body.digest) return reply(409, { error: "idempotency_conflict" });
    }
    await this.advance().catch(() => {});
    const data = await this.storage.get("delivery");
    if (!data) return reply(404, { error: "receipt_not_found" });
    const issues = data.items.filter((x) => x.sent).map((x) => x.sent);
    if (data.phase === "done") return reply(200, { ...issues[0], issues });
    if (data.phase === "error") return reply(data.status, { error: data.error, issues, ...issues[0] });
    return reply(202, { error: "delivery_pending", issues });
  }

  // Events interleave while awaiting I/O; one live isolate drives at most one delivery.
  async advance() {
    if (this.running) return;
    this.running = true;
    try {
      await this.run();
    } finally {
      this.running = false;
    }
  }

  async save(data) {
    await this.storage.put("delivery", data);
    // GitHub must not be called before the sending state is durable.
    await this.storage.sync();
  }

  async reject(data, status, error) {
    data.phase = "error";
    data.status = status;
    data.error = error;
    for (const item of data.items) delete item.report;
    await this.save(data);
    await this.storage.setAlarm(data.expires);
  }

  async run() {
    const data = await this.storage.get("delivery");
    if (!data || data.phase === "done" || data.phase === "error") return;
    const now = this.ops.now();
    if (data.created + JOB_WINDOW <= now) return this.reject(data, 409, "delivery_unconfirmed");
    await this.storage.setAlarm(now + RETRY_DELAY);
    if (data.phase === "reserving") {
      // A restart interrupted quota accounting before any Issue could be created.
      return this.reject(data, 503, "delivery_quota_unknown");
    }
    if (data.phase === "queued") {
      data.phase = "reserving";
      await this.save(data);
      const denied = await this.ops.claim(data);
      if (denied) return this.reject(data, 429, denied);
      data.phase = "delivering";
      await this.save(data);
    }

    for (const [index, item] of data.items.entries()) {
      if (item.state === "done") continue;
      if (!item.marker) item.marker = await this.ops.marker(data.key, index);
      let issue;
      if (item.state === "queued") {
        item.state = "sending";
        await this.save(data);
        try {
          issue = await this.ops.create(item.report, item.marker);
          if (!Number.isSafeInteger(issue?.number) || issue.number < 1 || !issue.html_url) {
            throw new Error("no issue receipt");
          }
        } catch (error) {
          if (error.definitelyRejected) {
            await this.ops.refund(data, data.items.length - index, index).catch(() => {});
            return this.reject(data, 502, "github");
          }
          // No second create for this item, even when the first response was lost.
          return;
        }
      } else {
        if (item.nextRead > now) return;
        item.nextRead = now + RETRY_DELAY;
        await this.save(data);
        issue = await this.ops.find(item.marker, data.created, item.report);
        if (!issue) return;
      }

      item.sent = await this.ops.finish(issue, item.report, data.key, index);
      item.state = "done";
      delete item.report;
      delete item.nextRead;
      await this.save(data);
    }
    data.phase = "done";
    await this.save(data);
    await this.storage.setAlarm(data.expires);
  }

  async alarm() {
    const data = await this.storage.get("delivery");
    if (!data) return;
    if (data.expires <= this.ops.now()) {
      await this.storage.deleteAll();
    } else if (data.phase === "done" || data.phase === "error") {
      await this.storage.setAlarm(data.expires);
    } else if (this.running) {
      await this.storage.setAlarm(this.ops.now() + RETRY_DELAY);
    } else {
      // If network I/O or a reconciliation read throws, the next alarm retries the read.
      await this.advance();
    }
  }
}
