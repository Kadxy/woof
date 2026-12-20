#!/usr/bin/env sh
set -eu

REPO="Kadxy/woof"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"
VERSION="${VERSION:-latest}"

OS=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$OS" in
  darwin|linux) ;;
  *) echo "Unsupported OS: $OS" >&2; exit 1 ;;
esac

ARCH=$(uname -m)
case "$ARCH" in
  x86_64|amd64) ARCH="amd64" ;;
  arm64|aarch64) ARCH="arm64" ;;
  *) echo "Unsupported arch: $ARCH" >&2; exit 1 ;;
esac

if [ "$VERSION" = "latest" ]; then
  URL="https://github.com/${REPO}/releases/latest/download/woof_${OS}_${ARCH}.tar.gz"
else
  URL="https://github.com/${REPO}/releases/download/${VERSION}/woof_${OS}_${ARCH}.tar.gz"
fi

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

curl -fsSL "$URL" | tar -xz -C "$TMP" woof
chmod +x "$TMP/woof"

if [ -w "$INSTALL_DIR" ]; then
  mv "$TMP/woof" "$INSTALL_DIR/woof"
else
  sudo mkdir -p "$INSTALL_DIR"
  sudo mv "$TMP/woof" "$INSTALL_DIR/woof"
fi

echo "Installed: $INSTALL_DIR/woof"
"$INSTALL_DIR/woof" version
