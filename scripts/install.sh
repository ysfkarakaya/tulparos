#!/usr/bin/env bash
# TulparOS 1-Click Installer for Ubuntu / Debian Linux (Zero-Trace Manifest Managed)
# Usage: curl -fsSL https://raw.githubusercontent.com/ysfkarakaya/tulparos/main/scripts/install.sh | sudo bash

set -euo pipefail

VERSION="${TULPAR_VERSION:-latest}"
REPO="${TULPAR_REPO:-ysfkarakaya/tulparos}"
ROOT_DIR="${TULPAR_ROOT:-/opt/tulparos}"
PORT="${TULPAR_PORT:-8443}"

if [[ "${EUID:-$(id -u)}" -ne 0 ]]; then
  echo "Error: Please run as root (e.g. sudo bash)." >&2
  exit 1
fi

ARCH_RAW="$(uname -m)"
case "$ARCH_RAW" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH_RAW" >&2
    exit 1
    ;;
esac

ASSET_NAME="tulpar-linux-${ARCH}.tar.gz"
CHECKSUMS_NAME="SHA256SUMS.txt"

if [[ "$VERSION" == "latest" ]]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "==> Downloading ${ASSET_NAME}..."
curl -fsSL "${BASE_URL}/${ASSET_NAME}" -o "${TMP_DIR}/${ASSET_NAME}"
echo "==> Downloading SHA-256 checksums (${CHECKSUMS_NAME})..."
curl -fsSL "${BASE_URL}/${CHECKSUMS_NAME}" -o "${TMP_DIR}/${CHECKSUMS_NAME}"

EXPECTED_HASH="$(grep " ${ASSET_NAME}\$" "${TMP_DIR}/${CHECKSUMS_NAME}" | awk '{print $1}' | head -n 1)"
if [[ -z "$EXPECTED_HASH" ]]; then
  echo "Error: SHA-256 entry for ${ASSET_NAME} not found in ${CHECKSUMS_NAME}." >&2
  exit 1
fi

ACTUAL_HASH="$(sha256sum "${TMP_DIR}/${ASSET_NAME}" | awk '{print $1}')"
if [[ "$ACTUAL_HASH" != "$EXPECTED_HASH" ]]; then
  echo "SHA-256 verification FAILED! Expected ${EXPECTED_HASH}, got ${ACTUAL_HASH}" >&2
  exit 1
fi
echo "==> SHA-256 verified: ${ACTUAL_HASH}"

tar -xzf "${TMP_DIR}/${ASSET_NAME}" -C "${TMP_DIR}"
BIN_PATH="${TMP_DIR}/tulpar"
if [[ ! -f "${BIN_PATH}" ]]; then
  echo "Error: extracted archive did not contain tulpar binary." >&2
  exit 1
fi
chmod +x "${BIN_PATH}"
"${BIN_PATH}" doctor
"${BIN_PATH}" install --root "${ROOT_DIR}" --port "${PORT}"
