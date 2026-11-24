#!/usr/bin/env bash
# Build private tester bundles into dist/beta/, one zip per platform. Nothing is
# tagged, pushed, or published: send a zip to a tester yourself.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/.."

# A bundle is named after its commit, so feedback always points at exact code.
# The version must stay a bare hash: "0.1.0-beta.1" sorts before 0.1.0, and the
# plugin's `--min-version 0.1.0` would refuse it.
if [[ -n "$(git status --porcelain -- cli packs plugin .claude-plugin go.work go.work.sum)" ]]; then
  echo "beta: commit or stash changes in cli, packs, and plugin first" >&2
  exit 1
fi
commit="$(git rev-parse --short HEAD)"
date="$(git show -s --format=%cI HEAD)"
pkg=github.com/burhon97/senior-kit/cli/internal/buildinfo
ldflags="-s -w -X $pkg.Version=$commit -X $pkg.Commit=$commit -X $pkg.Date=$date"

out="$PWD/dist/beta"
rm -rf "$out"
mkdir -p "$out"

for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%/*}" arch="${target#*/}"
  name="seniorkit-beta-$commit-$os-$arch"
  dir="$out/$name"
  bin=seniorkit
  [[ $os == windows ]] && bin=seniorkit.exe

  mkdir -p "$dir/bin" "$dir/plugin"
  (cd cli && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" \
    go build -trimpath -ldflags "$ldflags" -o "$dir/bin/$bin" ./cmd/seniorkit)
  cp -R .claude-plugin "$dir/"
  cp -R plugin/.claude-plugin plugin/commands plugin/skills "$dir/plugin/"
  cp docs/beta/START-HERE.md docs/beta/FEEDBACK.md docs/privacy.md "$dir/"

  (cd "$out" && zip -qr -X "$name.zip" "$name" -x '*.DS_Store' && rm -rf "$name")
  echo "dist/beta/$name.zip"
done

(cd "$out" && shasum -a 256 ./*.zip > checksums.txt)
echo "dist/beta/checksums.txt"
