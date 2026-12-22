#!/usr/bin/env bash
set -euo pipefail

# ==============================================================================
# Logistic BGS - Frontend Deployment Script via Jump Server SFTP (expect)
# Target (via Jump Server SFTP):
#   - Staging:    ${PREFIX_JUMP:-/DEFAULT/04-BGS/id-siji-bgs}/mnt/webgate/dev
#   - Production: ${PREFIX_JUMP:-/DEFAULT/04-BGS/id-siji-bgs}/mnt/webgate/prod
# Usage:
#   JUMP_PASSWORD="PasswordJumpServerAnda" ./vue/scripts/deploy-expect.sh staging
#   PREFIX_JUMP="/DEFAULT/04-BGS/id-siji-bgs" ./vue/scripts/deploy-expect.sh production
# ==============================================================================

TARGET_ENV="${1:-staging}"

RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m'

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VUE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

if ! command -v expect >/dev/null 2>&1; then
    echo -e "${RED}Error: 'expect' is not installed. Install it first (e.g., brew install expect).${NC}"
    exit 1
fi

DEPLOY_USER="${DEPLOY_USER:-akbar.herlambang}"
DEPLOY_HOST="${DEPLOY_HOST:-10.228.2.26}"
DEPLOY_PORT="${DEPLOY_PORT:-2222}"
PREFIX_JUMP="${PREFIX_JUMP:-/DEFAULT/04-BGS/id-siji-bgs}"
PREFIX_JUMP="${PREFIX_JUMP%/}"

if [ "$TARGET_ENV" = "production" ] || [ "$TARGET_ENV" = "prod" ]; then
    TARGET_NAME="production"
    REMOTE_DIR="${REMOTE_PROD_DIR:-${PREFIX_JUMP}/mnt/webgate/prod}"
    SRC_DIR="$VUE_DIR/dist/production"
    if [ ! -d "$SRC_DIR" ] && [ -d "$VUE_DIR/dist" ]; then
        SRC_DIR="$VUE_DIR/dist"
    fi
elif [ "$TARGET_ENV" = "staging" ] || [ "$TARGET_ENV" = "dev" ]; then
    TARGET_NAME="staging"
    REMOTE_DIR="${REMOTE_STAGING_DIR:-${PREFIX_JUMP}/mnt/webgate/dev}"
    SRC_DIR="$VUE_DIR/dist/staging"
    if [ ! -d "$SRC_DIR" ] && [ -d "$VUE_DIR/dist" ]; then
        SRC_DIR="$VUE_DIR/dist"
    fi
else
    echo -e "${RED}Error: Unknown target environment '$TARGET_ENV'. Use 'staging' or 'production'.${NC}"
    exit 1
fi

echo -e "${BLUE}===================================================================${NC}"
echo -e "${BLUE}  Deploying Logistic BGS Vue (${TARGET_NAME}) via Expect SFTP${NC}"
echo -e "${BLUE}===================================================================${NC}"
echo -e "Source Directory : ${YELLOW}$SRC_DIR${NC}"
echo -e "Jump Server      : ${YELLOW}$DEPLOY_USER@$DEPLOY_HOST:$DEPLOY_PORT${NC}"
echo -e "Target Directory : ${YELLOW}$REMOTE_DIR${NC}"
echo -e "${BLUE}-------------------------------------------------------------------${NC}"

if [ ! -d "$SRC_DIR" ] || [ ! -f "$SRC_DIR/index.html" ]; then
    echo -e "${RED}Error: Build artifact not found in $SRC_DIR!${NC}"
    echo -e "Please run build first (e.g., npm run build:$TARGET_NAME)."
    exit 1
fi

if [ "${DRY_RUN:-false}" = "true" ] || [ "${DRY_RUN:-0}" = "1" ]; then
    echo -e "${YELLOW}[DRY-RUN MODE] Would SFTP upload $SRC_DIR/* -> $DEPLOY_USER@$DEPLOY_HOST:$DEPLOY_PORT:$REMOTE_DIR${NC}"
    exit 0
fi

JUMP_PASSWORD="${JUMP_PASSWORD:-${DEPLOY_PASSWORD:-}}"
if [ -z "$JUMP_PASSWORD" ]; then
    read -r -s -p "Jump Server Password for $DEPLOY_USER@$DEPLOY_HOST: " JUMP_PASSWORD
    echo ""
fi

export DEPLOY_USER DEPLOY_HOST DEPLOY_PORT REMOTE_DIR SRC_DIR JUMP_PASSWORD

expect <<'EOF'
set timeout -1
set user $env(DEPLOY_USER)
set host $env(DEPLOY_HOST)
set port $env(DEPLOY_PORT)
set remote_dir $env(REMOTE_DIR)
set src_dir $env(SRC_DIR)
set password $env(JUMP_PASSWORD)

spawn sftp -o StrictHostKeyChecking=no -P $port $user@$host

expect {
    -re "(?i)password:" {
        send "$password\r"
        exp_continue
    }
    "sftp>" {}
    timeout {
        puts stderr "Error: SFTP connection timed out."
        exit 1
    }
    eof {
        puts stderr "Error: SFTP connection closed unexpectedly."
        exit 1
    }
}

send -- "-mkdir $remote_dir\r"
expect "sftp>"

send -- "-mkdir $remote_dir/assets\r"
expect "sftp>"

send -- "cd $remote_dir\r"
expect "sftp>"

send -- "lcd $src_dir\r"
expect "sftp>"

send -- "put -r *\r"
expect "sftp>"

send -- "bye\r"
expect eof

catch wait result
set exit_status [lindex $result 3]
exit $exit_status
EOF

echo -e "${GREEN}===================================================================${NC}"
echo -e "${GREEN}  Deployment to $TARGET_NAME ($REMOTE_DIR) completed successfully!${NC}"
echo -e "${GREEN}===================================================================${NC}"
