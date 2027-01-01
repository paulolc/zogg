#!/bin/sh
# Install the zogg thin client for zogg.io.
#   curl -fsSL https://zogg.io/install.sh | sh
# Installs the latest release to ~/.local/bin/zogg
# (ZOGG_INSTALL_DIR overrides; ZOGG_VERSION pins a version).
set -eu

case "$(uname -s)" in
    Linux)  os=linux ;;
    Darwin) os=darwin ;;
    *) echo "zogg: unsupported OS: $(uname -s)" >&2; exit 1 ;;
esac
case "$(uname -m)" in
    x86_64|amd64)  arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) echo "zogg: unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

version="${ZOGG_VERSION:-}"
if [ -z "$version" ]; then
    version=$(curl -fsSL "https://api.github.com/repos/paulolc/zogg/releases?per_page=1" \
        | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
fi
if [ -z "$version" ]; then
    echo "zogg: could not determine the latest release" >&2
    exit 1
fi

asset="zogg-$os-$arch"
base="https://github.com/paulolc/zogg/releases/download/v$version"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "zogg: downloading $asset $version"
curl -fsSL "$base/$asset" -o "$tmp/zogg"
curl -fsSL "$base/checksums.txt" -o "$tmp/checksums.txt"

expected=$(awk -v a="$asset" '$2 == a { print $1 }' "$tmp/checksums.txt")
if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$tmp/zogg" | awk '{ print $1 }')
else
    actual=$(shasum -a 256 "$tmp/zogg" | awk '{ print $1 }')
fi
if [ -z "$expected" ] || [ "$expected" != "$actual" ]; then
    echo "zogg: checksum mismatch for $asset; not installing" >&2
    exit 1
fi

dir="${ZOGG_INSTALL_DIR:-$HOME/.local/bin}"
mkdir -p "$dir"
install -m 0755 "$tmp/zogg" "$dir/zogg"
echo "zogg: installed $("$dir/zogg" --version) to $dir/zogg"

case ":$PATH:" in
    *":$dir:"*) ;;
    *) echo "zogg: $dir is not on your PATH; add it, e.g.:" >&2
       echo "  export PATH=\"$dir:\$PATH\"" >&2 ;;
esac
