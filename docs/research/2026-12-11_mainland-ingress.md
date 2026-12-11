# Mainland ingress: live

Open question: how the Beijing ingress (17 §2.2 "Mainland ingress") behaves for players.
It went live on 2026-12-11.

## State

- `rimarcho-ingress` on the VPS listens on :443, TCP and UDP. Its certificate for
  `cn.airelaypro.com` comes from Let's Encrypt and renews by itself.
- `cn.airelaypro.com` has no ICP filing (the filed domain is another one). Tencent may
  block it once its checks notice. Clients lose nothing then: the ingress is only tried
  after the Worker failed. If that happens, move to a subdomain of the filed domain:
  an A record, `deploy.ps1 -Listen :443 -Acme <host>`, and `feedback.MainlandHost` in a
  release.
- The Worker counts ingress clients by the ingress's sender hash (`INGRESS_SECRET`) and
  keeps Beijing research results under `bj:` bins.

## Left

- A VM round with the Worker blocked: a report through the ingress, its receipt and
  replies.
- Receipt *reads* of replies (`GET /status/<n>`, `GET /suspect/status/<n>`) do not go
  through the ingress.
- The VPS has 3 Mbps: the Beijing target measures reachability, handshake and small
  responses, not download speed. Results compare transport variants within each target,
  never one target with the other.
