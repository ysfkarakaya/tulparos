#!/usr/bin/env bash
# TulparOS 1-Line Smart Installer for Linux (Ubuntu / Debian / RHEL / Rocky / Alma)
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash
#   curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo PROFILE=web PORT=8443 bash
set -euo pipefail

REPO="${TULPAR_REPO:-ysfkarakaya/tulparos}"
PROFILE="${PROFILE:-full}"
PORT="${PORT:-8443}"
ROOT_DIR="${ROOT_DIR:-/opt/tulparos}"
VERSION="${VERSION:-latest}"

RED='\033[0;31m'
GREEN='\033[0;32m'
CYAN='\033[0;36m'
YELLOW='\033[1;33m'
NC='\033[0m'

log()  { echo -e "${CYAN}[TulparOS]${NC} $*"; }
ok()   { echo -e "${GREEN}[  OK  ]${NC} $*"; }
warn() { echo -e "${YELLOW}[ WARN ]${NC} $*"; }
fail() { echo -e "${RED}[ERROR ]${NC} $*" >&2; exit 1; }

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  fail "Root privileges are required. Re-run with: sudo bash"
fi

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
[[ "$OS" == "linux" ]] || fail "This script is for Linux. On Windows, use scripts/install.ps1."

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64)   ARCH="amd64" ;;
  aarch64|arm64)  ARCH="arm64" ;;
  *)              fail "Unsupported CPU architecture: $ARCH_RAW" ;;
esac

ASSET_NAME="tulpar-linux-${ARCH}.tar.gz"

case "$PROFILE" in core|minimal|web|full) ;; *) fail "Unknown profile" ;; esac
if [[ "$ARCH" == "arm64" && ( "$PROFILE" == "web" || "$PROFILE" == "full" ) ]]; then
  command -v mariadbd >/dev/null || fail "ARM64 needs dedicated MariaDB binaries. Use PROFILE=minimal if unavailable."
  systemctl is-active --quiet mariadb && fail "Existing MariaDB is active. No changes made."
fi
log "Checking system prerequisites (${OS}/${ARCH})..."
if command -v apt-get >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq >/dev/null 2>&1 || true
  apt-get install -y -qq curl tar xz-utils ca-certificates libncurses6 >/dev/null 2>&1 || true
  # MariaDB binary requires libaio1t64 (Ubuntu 24.04+) or libaio1 (older Debian/Ubuntu)
  apt-get install -y -qq libaio1t64 >/dev/null 2>&1 || apt-get install -y -qq libaio1 >/dev/null 2>&1 || true
  # Install php-cgi + standard extensions so Caddy FastCGI serves WordPress, phpMyAdmin & Roundcube with full HTTP/POST/Cookie SAPI
  apt-get install -y -qq php-cgi php-mysql php-mbstring php-xml php-curl php-zip php-gd php-intl >/dev/null 2>&1 || true
elif command -v dnf >/dev/null 2>&1; then
  dnf install -y -q curl tar xz ca-certificates libaio ncurses-compat-libs php-cli php-mysqlnd php-mbstring php-xml php-gd php-intl php-zip >/dev/null 2>&1 || true
elif command -v yum >/dev/null 2>&1; then
  yum install -y -q curl tar xz ca-certificates libaio php-cli php-mysqlnd php-mbstring php-xml >/dev/null 2>&1 || true
fi

for bin in curl tar sha256sum; do
  command -v "$bin" >/dev/null 2>&1 || fail "Missing required tool: $bin"
done

if [[ "$VERSION" == "latest" ]]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d /tmp/tulparos-install.XXXXXX)"
cleanup() { rm -rf "$TMP_DIR"; }
trap cleanup EXIT

log "Downloading ${ASSET_NAME} and SHA256SUMS.txt..."
curl -fSL "${BASE_URL}/${ASSET_NAME}" -o "${TMP_DIR}/${ASSET_NAME}"
curl -fSL "${BASE_URL}/SHA256SUMS.txt" -o "${TMP_DIR}/SHA256SUMS.txt"

log "Verifying SHA-256 cryptographic checksum..."
EXPECTED_SHA="$(awk -v f="$ASSET_NAME" '{gsub(/^[*]|^\.\//, "", $2); if ($2 == f) {print tolower($1); exit}}' "${TMP_DIR}/SHA256SUMS.txt")"
[[ -n "$EXPECTED_SHA" ]] || fail "Could not find ${ASSET_NAME} inside SHA256SUMS.txt"
ACTUAL_SHA="$(sha256sum "${TMP_DIR}/${ASSET_NAME}" | awk '{print tolower($1)}')"
if [[ "$EXPECTED_SHA" != "$ACTUAL_SHA" ]]; then
  fail "SHA-256 mismatch! expected=${EXPECTED_SHA} actual=${ACTUAL_SHA}"
fi
ok "SHA-256 verified: ${ACTUAL_SHA}"

tar -xzf "${TMP_DIR}/${ASSET_NAME}" -C "${TMP_DIR}"
TULPAR_BIN="$(find "${TMP_DIR}" -maxdepth 2 -type f -name tulpar | head -n 1)"
[[ -x "$TULPAR_BIN" ]] || chmod +x "$TULPAR_BIN"

log "Installing TulparOS (profile=${PROFILE}, port=${PORT}, root=${ROOT_DIR})..."
"${TULPAR_BIN}" install --profile "${PROFILE}" --port "${PORT}" --root "${ROOT_DIR}"

SERVER_IP=127.0.0.1

echo ""
echo "=================================================================="
ok "TulparOS installation completed!"
echo "  Panel URL   : http://${SERVER_IP}:${PORT}"
echo "  Webmail URL : http://${SERVER_IP}:${PORT}/webmail"
echo "  Profile     : ${PROFILE}"
echo "  Install Dir : ${ROOT_DIR}"
echo ""
echo "  Next Steps:"
echo "    1. Use an SSH tunnel (ssh -L $PORT:127.0.0.1:$PORT user@server). Open the local Panel URL and paste the one-time Setup Token printed above"
echo "       (or read it anytime before first login via: cat ${ROOT_DIR}/data/setup.token)."
echo "    2. Set your Panel HTTPS Domain (e.g. panel.yourdomain.com) in TulparOS -> About."
echo "    3. Update anytime : ${ROOT_DIR}/bin/tulpar update --latest"
echo "    4. Zero-Trace uninstall : ${ROOT_DIR}/bin/tulpar uninstall --yes"
echo "=================================================================="
