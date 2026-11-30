#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# Automated Free TLS Certificate Provisioner (Let's Encrypt / ZeroSSL)
# Logistic BGS Production Gateway - QUIC (HTTP/3) & gRPC Enabled
# ==============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROD_DIR="$(cd "${SCRIPT_DIR}/.." && pwd)"

load_env_file() {
  local target_file="$1"
  if [[ -f "${target_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    source <(grep -v '^[[:space:]]*#' "${target_file}" | grep -v '^[[:space:]]*$' | tr -d '\r')
    set +a
  fi
}

if [[ -n "${ENV_FILE:-}" && -f "${ENV_FILE}" ]]; then
  load_env_file "${ENV_FILE}"
elif [[ -f "${PROD_DIR}/.env" ]]; then
  load_env_file "${PROD_DIR}/.env"
elif [[ -f "${PROD_DIR}/.env.example" ]]; then
  load_env_file "${PROD_DIR}/.env.example"
fi

DOMAIN="${DOMAIN:-${1:-}}"
EMAIL="${EMAIL:-${2:-}}"
STAGING="${STAGING:-0}"
PROVIDER="${PROVIDER:-letsencrypt}" # 'letsencrypt' or 'zerossl'

print_usage() {
  cat <<EOF
Usage:
  DOMAIN="api.yourdomain.com" EMAIL="admin@yourdomain.com" ./init-letsencrypt.sh
  ./init-letsencrypt.sh <domain> <email> [staging: 0|1] [provider: letsencrypt|zerossl]

Options:
  DOMAIN    : Fully qualified domain name pointing to this server IP
  EMAIL     : Contact email for ACME certificate registration and expiration notices
  STAGING   : Set to 1 to use Let's Encrypt Staging environment (prevents rate limits)
  PROVIDER  : 'letsencrypt' (default) or 'zerossl' (free 90-day multi-domain)

Examples:
  ./init-letsencrypt.sh bgs.logistic.com admin@logistic.com
  STAGING=1 ./init-letsencrypt.sh staging.bgs.logistic.com admin@logistic.com
  PROVIDER=zerossl ./init-letsencrypt.sh bgs.logistic.com admin@logistic.com
EOF
}

if [[ -z "${DOMAIN}" || -z "${EMAIL}" ]]; then
  echo "Error: DOMAIN and EMAIL are required." >&2
  print_usage
  exit 1
fi

CERT_DIR="${PROD_DIR}/gateway/certs"
CERTBOT_WWW="${PROD_DIR}/gateway/certbot/www"
CERTBOT_CONF="${PROD_DIR}/gateway/certbot/conf"

mkdir -p "${CERT_DIR}" "${CERTBOT_WWW}" "${CERTBOT_CONF}"

echo "=========================================================="
echo "Requesting Free TLS Certificate for: ${DOMAIN}"
echo "Provider: ${PROVIDER} (Staging: ${STAGING})"
echo "=========================================================="

# Build Certbot CLI arguments
CERTBOT_ARGS=(
  certonly
  --webroot
  -w /var/www/certbot
  -d "${DOMAIN}"
  --email "${EMAIL}"
  --rsa-key-size 4096
  --agree-tos
  --non-interactive
)

if [[ "${STAGING}" == "1" ]]; then
  echo "==> Using Let's Encrypt Staging environment..."
  CERTBOT_ARGS+=(--staging)
fi

if [[ "${PROVIDER}" == "zerossl" ]]; then
  echo "==> Using ZeroSSL ACME Directory..."
  CERTBOT_ARGS+=(--server "https://acme.zerossl.com/v2/DV90")
fi

echo "==> Executing Certbot ACME HTTP-01 challenge..."
docker run --rm \
  -v "${CERTBOT_WWW}:/var/www/certbot" \
  -v "${CERTBOT_CONF}:/etc/letsencrypt" \
  certbot/certbot \
  "${CERTBOT_ARGS[@]}"

LIVE_DIR="${CERTBOT_CONF}/live/${DOMAIN}"
if [[ -f "${LIVE_DIR}/fullchain.pem" && -f "${LIVE_DIR}/privkey.pem" ]]; then
  echo "==> Certificates successfully obtained!"
  cp -f "${LIVE_DIR}/fullchain.pem" "${CERT_DIR}/fullchain.pem"
  cp -f "${LIVE_DIR}/privkey.pem" "${CERT_DIR}/privkey.pem"
  chmod 644 "${CERT_DIR}/fullchain.pem"
  chmod 600 "${CERT_DIR}/privkey.pem"

  echo "==> Reloading Nginx Gateway to activate new certificates..."
  # If running in Docker Swarm:
  if docker service inspect bgs_gateway_gateway >/dev/null 2>&1; then
    docker service update --force bgs_gateway_gateway
  fi

  echo "=========================================================="
  echo "TLS Certificate successfully activated!"
  echo "  - Certificate: ${CERT_DIR}/fullchain.pem"
  echo "  - Private Key: ${CERT_DIR}/privkey.pem"
  echo "  - HTTPS:       https://${DOMAIN}"
  echo "  - QUIC/HTTP3:  curl --http3 https://${DOMAIN/api/ping"
  echo "  - gRPC:        grpcurl -proto proto/v1/auth.proto ${DOMAIN}:443 v1.AuthService/Validate"
  echo "=========================================================="
else
  echo "Error: Certbot succeeded but certificates were not found in ${LIVE_DIR}" >&2
  exit 1
fi
