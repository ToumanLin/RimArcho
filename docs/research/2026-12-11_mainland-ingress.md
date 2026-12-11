# Mainland ingress: before public rollout

Open question: when and how the Beijing VPS's two roles (17 §2.2 "Mainland ingress") go
public. The code is built and runs on the VPS on loopback only. Nothing reaches players:
`feedback.MainlandHost` is empty and `cfg:network.ingress` has no surface.

## What runs today (2026-12-11)

- `rimarcho-ingress` (systemd, user `rimarcho-ingress`) on `127.0.0.1:8443` TCP and UDP,
  with a self-signed `localhost` certificate. No port is open in the Tencent firewall.
- Through an SSH tunnel to the real relay: `/health` 200; unknown and legacy paths 404;
  a wrong user-agent 403; bad JSON to `/facts` and `/suspect` comes back as the Worker's
  400 `bad_json`; a receipt read with an invalid key gives the Worker's 409, and with an
  unknown key its 404 `receipt_not_found`; an oversized report 413 without forwarding.
  None of these store anything at the Worker. QUIC (HTTP/3) checked on the VPS itself.

## Must be true before rollout

1. **ICP filing (`备案`).** A domain with an ICP filing for the VPS (the user's friend is on it).
   Tencent blocks HTTP and HTTPS to a mainland server for a domain without a filing. Decide whether the
   filing covers an API endpoint as well as the landing page; the filing type (`个人` or
   `企业`) may limit what the site may do.
2. **Data handling (PIPL) — the user decides.** Questions:
   - Does forwarding player feedback, Mod facts and suspicious-Mod reports from a mainland
     server to Cloudflare (outside the mainland) count as cross-border transfer of personal
     information? Feedback text and the optional contact field can hold personal
     information; facts and research results hold none by design.
   - Is consent at send time enough (the feedback form, the facts opt-in), or does the
     ingress need its own notice: "sent via a server in Beijing, then to Cloudflare"?
   - Does Transport Research consent (`network.research`, now `on:2`) have to name the
     Beijing server? If so, raise it to `on:3` so players agree again.
   - Is a personal filing allowed to run an endpoint that receives user submissions?
3. **The Worker's per-sender limits.** The Worker counts senders by `cf-connecting-ip`. Through
   the ingress every mainland player is one sender (the VPS): five reports a day would use
   everyone's per-sender allowance. Before rollout the Worker must tell the ingress
   apart. One option: the ingress sends a keyed hash of the client address (a secret
   shared only by the Worker and the VPS, rotated daily) in its own header, and the Worker
   counts that, only when the request carries the secret. That moves a derived identifier
   across the border, which question 2 must cover. The ingress's own limit
   (30 requests per client per 10 minutes, in memory) is a floor, not a replacement.
4. **Firewall (Tencent console, the user's).** Open TCP 443 and UDP 443 (HTTP/3; without
   UDP, the QUIC trials of the Beijing target fail and get counted as failures). TCP 80 only if the
   certificate comes by HTTP-01. Keep 22 limited to the user's addresses if possible.
5. **Domain and certificate.** A name such as `cn.<filed domain>` with A records to the VPS.
   The certificate comes from Tencent's free DV certificate or ACME (TLS-ALPN-01 on 443
   needs no port 80). It replaces `/etc/rimarcho-ingress/{cert,key}.pem`, followed by
   `systemctl restart rimarcho-ingress`. Renewal is manual until automated (check how long
   Tencent's free certificates last now).
6. **Switch on, in order:**
   1. Deploy the Worker with `transport-research.mjs`'s `target` change (already written
      and tested, not deployed). Clients send `target: "bj"` only after this; the old
      Worker refuses it with 400.
   2. `pwsh feedback-relay/ingress/deploy.ps1 -Listen :443`.
   3. Set `feedback.MainlandHost` in a release. The research target goes live for
      consenting players.
   4. Give `network.ingress` a surface (a `configKeys` entry and a Settings switch), still
      off by default. Possibly an `auto` value that turns it on for the zh-Hans
      network-language group (17 §2.2). That is a language hint, not location.
   5. A VM round: feedback, facts and a suspicious-Mod report through the ingress with
      the relay blocked; receipts and replies as without it.

## Also open

- Should receipt *reads* of replies (`GET /status/<n>`, `GET /suspect/status/<n>`) go
  through the ingress too? Today they do not: the task named uploads only.
- `reachabilityError` (internal/feedback) does not recognise Windows' `WSAECONNREFUSED`
  and `WSAECONNRESET`. On Windows a refused or reset connection to the relay is therefore
  final: neither the existing alternate (ECH, HTTP/3) nor the ingress is tried.
- The VPS has 3 Mbps: the Beijing target measures reachability, handshake and small
  responses, not download speed. Results compare transport variants within each target,
  never one target with the other.
