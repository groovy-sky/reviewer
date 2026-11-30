#!/usr/bin/env bash
set -euo pipefail

readonly HUGO_VERSION="0.171.0"
readonly HUGO_INSTALL_DIR="${1:-$PWD/.reviewer/hugo}"
readonly HUGO_BIN="$HUGO_INSTALL_DIR/hugo"

if [[ -x "$HUGO_BIN" ]] &&
  "$HUGO_BIN" version 2>/dev/null | grep -Fq "v${HUGO_VERSION}"; then
  printf '%s\n' "$HUGO_BIN"
  exit 0
fi

case "$(uname -s)-$(uname -m)" in
  Linux-x86_64)
    asset="hugo_${HUGO_VERSION}_linux-amd64.tar.gz"
    checksum="1529ee0f88812ade2f8b3dbea82f5947e39af2e95e1d68b2c184deb066180150"
    ;;
  Linux-aarch64 | Linux-arm64)
    asset="hugo_${HUGO_VERSION}_linux-arm64.tar.gz"
    checksum="73721007354eb6f56ea8945d48b7b9020c29f2a61436d24913dfd93cdd896741"
    ;;
  *)
    printf 'Unsupported platform: %s-%s\n' "$(uname -s)" "$(uname -m)" >&2
    exit 1
    ;;
esac

url="https://github.com/gohugoio/hugo/releases/download/v${HUGO_VERSION}/${asset}"
temporary="$(mktemp -d)"
trap 'rm -rf "$temporary"' EXIT
archive="$temporary/$asset"
curl --fail --location --silent --show-error "$url" -o "$archive"
printf '%s  %s\n' "$checksum" "$archive" | sha256sum --check
mkdir -p "$HUGO_INSTALL_DIR"
tar -xzf "$archive" -C "$HUGO_INSTALL_DIR" hugo
chmod 0755 "$HUGO_BIN"
printf '%s\n' "$HUGO_BIN"
