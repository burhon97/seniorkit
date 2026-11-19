#!/usr/bin/env bash
set -euo pipefail

readonly VERSION="1.4.2"
readonly SHA256="5f2c1d8e0b7a9c4f6e3d2b1a0f9e8d7c6b5a4f3e2d1c0b9a8f7e6d5c4b3a2f1e"

tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT

curl -fsSL --proto '=https' --tlsv1.2 -o "$tmp/tool.tar.gz" "https://example.com/tool-$VERSION.tar.gz"
echo "$SHA256  $tmp/tool.tar.gz" | sha256sum -c -
tar -xzf "$tmp/tool.tar.gz" -C "$tmp"
install -m 0755 "$tmp/tool" "$HOME/.local/bin/tool"
