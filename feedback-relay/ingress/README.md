# Mainland ingress

A small Go server for a mainland VPS (17 §2.2 "Mainland ingress"). It does two things:

1. **Transport Research control target.** `GET`/`HEAD /health` answers like the Worker's
   (`{"ok":true,"country":"","asn":0,"colo":""}`), over TCP (HTTP/1.1, HTTP/2) and QUIC v1
   (HTTP/3) on the same port. It serves no `/ech-config`, so RimArcho skips the two ECH
   trials for this target instead of counting them as failures.
2. **Forwarder to the feedback relay.** Only `POST /report/v2`, `GET /report/v2` (the
   receipt), `POST /facts`, `POST /suspect` and `POST /transport-research/v1` (research agent,
   no sender hash) are forwarded, one attempt each, to
   `https://feedback.zixianz.com`. Everything else is 404. The Worker's status code and body
   come back unchanged, so receipts (`Idempotency-Key`) keep their meaning; a Worker the
   ingress cannot reach is `502 {"error":"upstream_unreachable"}`, which RimArcho treats as
   still pending. Same user-agent check as the Worker; size limits three times the Worker's
   string limits in bytes (the Worker still applies its own); 30 requests per client per
   10 minutes and 64 at once.

It is not a general proxy and never serves RimArcho downloads.

## What it keeps

Nothing about requests on disk. A body is held in memory for its one forward; there is no queue and no
access log. The only line it prints is the start line. Go's TLS handshake errors (which
name the client address) are discarded. The per-client limit keys on a keyed hash of the
address with a key made at start, and drops all counts every 10 minutes. Only
`User-Agent`, `Content-Type` and `Idempotency-Key` are forwarded, no address and no
`X-Forwarded-For`, plus `X-Rimarcho-Sender` (a keyed hash of the client's address and the
UTC day under `INGRESS_SECRET`) and `X-Rimarcho-Ingress` (its tag), which the Worker's
per-sender limits count instead of the VPS's address. The only file it writes is the
Let's Encrypt cache in `/var/lib/rimarcho-ingress`.

There is no reverse proxy: the program terminates TLS itself, so there is no nginx or
Caddy access log to turn off. systemd runs it as the unprivileged `rimarcho-ingress` user
with the whole file system read-only (`ProtectSystem=strict`, a private in-memory `/tmp`).
`TestIngressWritesNothing` checks the program itself.

## Deploy

From this PC (`ssh lighthouse` must work):

```powershell
pwsh feedback-relay/ingress/deploy.ps1
```

It builds `linux/amd64`, uploads the binary, `rimarcho-ingress.service` and `install.sh`,
and runs `install.sh` with sudo: the user, the binary in `/usr/local/bin`, the unit,
`/etc/rimarcho-ingress/env` (`LISTEN`, `UPSTREAM`, `TLS_ARGS`, `INGRESS_SECRET`, made once
in `/etc/rimarcho-ingress/secret`), a self-signed `localhost` certificate if none is there, larger UDP buffers for QUIC, then restart and a check of both legs.
Running it again is safe. It never touches the firewall: ports are opened in the Tencent
console.

`-Listen` accepts a loopback address, or `:443` with `-Acme`. Today it listens on
`127.0.0.1:8443` (TCP and UDP). To try it from this PC:

```powershell
ssh -N -L 18443:127.0.0.1:8443 lighthouse
```

then `curl --cacert cert.pem https://localhost:18443/health` (the certificate from
`sudo cat /etc/rimarcho-ingress/cert.pem`). The tunnel carries TCP only; the QUIC leg is
checked on the VPS: `sudo rimarcho-ingress check -ca /etc/rimarcho-ingress/cert.pem`.

## Connections by address

RimArcho connects to the VPS's IP address with no server name and accepts only the key of
`/etc/rimarcho-ingress/cert.pem`, pinned in `feedback.MainlandPin`. That key must never
change: a new key means a new pin in a release first. Check that path from anywhere with
`rimarcho-ingress check -addr <ip>:443 -name "" -ca cert.pem`.

## Going public

`pwsh feedback-relay/ingress/deploy.ps1 -Listen :443 -Acme <host>` (TCP and UDP 443 open in
the Tencent console, the host's A record at the VPS); `-WorkerSecret` hands the secret to
the Worker (`wrangler secret put INGRESS_SECRET`) after it changes. What is left:
docs/research/2026-12-11_mainland-ingress.md.
