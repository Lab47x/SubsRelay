#!/bin/sh
# Install AgenticID (agid) on macOS or Linux from the latest GitHub release.
#   curl -fsSL https://raw.githubusercontent.com/Lab47x/AgenticID/main/scripts/install.sh | sh
set -eu
REPO="Lab47x/AgenticID"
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
curl -fsSL "$sums" -o "$tmp/checksums.txt" || { echo "Could not download checksums.txt; not installing an unverified file"; exit 1; }
want=$(awk -v f="agid_${os}_${arch}.tar.gz" '$2 == f {print $1}' "$tmp/checksums.txt")
[ -n "$want" ] || { echo "checksums.txt has no entry for agid_${os}_${arch}.tar.gz"; exit 1; }
if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp/agid.tar.gz" | awk '{print $1}'); else got=$(shasum -a 256 "$tmp/agid.tar.gz" | awk '{print $1}'); fi
[ "$want" = "$got" ] || { echo "Checksum mismatch for agid_${os}_${arch}.tar.gz"; exit 1; }
tar -xzf "$tmp/agid.tar.gz" -C "$tmp"
mkdir -p "$BIN_DIR"
install -m 0755 "$tmp/agid" "$BIN_DIR/agid"
echo "Installed $BIN_DIR/agid"
case ":$PATH:" in *":$BIN_DIR:"*) ;; *) echo "Add $BIN_DIR to your PATH, for example: echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.profile";; esac
echo "Run 'agid' to set up."
