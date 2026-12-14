#!/bin/sh
# Runs on the VPS as root (deploy.ps1 uploads it with the binary and the unit to $1 and runs
# it with sudo). Idempotent: every step checks or overwrites.
set -eu
src=$1
listen=${2:-127.0.0.1:8443}
upstream=${3:-https://feedback.zixianz.com}
acme=${4:-}

# A system user with no home, no shell and no password.
if ! id rimarcho-ingress >/dev/null 2>&1; then
  useradd --system --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin rimarcho-ingress
fi

install -o root -g root -m 0755 "$src/rimarcho-ingress" /usr/local/bin/rimarcho-ingress
install -o root -g root -m 0644 "$src/rimarcho-ingress.service" /etc/systemd/system/rimarcho-ingress.service
install -d -o root -g rimarcho-ingress -m 0750 /etc/rimarcho-ingress

# The secret shared with the Worker (INGRESS_SECRET), made once; deploy.ps1 hands it to the
# Worker. Only root reads it (systemd reads the environment file as root).
if [ ! -s /etc/rimarcho-ingress/secret ]; then
  umask 077
  head -c 32 /dev/urandom | base64 | tr -d '\n=' | tr '+/' '-_' > /etc/rimarcho-ingress/secret
fi
chown root:root /etc/rimarcho-ingress/secret
chmod 0600 /etc/rimarcho-ingress/secret

# The self-signed certificate always answers connections by IP (no SNI): RimArcho pins its
# key. -acme adds a Let's Encrypt certificate for connections that name the host.
tls="-cert /etc/rimarcho-ingress/cert.pem -key /etc/rimarcho-ingress/key.pem"
if [ -n "$acme" ]; then
  tls="$tls -acme $acme"
fi
printf 'LISTEN=%s\nUPSTREAM=%s\nTLS_ARGS=%s\nINGRESS_SECRET=%s\n' "$listen" "$upstream" "$tls" "$(cat /etc/rimarcho-ingress/secret)" > /etc/rimarcho-ingress/env.new
chmod 0600 /etc/rimarcho-ingress/env.new
mv /etc/rimarcho-ingress/env.new /etc/rimarcho-ingress/env

# The pinned certificate, made once. Its key must never change: RimArcho releases carry its
# SHA-256 (feedback.MainlandPin). The certificate itself may be remade from the same key.
if [ ! -s /etc/rimarcho-ingress/cert.pem ] || [ ! -s /etc/rimarcho-ingress/key.pem ]; then
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 3650 \
    -subj /CN=localhost -addext subjectAltName=DNS:localhost,IP:127.0.0.1 \
    -keyout /etc/rimarcho-ingress/key.pem -out /etc/rimarcho-ingress/cert.pem 2>/dev/null
fi
chown root:rimarcho-ingress /etc/rimarcho-ingress/cert.pem /etc/rimarcho-ingress/key.pem
chmod 0644 /etc/rimarcho-ingress/cert.pem
chmod 0640 /etc/rimarcho-ingress/key.pem

# QUIC wants larger UDP buffers than the default (quic-go docs); harmless otherwise.
printf 'net.core.rmem_max=7500000\nnet.core.wmem_max=7500000\n' > /etc/sysctl.d/60-rimarcho-ingress.conf
sysctl -q -p /etc/sysctl.d/60-rimarcho-ingress.conf

systemctl daemon-reload
systemctl enable rimarcho-ingress.service >/dev/null 2>&1
systemctl restart rimarcho-ingress.service
sleep 1
systemctl is-active rimarcho-ingress.service
rm -rf "$src"
