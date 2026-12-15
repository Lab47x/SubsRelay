#!/bin/sh
# Install SubsRelay's agid on macOS or Linux from the latest release.
#   curl -fsSL https://subsrelay.com/install.sh | sh
# AGID_BIN_DIR sets where agid goes (default ~/.local/bin); AGID_VERSION picks a release such as v1.2.3.
set -eu
BASE="${AGID_DOWNLOAD_BASE:-https://subsrelay.com/download}"
BIN_DIR="${AGID_BIN_DIR:-$HOME/.local/bin}"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$os" in linux|darwin) ;; *) echo "Unsupported OS: $os (use install.ps1 on Windows)"; exit 1;; esac
arch=$(uname -m)
case "$arch" in x86_64|amd64) arch=amd64;; arm64|aarch64) arch=arm64;; *) echo "Unsupported CPU: $arch"; exit 1;; esac

# Pick the release first, so the archive and its checksum come from the same one.
tag="${AGID_VERSION:-}"
if [ -z "$tag" ]; then
  tag=$(curl -fsSL "$BASE/latest") || { echo "Could not find the latest SubsRelay release at $BASE"; exit 1; }
fi
printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$' || { echo "Unexpected release name: $tag"; exit 1; }

file="agid_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading SubsRelay (agid) $tag for $os/$arch"
curl -fsSL "$BASE/$tag/$file" -o "$tmp/agid.tar.gz"
curl -fsSL "$BASE/$tag/checksums.txt" -o "$tmp/checksums.txt" || { echo "Could not download checksums.txt; not installing an unverified file"; exit 1; }
want=$(awk -v f="$file" '$2 == f {print $1}' "$tmp/checksums.txt")
[ -n "$want" ] || { echo "checksums.txt has no entry for $file"; exit 1; }
if command -v sha256sum >/dev/null; then got=$(sha256sum "$tmp/agid.tar.gz" | awk '{print $1}'); else got=$(shasum -a 256 "$tmp/agid.tar.gz" | awk '{print $1}'); fi
[ "$want" = "$got" ] || { echo "Checksum mismatch for $file"; exit 1; }
tar -xzf "$tmp/agid.tar.gz" -C "$tmp"
mkdir -p "$BIN_DIR"
updating=false
[ -x "$BIN_DIR/agid" ] && updating=true
# install writes a new file, so a SubsRelay running from the old one carries on until it restarts.
install -m 0755 "$tmp/agid" "$BIN_DIR/agid"
echo "Installed SubsRelay at $BIN_DIR/agid"
if [ "$updating" = true ]; then
  # Restart SubsRelay if it runs in the background, so it uses the new version. Not fatal.
  "$BIN_DIR/agid" service restart --if-running || true
fi
case ":$PATH:" in
  *":$BIN_DIR:"*)
    echo "Run 'agid' to set up and link this machine to your SubsRelay account."
    ;;
  *)
    # This script runs in its own shell, so it can't change the PATH of the terminal that started it.
    # Say how to add the folder for the person's own shell, and how to start agid until then.
    case "$(basename "${SHELL:-sh}")" in
      zsh) add="echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.zshrc" ;;
      bash) if [ "$os" = darwin ]; then rc='~/.bash_profile'; else rc='~/.bashrc'; fi
        add="echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> $rc" ;;
      fish) add="fish_add_path '$BIN_DIR'" ;;
      *) add="echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.profile" ;;
    esac
    echo
    echo "$BIN_DIR is not on your PATH yet. To add it, run:"
    echo "  $add"
    echo "and open a new terminal. Until then, start SubsRelay with its full path:"
    echo "  $BIN_DIR/agid"
    ;;
esac
