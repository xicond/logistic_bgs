#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# Automated TLS Certificate Renewal (Let's Encrypt / ZeroSSL)
# Run every 60-90 days via cron: 0 3 1 * * /path/to/production/scripts/renew-certs.sh
# ==============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

CERT_DIR="${PROD_DIR}/gateway/certs"
CERTBOT_WWW="${PROD_DIR}/gateway/certbot/www"
CERTBOT_CONF="${PROD_DIR}/gateway/certbot/conf"

echo "==> Running Certbot certificate renewal check..."

docker run --rm \
  -v "${CERTBOT_WWW}:/var/www/certbot" \
  -v "${CERTBOT_CONF}:/etc/letsencrypt" \
  certbot/certbot renew --webroot -w /var/www/certbot --quiet

# Find newest certificate fullchain if renewed
NEWEST_CERT=$(find "${CERTBOT_CONF}/live" -name "fullchain.pem" 2>/dev/null | head -n 1 || true)
if [[ -n "${NEWEST_CERT}" ]]; then
  CERT_PARENT="$(dirname "${NEWEST_CERT}")"
  cp -f "${CERT_PARENT}/fullchain.pem" "${CERT_DIR}/fullchain.pem"
  cp -f "${CERT_PARENT}/privkey.pem" "${CERT_DIR}/privkey.pem"

  if docker service inspect bgs_gateway_gateway >/dev/null 2>&1; then
    docker service update --force bgs_gateway_gateway
    echo "==> Gateway updated with renewed certificates."
  fi
fi

echo "==> Certificate renewal check completed."
