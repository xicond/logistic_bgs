#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
CERT_FILE="${SCRIPT_DIR}/server.crt"
KEY_FILE="${SCRIPT_DIR}/server.key"

if [[ -f "${CERT_FILE}" && -f "${KEY_FILE}" ]]; then
  echo "==> TLS certificates already exist at ${SCRIPT_DIR}."
  exit 0
fi

echo "==> Generating self-signed TLS certificates for Nginx Gateway (HTTPS, QUIC/HTTP3 & gRPC)..."

SAN="DNS:localhost,IP:127.0.0.1,DNS:host.docker.internal,DNS:gateway,DNS:*.logistic-bgs.internal"

openssl req -x509 -nodes -days 3650 -newkey rsa:2048 \
  -keyout "${KEY_FILE}" \
  -out "${CERT_FILE}" \
  -subj "/CN=localhost/O=Logistic BGS Production Gateway" \
  -addext "subjectAltName=${SAN}"

chmod 600 "${KEY_FILE}"
chmod 644 "${CERT_FILE}"

echo "==> Certificates successfully generated:"
echo "    - Cert: ${CERT_FILE}"
echo "    - Key:  ${KEY_FILE}"
