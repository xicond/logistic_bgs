#!/usr/bin/env bash
set -e

# ==============================================================================
# Logistic BGS - Frontend Deployment Script (SCP / SFTP / Rsync)
# Target:
#   - Staging:    /mnt/webgate/dev
#   - Production: /mnt/webgate/prod
# ==============================================================================

TARGET_ENV="${1:-staging}"

# Colors for terminal output
RED='\033[0;31m'
GREEN='\033[0;32m'
BLUE='\033[0;34m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Determine root vue directory (parent of scripts/)
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
VUE_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

# Target configuration
DEPLOY_USER="${DEPLOY_USER:-akbar.herlambang}"
DEPLOY_PORT="${DEPLOY_PORT:-22}"
DEPLOY_METHOD="${DEPLOY_METHOD:-scp}" # scp (default) | sftp | rsync

if [ "$TARGET_ENV" = "production" ] || [ "$TARGET_ENV" = "prod" ]; then
    TARGET_NAME="production"
    DEPLOY_HOST="${DEPLOY_PROD_HOST:-${DEPLOY_HOST:-10.228.73.54}}"
    REMOTE_DIR="${REMOTE_PROD_DIR:-/mnt/webgate/prod}"
    SRC_DIR="$VUE_DIR/dist/production"
    # Fallback to $VUE_DIR/dist if dist/production doesn't exist
    if [ ! -d "$SRC_DIR" ] && [ -d "$VUE_DIR/dist" ]; then
        SRC_DIR="$VUE_DIR/dist"
    fi
elif [ "$TARGET_ENV" = "staging" ] || [ "$TARGET_ENV" = "dev" ]; then
    TARGET_NAME="staging"
    DEPLOY_HOST="${DEPLOY_STAGING_HOST:-${DEPLOY_HOST:-10.228.73.54}}"
    REMOTE_DIR="${REMOTE_STAGING_DIR:-/mnt/webgate/dev}"
    SRC_DIR="$VUE_DIR/dist/staging"
    # Fallback to $VUE_DIR/dist if dist/staging doesn't exist
    if [ ! -d "$SRC_DIR" ] && [ -d "$VUE_DIR/dist" ]; then
        SRC_DIR="$VUE_DIR/dist"
    fi
else
    echo -e "${RED}Error: Unknown target environment '$TARGET_ENV'. Use 'staging' or 'production'.${NC}"
    exit 1
fi

echo -e "${BLUE}===================================================================${NC}"
echo -e "${BLUE}  Deploying Logistic BGS Vue (${TARGET_NAME})${NC}"
echo -e "${BLUE}===================================================================${NC}"
echo -e "Source Directory : ${YELLOW}$SRC_DIR${NC}"
echo -e "Remote Server    : ${YELLOW}$DEPLOY_USER@$DEPLOY_HOST:$DEPLOY_PORT${NC}"
echo -e "Target Directory : ${YELLOW}$REMOTE_DIR${NC}"
echo -e "Transfer Method  : ${YELLOW}$DEPLOY_METHOD${NC}"
echo -e "${BLUE}-------------------------------------------------------------------${NC}"

# Check if build output exists
if [ ! -d "$SRC_DIR" ] || [ ! -f "$SRC_DIR/index.html" ]; then
    echo -e "${RED}Error: Build artifact not found in $SRC_DIR!${NC}"
    echo -e "Please run build first (e.g., npm run build:$TARGET_NAME)."
    exit 1
fi

SSH_COMMON_OPTS="-o StrictHostKeyChecking=accept-new"
if [ -n "$DEPLOY_KEY" ]; then
    SSH_COMMON_OPTS="$SSH_COMMON_OPTS -i $DEPLOY_KEY"
fi

# Note: ssh uses -p for port, while scp and sftp use -P (capital P)
SSH_OPTS="-p $DEPLOY_PORT $SSH_COMMON_OPTS"
SCP_OPTS="-P $DEPLOY_PORT $SSH_COMMON_OPTS"
SFTP_OPTS="-P $DEPLOY_PORT $SSH_COMMON_OPTS"

# ==============================================================================
# SYNC STRATEGY FOR ASSETS & HASH RETENTION:
# 1. Do NOT delete old files in assets/ immediately.
#    Keeping old hashed chunks (e.g. assets/*.js, assets/*.css) prevents 404
#    ChunkLoadErrors for users who currently have active browser sessions.
# 2. Entry points (index.html, sw.js, manifest.webmanifest) will be updated
#    in-place, so newly loaded sessions immediately use the latest build.
# 3. Optional: Cleanup old chunks older than N days (default 7 days) if
#    CLEANUP_OLD_ASSETS=true.
# ==============================================================================

# Check if DRY_RUN mode is active
if [ "$DRY_RUN" = "true" ] || [ "$DRY_RUN" = "1" ]; then
    echo -e "${YELLOW}[DRY-RUN MODE] No remote files will be modified.${NC}"
fi

do_scp() {
    echo -e "${BLUE}Uploading files via SCP (preserving existing asset hashes)...${NC}"
    if [ "$DRY_RUN" != "true" ] && [ "$DRY_RUN" != "1" ]; then
        ssh $SSH_OPTS "$DEPLOY_USER@$DEPLOY_HOST" "mkdir -p $REMOTE_DIR/assets" 2>/dev/null || true
    fi
    CMD="scp $SCP_OPTS -r \"$SRC_DIR\"/* \"$DEPLOY_USER@$DEPLOY_HOST:$REMOTE_DIR/\""
    echo -e "Command: ${YELLOW}$CMD${NC}"
    if [ "$DRY_RUN" != "true" ] && [ "$DRY_RUN" != "1" ]; then
        scp $SCP_OPTS -r "$SRC_DIR"/* "$DEPLOY_USER@$DEPLOY_HOST:$REMOTE_DIR/"
    fi
}

do_sftp() {
    echo -e "${BLUE}Uploading files via SFTP batch mode...${NC}"
    if [ "$DRY_RUN" != "true" ] && [ "$DRY_RUN" != "1" ]; then
        ssh $SSH_OPTS "$DEPLOY_USER@$DEPLOY_HOST" "mkdir -p $REMOTE_DIR/assets" 2>/dev/null || true
        sftp $SFTP_OPTS "$DEPLOY_USER@$DEPLOY_HOST" <<EOF
cd $REMOTE_DIR
put -r $SRC_DIR/*
bye
EOF
    else
        echo -e "Command: ${YELLOW}sftp $SFTP_OPTS $DEPLOY_USER@$DEPLOY_HOST (put -r $SRC_DIR/* -> $REMOTE_DIR)${NC}"
    fi
}

if [ "$DEPLOY_METHOD" = "rsync" ]; then
    echo -e "${BLUE}Uploading files via Rsync (without --delete to preserve old asset hashes)...${NC}"
    RSYNC_FLAGS="-avz"
    if [ "$DRY_RUN" = "true" ] || [ "$DRY_RUN" = "1" ]; then
        RSYNC_FLAGS="-avzn"
    fi
    set +e
    rsync $RSYNC_FLAGS --exclude='.DS_Store' -e "ssh $SSH_OPTS" "$SRC_DIR/" "$DEPLOY_USER@$DEPLOY_HOST:$REMOTE_DIR/"
    RSYNC_EXIT=$?
    set -e
    if [ $RSYNC_EXIT -ne 0 ]; then
        echo -e "${YELLOW}Warning: rsync failed (exit code $RSYNC_EXIT). Remote host may not have rsync installed.${NC}"
        echo -e "${YELLOW}Falling back to SCP...${NC}"
        do_scp
    fi
elif [ "$DEPLOY_METHOD" = "sftp" ]; then
    do_sftp
else
    # Default to SCP (pure SSH file copy, no rsync binary needed on remote)
    do_scp
fi

# Retention policy: Prune assets older than 7 days if requested
if [ "$CLEANUP_OLD_ASSETS" = "true" ]; then
    RETENTION_DAYS="${RETENTION_DAYS:-7}"
    echo -e "${YELLOW}Pruning obsolete asset chunks older than $RETENTION_DAYS days on remote server...${NC}"
    PRUNE_CMD="ssh $SSH_OPTS $DEPLOY_USER@$DEPLOY_HOST \"find $REMOTE_DIR/assets -type f -mtime +$RETENTION_DAYS -delete 2>/dev/null || true\""
    if [ "$DRY_RUN" != "true" ] && [ "$DRY_RUN" != "1" ]; then
        ssh $SSH_OPTS "$DEPLOY_USER@$DEPLOY_HOST" "find $REMOTE_DIR/assets -type f -mtime +$RETENTION_DAYS -delete 2>/dev/null || true"
    else
        echo -e "Command: ${YELLOW}$PRUNE_CMD${NC}"
    fi
fi

echo -e "${GREEN}===================================================================${NC}"
echo -e "${GREEN}  Deployment to $TARGET_NAME ($REMOTE_DIR) completed successfully!${NC}"
echo -e "${GREEN}===================================================================${NC}"
