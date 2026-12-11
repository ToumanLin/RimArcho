# Mainland ingress: going live

Open question: the last steps before RimArcho uses the Beijing VPS (17 §2.2 "Mainland
ingress"). The filing is done.

## Done (2026-12-11)

- `rimarcho-ingress` runs on the VPS (systemd, user `rimarcho-ingress`), still on
  `127.0.0.1:8443` with a self-signed certificate until the domain points at it.
- The Worker is deployed with the `target: "bj"` research strata and `clientAddress`, and
  has `INGRESS_SECRET` (the VPS's `/etc/rimarcho-ingress/secret`), so each mainland player
  is a sender of their own.
- Through an SSH tunnel to the real Worker: health, refusals, the Worker's own `bad_json`
  and receipt answers all pass through.

## Left

1. A host name with an A record to the VPS.
2. Tencent console firewall: TCP 443 and UDP 443 (HTTP/3).
3. `pwsh feedback-relay/ingress/deploy.ps1 -Listen :443 -Acme <host>`: Let's Encrypt over
   TLS-ALPN-01, which accepts Let's Encrypt's subscriber agreement.
4. `feedback.MainlandHost = "<host>"` in the next release: research studies the Beijing
   target for consenting players; feedback, facts and suspicious-Mod reports try it after
   the Worker failed (network.fallback off stops that).
5. A VM round with the relay blocked: a report through the ingress, its receipt and replies.

## Also open

- Receipt *reads* of replies (`GET /status/<n>`, `GET /suspect/status/<n>`) do not go
  through the ingress.
- The VPS has 3 Mbps: the Beijing target measures reachability, handshake and small
  responses, not download speed. Results compare transport variants within each target,
  never one target with the other.
