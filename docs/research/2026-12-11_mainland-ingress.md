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

## VM round (2026-12-11)

With the Worker's names and the DoH resolvers poisoned in the guest, a feedback report
from the window was filed through the ingress with its reply key (#69), and a
suspicious-Mod report from the CLI reached the Worker's database. With network.fallback
off the ingress was not tried. Reply reads failed quietly while blocked and worked once
the Worker was back. Mod facts were not exercised in the VM.

## Left

- Receipt *reads* of replies (`GET /status/<n>`, `GET /suspect/status/<n>`) do not go
  through the ingress.
- The VPS has 3 Mbps: the Beijing target measures reachability, handshake and small
  responses, not download speed. Results compare transport variants within each target,
  never one target with the other.
