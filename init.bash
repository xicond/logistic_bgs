#!/usr/bin/env bash
set -eo pipefail

# ==============================================================================
# Logistic BGS - Initial Setup Script (init.bash)
# ==============================================================================
# - Copies ./gin/.env.example to ./gin/.env
# - Copies ./vue/.env.example to ./vue/.env
# - Generates RSA 2048-bit key pairs in ./gin/certs for JWT authentication:
#     * Windows: uses ./gin/bin/generate_cert.exe
#     * Non-Windows (Linux/macOS): uses openssl
# ==============================================================================

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
GIN_DIR="${SCRIPT_DIR}/gin"
VUE_DIR="${SCRIPT_DIR}/vue"
CERTS_DIR="${GIN_DIR}/certs"

FORCE=false
for arg in "$@"; do
    case "${arg}" in
        -f|--force)
            FORCE=true
            ;;
        -h|--help)
            echo "Usage: $0 [-f|--force]"
            echo "  -f, --force   Overwrite existing .env files and regenerate RSA certs"
            exit 0
            ;;
    esac
done

# Color styling for terminals
GREEN=$'\033[0;32m'
YELLOW=$'\033[1;33m'
BLUE=$'\033[0;34m'
RED=$'\033[0;31m'
NC=$'\033[0m'

echo "${BLUE}==> [Logistic BGS] Initializing project environment...${NC}"

# 1. Setup gin/.env
echo ""
echo "${BLUE}--> Step 1/3: Checking gin environment config...${NC}"
if [[ -f "${GIN_DIR}/.env" && "${FORCE}" != "true" ]]; then
    echo "    ${YELLOW}[SKIP]${NC} ${GIN_DIR}/.env already exists (use --force to overwrite)"
else
    if [[ -f "${GIN_DIR}/.env.example" ]]; then
        cp "${GIN_DIR}/.env.example" "${GIN_DIR}/.env"
        echo "    ${GREEN}[OK]${NC} Copied gin/.env.example -> gin/.env"
    else
        echo "    ${RED}[ERROR]${NC} gin/.env.example not found!" >&2
        exit 1
    fi
fi

# 2. Setup vue/.env
echo ""
echo "${BLUE}--> Step 2/3: Checking vue environment config...${NC}"
if [[ -f "${VUE_DIR}/.env" && "${FORCE}" != "true" ]]; then
    echo "    ${YELLOW}[SKIP]${NC} ${VUE_DIR}/.env already exists (use --force to overwrite)"
else
    if [[ -f "${VUE_DIR}/.env.example" ]]; then
        cp "${VUE_DIR}/.env.example" "${VUE_DIR}/.env"
        echo "    ${GREEN}[OK]${NC} Copied vue/.env.example -> vue/.env"
    else
        echo "    ${RED}[ERROR]${NC} vue/.env.example not found!" >&2
        exit 1
    fi
fi

# 3. Setup gin/certs
echo ""
echo "${BLUE}--> Step 3/3: Checking RSA JWT certificates in gin/certs...${NC}"
mkdir -p "${CERTS_DIR}"

IS_WINDOWS=false
case "$(uname -s 2>/dev/null)" in
    CYGWIN*|MINGW*|MSYS*) IS_WINDOWS=true ;;
esac
if [[ "${OS:-}" == "Windows_NT" ]]; then
    IS_WINDOWS=true
fi

if [[ "${IS_WINDOWS}" == "true" ]]; then
    echo "    Detected Windows environment. Using Go cert generator (./gin/bin/generate_cert.exe)..."
    WIN_BIN="${GIN_DIR}/bin/generate_cert.exe"
    if [[ ! -f "${WIN_BIN}" ]]; then
        echo "    ${YELLOW}[INFO]${NC} ${WIN_BIN} not found, attempting build..."
        if command -v go &>/dev/null; then
            mkdir -p "${GIN_DIR}/bin"
            (cd "${GIN_DIR}" && CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags nomsgpack -trimpath -ldflags="-s -w" -o bin/generate_cert.exe ./apps/generate_cert)
            echo "    ${GREEN}[OK]${NC} Built ${WIN_BIN}"
        elif command -v docker &>/dev/null; then
            echo "    Compiling via Docker Compose (compile_cert_generator)..."
            (cd "${SCRIPT_DIR}" && docker compose run --rm compile_cert_generator)
        else
            echo "    ${RED}[ERROR]${NC} ${WIN_BIN} not found and neither 'go' nor 'docker' is available to compile it." >&2
            echo "    Please run 'docker compose run --rm compile_cert_generator' first." >&2
            exit 1
        fi
    fi

    GEN_FLAGS=("-dir" "${CERTS_DIR}")
    if [[ "${FORCE}" == "true" ]]; then
        GEN_FLAGS+=("-force")
    fi
    "${WIN_BIN}" "${GEN_FLAGS[@]}"
else
    # Non-Windows (macOS, Linux, etc.): use openssl
    if ! command -v openssl &>/dev/null; then
        echo "    ${RED}[ERROR]${NC} 'openssl' command is required but not installed." >&2
        exit 1
    fi

    GEN_ACCESS=false
    GEN_REFRESH=false

    if [[ "${FORCE}" == "true" || ! -f "${CERTS_DIR}/jwt_access_private.pem" || ! -f "${CERTS_DIR}/jwt_access_public.pem" ]]; then
        GEN_ACCESS=true
    fi

    if [[ "${FORCE}" == "true" || ! -f "${CERTS_DIR}/jwt_refresh_private.pem" || ! -f "${CERTS_DIR}/jwt_refresh_public.pem" ]]; then
        GEN_REFRESH=true
    fi

    if [[ "${GEN_ACCESS}" == "true" ]]; then
        echo "    Generating Access Token RSA keys via openssl (2048-bit)..."
        openssl genrsa -out "${CERTS_DIR}/jwt_access_private.pem" 2048 2>/dev/null
        openssl rsa -in "${CERTS_DIR}/jwt_access_private.pem" -pubout -out "${CERTS_DIR}/jwt_access_public.pem" 2>/dev/null
        chmod 600 "${CERTS_DIR}/jwt_access_private.pem"
        chmod 644 "${CERTS_DIR}/jwt_access_public.pem"
        echo "    ${GREEN}[OK]${NC} Created gin/certs/jwt_access_private.pem & jwt_access_public.pem"
    else
        echo "    ${YELLOW}[SKIP]${NC} Access Token RSA keys already exist (use --force to regenerate)"
    fi

    if [[ "${GEN_REFRESH}" == "true" ]]; then
        echo "    Generating Refresh Token RSA keys via openssl (2048-bit)..."
        openssl genrsa -out "${CERTS_DIR}/jwt_refresh_private.pem" 2048 2>/dev/null
        openssl rsa -in "${CERTS_DIR}/jwt_refresh_private.pem" -pubout -out "${CERTS_DIR}/jwt_refresh_public.pem" 2>/dev/null
        chmod 600 "${CERTS_DIR}/jwt_refresh_private.pem"
        chmod 644 "${CERTS_DIR}/jwt_refresh_public.pem"
        echo "    ${GREEN}[OK]${NC} Created gin/certs/jwt_refresh_private.pem & jwt_refresh_public.pem"
    else
        echo "    ${YELLOW}[SKIP]${NC} Refresh Token RSA keys already exist (use --force to regenerate)"
    fi
fi

echo ""
echo "${GREEN}==> Initialization completed successfully!${NC}"
echo "You can now run: ${BLUE}docker compose up -d --build${NC}"
