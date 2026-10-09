#!/bin/sh
set -e

CERT_DIR="/etc/nginx/certs"
WWW_CERTBOT="/var/www/certbot"

mkdir -p "${CERT_DIR}" "${WWW_CERTBOT}"

# Handle certificate naming compatibility (fullchain.pem vs server.crt)
if [ -f "${CERT_DIR}/server.crt" ] && [ ! -f "${CERT_DIR}/fullchain.pem" ]; then
    ln -sf "${CERT_DIR}/server.crt" "${CERT_DIR}/fullchain.pem"
fi

if [ -f "${CERT_DIR}/server.key" ] && [ ! -f "${CERT_DIR}/privkey.pem" ]; then
    ln -sf "${CERT_DIR}/server.key" "${CERT_DIR}/privkey.pem"
fi

# If neither Let's Encrypt nor custom certificates exist, generate a safe fallback self-signed cert
if [ ! -f "${CERT_DIR}/fullchain.pem" ] || [ ! -f "${CERT_DIR}/privkey.pem" ]; then
    echo "==> [Gateway Entrypoint] No TLS certificate found in ${CERT_DIR}."
    echo "==> [Gateway Entrypoint] Generating self-signed TLS certificate (fallback for HTTPS, QUIC/HTTP3, and gRPC)..."

    SAN="DNS:localhost,IP:127.0.0.1,DNS:host.docker.internal,DNS:gateway,DNS:*.logistic-bgs.internal"

    openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
        -keyout "${CERT_DIR}/privkey.pem" \
        -out "${CERT_DIR}/fullchain.pem" \
        -subj "/CN=localhost/O=Logistic BGS Production Gateway" \
        -addext "subjectAltName=${SAN}" >/dev/null 2>&1

    chmod 600 "${CERT_DIR}/privkey.pem"
    chmod 644 "${CERT_DIR}/fullchain.pem"
    echo "==> [Gateway Entrypoint] Fallback certificates generated successfully."
fi

exec "$@"
