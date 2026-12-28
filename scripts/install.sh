#!/usr/bin/env bash
# TulparOS 1-Line Smart Installer for Linux (Ubuntu / Debian / RHEL / Rocky / Alma)
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash
#   curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo PROFILE=web PORT=8443 bash
set -euo pipefail

REPO="${TULPAR_REPO:-ysfkarakaya/tulparos}"
PROFILE="${PROFILE:-full}"
PORT="${PORT:-8443}"
HOST="${HOST:-127.0.0.1}"
EXPOSE_PANEL="${EXPOSE_PANEL:-0}"
TLS="${TLS:-0}"
OPEN_PORTS="${OPEN_PORTS:-}"
NO_FIREWALL="${NO_FIREWALL:-0}"
ROOT_DIR="${ROOT_DIR:-/opt/tulparos}"
VERSION="${VERSION:-latest}"
NON_INTERACTIVE="${TULPAR_NON_INTERACTIVE:-0}"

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

ask_tty() {
  local prompt="$1" default="$2" ans=""
  read -r -p "${prompt} [${default}]: " ans </dev/tty || true
  if [[ -z "${ans// }" ]]; then
    printf '%s' "$default"
  else
    printf '%s' "$ans"
  fi
}

if [[ "$NON_INTERACTIVE" != "1" && -z "${CI:-}" ]] && ( : </dev/tty ) 2>/dev/null; then
  echo ""
  echo "=== TulparOS Ilk Kurulum Sihirbazi / Setup Wizard ==="
  echo "  1) Tek Tikla Onerilen Kurulum (full profil, 127.0.0.1:${PORT} + SSH tuneli)"
  echo "  2) Ozellestirilebilir Kurulum (dizin, profil, port, dis erisim, HTTPS/TLS, firewall)"
  WIZ_MODE="$(ask_tty "Kurulum modu (1 veya 2)" "1")"
  if [[ "${WIZ_MODE,,}" != "1" && "${WIZ_MODE,,}" != "fast" && "${WIZ_MODE,,}" != "hizli" ]]; then
    ROOT_IN="$(ask_tty "Kurulum dizini" "$ROOT_DIR")"
    [[ -n "${ROOT_IN// }" ]] && ROOT_DIR="$ROOT_IN"

    echo "  1) core     — Sadece TulparOS paneli"
    echo "  2) minimal  — Panel + Caddy Web + PHP"
    echo "  3) web      — Minimal + MariaDB + phpMyAdmin + Restic"
    echo "  4) full     — Tam Yigin (+ Webmail, Stalwart Mail, SFTPGo, CoreDNS)"
    P_SEL="$(ask_tty "Kurulum profili (core/minimal/web/full)" "$PROFILE")"
    case "${P_SEL,,}" in
      1|core) PROFILE="core" ;;
      2|minimal) PROFILE="minimal" ;;
      3|web) PROFILE="web" ;;
      4|full) PROFILE="full" ;;
    esac

    while true; do
      PORT_IN="$(ask_tty "Panel portu (1-65535)" "$PORT")"
      if [[ "$PORT_IN" =~ ^[0-9]+$ ]] && (( PORT_IN >= 1 && PORT_IN <= 65535 )); then
        PORT="$PORT_IN"
        break
      fi
      warn "Gecersiz port: ${PORT_IN}"
    done

    EXP_DEF="n"
    if [[ "$EXPOSE_PANEL" == "1" || "$HOST" == "0.0.0.0" ]]; then
      EXP_DEF="y"
    fi
    echo "Panel Erisim Modu:"
    echo "  - Hayir (n): Sadece 127.0.0.1 dinler (SSH tuneli ile guvenli — Onerilen)"
    echo "  - Evet  (y): 0.0.0.0 dinler ve panel portu Firewall'da acilir (dogrudan IP erisimi)"
    EXP_IN="$(ask_tty "Panel portu dis erisime ve Firewall'a acilsin mi? (y/n)" "$EXP_DEF")"
    case "${EXP_IN,,}" in
      y|yes|e|evet|1)
        EXPOSE_PANEL=1; HOST="0.0.0.0"
        TLS_IN="$(ask_tty "Dis erisimde otomatik HTTPS/TLS (--tls) aktif edilsin mi? (Y/n)" "y")"
        case "${TLS_IN,,}" in
          n|no|h|hayir|0) TLS=0 ;;
          *) TLS=1 ;;
        esac
        ;;
      *) EXPOSE_PANEL=0; [[ "$HOST" == "0.0.0.0" ]] && HOST="127.0.0.1" ;;
    esac

    FW_DEF="y"
    [[ "$NO_FIREWALL" == "1" ]] && FW_DEF="n"
    FW_IN="$(ask_tty "Web (80/443), Mail, SFTP ve DNS portlari Firewall'da otomatik acilsin mi? (y/n)" "$FW_DEF")"
    case "${FW_IN,,}" in
      n|no|h|hayir|0) NO_FIREWALL=1 ;;
      *) NO_FIREWALL=0 ;;
    esac

    if [[ "$NO_FIREWALL" == "0" ]]; then
      OPEN_PORTS="$(ask_tty "Ekstra acilacak ozel TCP portlari (orn: 22,3306 — bos = yok)" "$OPEN_PORTS")"
    fi
  else
    ok "Tek tikla guvenli varsayilan kurulum secildi (${PROFILE}, 127.0.0.1:${PORT})."
  fi
  echo ""
fi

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

INSTALL_ARGS=(--profile "${PROFILE}" --port "${PORT}" --host "${HOST}" --root "${ROOT_DIR}")
if [[ "${EXPOSE_PANEL}" == "1" || "${HOST}" == "0.0.0.0" ]]; then
  INSTALL_ARGS+=(--expose-panel)
fi
if [[ "${TLS}" == "1" ]]; then
  INSTALL_ARGS+=(--tls)
fi
if [[ "${NO_FIREWALL}" == "1" ]]; then
  INSTALL_ARGS+=(--no-firewall)
elif [[ -n "${OPEN_PORTS// }" ]]; then
  INSTALL_ARGS+=(--open-ports "${OPEN_PORTS// /}")
fi

log "Installing TulparOS (profile=${PROFILE}, host=${HOST}, port=${PORT}, tls=${TLS}, root=${ROOT_DIR})..."
"${TULPAR_BIN}" install "${INSTALL_ARGS[@]}"

LOCAL_IP="$(hostname -I 2>/dev/null | awk '{print $1}' || echo 'SERVER_IP')"
[[ -n "${LOCAL_IP:-}" ]] || LOCAL_IP="SERVER_IP"
if [[ "${EXPOSE_PANEL}" == "1" || "${HOST}" == "0.0.0.0" ]]; then
  DISPLAY_HOST="${LOCAL_IP}"
else
  DISPLAY_HOST="127.0.0.1"
fi
SCHEME="http"
[[ "${TLS}" == "1" ]] && SCHEME="https"

echo ""
echo "=================================================================="
ok "TulparOS installation completed!"
echo "  Panel URL   : ${SCHEME}://${DISPLAY_HOST}:${PORT}"
echo "  Webmail URL : ${SCHEME}://${DISPLAY_HOST}:${PORT}/webmail"
echo "  Bind Host   : ${HOST}"
echo "  Profile     : ${PROFILE}"
echo "  Install Dir : ${ROOT_DIR}"
echo ""
echo "  Next Steps:"
if [[ "${EXPOSE_PANEL}" == "1" || "${HOST}" == "0.0.0.0" ]]; then
  echo "    1. Open the Panel URL above and paste the one-time Setup Token printed above"
  echo "       (or read it anytime before first login via: cat ${ROOT_DIR}/data/setup.token)."
  echo "    2. Recommended: Configure your Panel HTTPS Domain & Stealth Path in TulparOS -> Security / About."
else
  echo "    1. Use an SSH tunnel (ssh -N -L ${PORT}:127.0.0.1:${PORT} user@${LOCAL_IP}). Open ${SCHEME}://127.0.0.1:${PORT} and paste the one-time Setup Token printed above"
  echo "       (or read it anytime before first login via: cat ${ROOT_DIR}/data/setup.token)."
  echo "    2. Set your Panel HTTPS Domain (e.g. panel.yourdomain.com) in TulparOS -> About."
fi
echo "    3. Update anytime       : ${ROOT_DIR}/bin/tulpar update --latest --restart"
echo "    4. Zero-Trace uninstall : ${ROOT_DIR}/bin/tulpar uninstall --yes"
echo "=================================================================="
