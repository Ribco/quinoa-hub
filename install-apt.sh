#!/usr/bin/env bash
set -euo pipefail

REPO="https://ribco.github.io/quinoa-hub"
KEY_URL="https://raw.githubusercontent.com/Ribco/quinoa-hub/main/quinoa-archive-keyring.gpg"

if [ "$EUID" -ne 0 ]; then
    echo "Run with sudo."
    exit 1
fi

if [ ! -f /etc/os-release ]; then
    echo "Unsupported Linux distribution."
    exit 1
fi

. /etc/os-release

case "$ID" in
    ubuntu|debian|linuxmint|pop)
        ;;
    *)
        echo "Ubuntu or Debian-based Linux is required."
        exit 1
        ;;
esac

ARCH="$(dpkg --print-architecture)"

case "$ARCH" in
    amd64|arm64) ;;
    *)
        echo "Unsupported architecture: $ARCH"
        exit 1
        ;;
esac

command -v curl >/dev/null || {
    echo "curl is required."
    exit 1
}

echo "[1/3] Installing repository signing key..."

install -d -m 755 /usr/share/keyrings

curl -fsSL "$KEY_URL" \
    -o /usr/share/keyrings/quinoa-archive-keyring.gpg

chmod 644 /usr/share/keyrings/quinoa-archive-keyring.gpg

echo "[2/3] Configuring APT..."

echo "deb [arch=$ARCH signed-by=/usr/share/keyrings/quinoa-archive-keyring.gpg] $REPO stable main" \
    > /etc/apt/sources.list.d/quinoa.list

echo "[3/3] Updating package indexes..."

apt-get update

echo ""
echo "Quinoa Hub APT repository configured!"
echo "Install with: apt install quinoa"
