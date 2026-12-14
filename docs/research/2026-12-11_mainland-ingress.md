# Mainland ingress: live

Open question: how the Beijing ingress (17 §2.2 "Mainland ingress") behaves for players.
It went live on 2026-12-11.

## State

- `rimarcho-ingress` on the VPS listens on :443, TCP and UDP. Its certificate for
  `cn.airelaypro.com` comes from Let's Encrypt and renews by itself.
- `cn.airelaypro.com` has no ICP filing and was blocked by name on 2026-12-12. Since then
  RimArcho connects by the VPS's IP address with no SNI and pins the self-signed
  certificate's key (`feedback.MainlandPin`); the name keeps its Let's Encrypt certificate
  for connections that use it. Changing the VPS's address or its key needs a release.
- The Worker counts ingress clients by the ingress's sender hash (`INGRESS_SECRET`) and
  keeps Beijing research results under `bj:` bins.

## VM round (2026-12-11)

With the Worker's names and the DoH resolvers poisoned in the guest, a feedback report
from the window was filed through the ingress with its reply key (#69), and a
suspicious-Mod report from the CLI reached the Worker's database. With network.fallback
off the ingress was not tried. Reply reads failed quietly while blocked and worked once
the Worker was back. Mod facts were not exercised in the VM.

Again on 2026-12-13 with the address and pinned key, while the guest saw the name reset in
the TLS handshake: a suspicious-Mod report reached the Worker through the ingress.

## Left

- Receipt *reads* of replies (`GET /status/<n>`, `GET /suspect/status/<n>`) do not go
  through the ingress.
- The VPS has 3 Mbps: the Beijing target measures reachability, handshake and small
  responses, not download speed. Results compare transport variants within each target,
  never one target with the other.
