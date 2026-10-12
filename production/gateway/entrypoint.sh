#!/bin/sh
set -e

MAPS_DIR="/usr/local/etc/haproxy/maps"
mkdir -p "${MAPS_DIR}"

# Ensure default active_pool.map exists
if [ ! -f "${MAPS_DIR}/active_pool.map" ]; then
    cat <<EOF > "${MAPS_DIR}/active_pool.map"
mode version_aware
pool green
EOF
fi

# Ensure default canary.map exists
if [ ! -f "${MAPS_DIR}/canary.map" ]; then
    cat <<EOF > "${MAPS_DIR}/canary.map"
0:50 green
50:100 blue
EOF
fi

exec "$@"
