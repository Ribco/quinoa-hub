#!/usr/bin/env bash
set -euo pipefail

REPO="Ribco/quinoa-hub"
BRANCH="main"

echo ""
echo "  Quinoa Hub Installer"
echo "  Universal Software Ecosystem"
echo ""

command -v curl >/dev/null || { echo "[ERROR] curl is required."; exit 1; }
command -v go >/dev/null || { echo "[ERROR] Install Go first."; exit 1; }

case "$(uname -s)" in
    Linux|Darwin) ;;
    *) echo "[ERROR] Unsupported operating system."; exit 1 ;;
esac

case "$(uname -m)" in
    x86_64|amd64) ;;
    aarch64|arm64) ;;
    *) echo "[ERROR] Unsupported CPU architecture."; exit 1 ;;
esac

if [ -n "${PREFIX:-}" ] && [ -d "$PREFIX/bin" ]; then
    INSTALL_DIR="$PREFIX/bin"
else
    INSTALL_DIR="$HOME/.local/bin"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "[1/3] Downloading source..."

curl -fLsS \
    "https://github.com/$REPO/archive/refs/heads/$BRANCH.tar.gz" \
    -o "$TMP_DIR/source.tar.gz"

mkdir -p "$TMP_DIR/source"
tar -xzf "$TMP_DIR/source.tar.gz" -C "$TMP_DIR/source"

MAIN_FILE="$(find "$TMP_DIR/source" -type f -path '*/cmd/qhub/main.go' -print -quit)"

if [ -z "$MAIN_FILE" ]; then
    echo "[ERROR] Could not find cmd/qhub/main.go in the GitHub repository."
    echo "Downloaded files:"
    find "$TMP_DIR/source" -maxdepth 4 -type f | head -40
    exit 1
fi

PROJECT_DIR="$(dirname "$(dirname "$(dirname "$MAIN_FILE")")")"

if [ ! -f "$PROJECT_DIR/go.mod" ]; then
    echo "[ERROR] go.mod was not found in $PROJECT_DIR"
    exit 1
fi

echo "[2/3] Building Quinoa Hub..."
cd "$PROJECT_DIR"
go build -trimpath -ldflags="-s -w" -o "$TMP_DIR/qhub" ./cmd/qhub

echo "[3/3] Installing..."
mkdir -p "$INSTALL_DIR"
install -m 755 "$TMP_DIR/qhub" "$INSTALL_DIR/qhub"

echo ""
echo "[SUCCESS] Quinoa Hub installed!"
echo "Location: $INSTALL_DIR/qhub"
"$INSTALL_DIR/qhub" version

case ":$PATH:" in
    *":$INSTALL_DIR:"*) ;;
    *) echo "Add $INSTALL_DIR to your PATH to run qhub from anywhere." ;;
esac

echo ""
echo "Run: qhub help"
