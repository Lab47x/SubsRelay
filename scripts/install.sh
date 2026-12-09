#!/bin/sh
# Install AgenticID (agid) on macOS or Linux from the latest GitHub release.
#   curl -fsSL https://raw.githubusercontent.com/musabshahab/AgenticID/main/scripts/install.sh | sh
set -eu
REPO="musabshahab/AgenticID"
BIN_DIR="${AGID_BIN_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) echo "Unsupported OS: $os (use install.ps1 on Windows)"; exit 1;; esac
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64;; arm64|aarch64) arch=arm64;; *) echo "Unsupported CPU: $arch"; exit 1;; esac

url="https://github.com/$REPO/releases/latest/download/agid_${os}_${arch}.tar.gz"
sums="https://github.com/$REPO/releases/latest/download/checksums.txt"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading $url"
curl -fsSL "$url" -o "$tmp/agid.tar.gz"
if curl -fsSL "$sums" -o "$tmp/checksums.txt" 2>/dev/null; then
  want=$(grep "agid_${os}_${arch}.tar.gz" "$tmp/checksums.txt" | awk '{print $1}')
  if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp/agid.tar.gz" | awk '{print $1}'); else got=$(shasum -a 256 "$tmp/agid.tar.gz" | awk '{print $1}'); fi
  [ "$want" = "$got" ] || { echo "Checksum mismatch"; exit 1; }
fi
tar -xzf "$tmp/agid.tar.gz" -C "$tmp"
mkdir -p "$BIN_DIR"
install -m 0755 "$tmp/agid" "$BIN_DIR/agid"
echo "Installed $BIN_DIR/agid"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) echo "Add $BIN_DIR to your PATH, for example: echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.profile";; esac
echo "Run 'agid' to set up."
