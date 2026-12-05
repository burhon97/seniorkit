#!/bin/sh
# Installs the seniorkit CLI from its GitHub release:
#
#   curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh
#
# It downloads the archive for this computer, checks it against the release's
# checksums.txt (and the release signature when cosign is installed), and puts
# the binary in ~/.local/bin. No sudo, nothing else changes.
#
# Settings (environment variables):
#   SENIORKIT_VERSION      a release such as v0.1.0 (default: the latest)
#   SENIORKIT_INSTALL_DIR  where the binary goes (default: ~/.local/bin)
#
# The whole script is a function called on the last line, so a download cut
# off halfway runs nothing.

set -eu

REPO="burhon97/seniorkit"

main() {
  need curl
  need tar
  need uname
  need mktemp

  os=$(uname -s)
  case "$os" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    MINGW* | MSYS* | CYGWIN*)
      fail "on Windows, run this in PowerShell instead: irm https://burhon97.github.io/seniorkit/install.ps1 | iex" ;;
    *) fail "no seniorkit build for $os: install from source with Go: go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest" ;;
  esac

  arch=$(uname -m)
  case "$arch" in
    x86_64 | amd64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) fail "no seniorkit build for $arch: install from source with Go: go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@latest" ;;
  esac
  # An Intel shell (Rosetta) on an Apple silicon Mac gets the native build.
  if [ "$os" = darwin ] && [ "$arch" = amd64 ] && [ "$(sysctl -n hw.optional.arm64 2>/dev/null || true)" = 1 ]; then
    arch=arm64
  fi

  version=${SENIORKIT_VERSION:-}
  if [ -z "$version" ]; then
    # The latest release's page redirects to its tag: no API call, no rate limit.
    latest=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest") ||
      fail "could not reach GitHub to find the latest release"
    version=${latest##*/}
  fi
  case "$version" in
    v[0-9]*) ;;
    [0-9]*) version="v$version" ;;
    *) fail "no seniorkit release is published yet: see https://github.com/$REPO/releases" ;;
  esac

  archive="seniorkit_${version#v}_${os}_${arch}.tar.gz"
  base="https://github.com/$REPO/releases/download/$version"

  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT INT TERM

  say "Downloading seniorkit $version for $os/$arch..."
  download "$base/$archive" "$tmp/$archive"
  download "$base/checksums.txt" "$tmp/checksums.txt"

  verify_signature "$tmp" "$base" "$version"

  want=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/checksums.txt")
  [ -n "$want" ] || fail "$archive is not listed in the release's checksums.txt"
  got=$(sha256 "$tmp/$archive")
  [ "$got" = "$want" ] || fail "checksum mismatch for $archive: the download is corrupt or was changed (want $want, got $got)"
  say "Checksum OK."

  tar -xzf "$tmp/$archive" -C "$tmp" seniorkit || fail "could not unpack $archive"

  dir=${SENIORKIT_INSTALL_DIR:-"$HOME/.local/bin"}
  mkdir -p "$dir" || fail "could not create $dir (set SENIORKIT_INSTALL_DIR to a folder you can write)"
  # Write next to the target, then rename: a running seniorkit is never half-replaced.
  if ! { cp "$tmp/seniorkit" "$dir/.seniorkit.new" && chmod 755 "$dir/.seniorkit.new" && mv -f "$dir/.seniorkit.new" "$dir/seniorkit"; }; then
    fail "could not write $dir/seniorkit (set SENIORKIT_INSTALL_DIR to a folder you can write)"
  fi

  say "Installed $("$dir/seniorkit" version 2>/dev/null | head -n 1 || echo "seniorkit $version") to $dir/seniorkit."
  case ":$PATH:" in
    *":$dir:"*) say "Next: run 'seniorkit setup' to add SeniorKit to Claude Code and Codex." ;;
    *)
      say ""
      say "$dir is not on your PATH. Add it, then open a new terminal:"
      case "${SHELL:-}" in
        */zsh) say "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/.zshrc" ;;
        */fish) say "  fish_add_path $dir" ;;
        # Terminal on macOS starts bash as a login shell, which reads ~/.bash_profile.
        *)
          rc=.bashrc
          [ "$os" = darwin ] && rc=.bash_profile
          say "  echo 'export PATH=\"$dir:\$PATH\"' >> ~/$rc" ;;
      esac
      say "Then run 'seniorkit setup' to add SeniorKit to Claude Code and Codex."
      ;;
  esac
}

# verify_signature checks checksums.txt against the release workflow's keyless
# cosign signature when cosign is installed; the checksum check runs either way.
verify_signature() {
  if ! command -v cosign >/dev/null 2>&1; then
    say "cosign not installed: checking the checksum only (see https://github.com/$REPO/blob/main/docs/releasing.md#verifying-a-release)."
    return 0
  fi
  download "$2/checksums.txt.sigstore.json" "$1/checksums.txt.sigstore.json"
  cosign verify-blob "$1/checksums.txt" \
    --bundle "$1/checksums.txt.sigstore.json" \
    --certificate-identity-regexp "^https://github\.com/burhon97/(seniorkit|senior-kit)/\.github/workflows/release\.yml@refs/tags/$3\$" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com >/dev/null 2>&1 ||
    fail "the release signature does not match: not installed"
  say "Signature OK."
}

download() {
  curl -fsSL --proto '=https' --tlsv1.2 --retry 3 -o "$2" "$1" || fail "download failed: $1"
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{ print $1 }'
  else
    fail "need sha256sum or shasum to check the download"
  fi
}

need() {
  command -v "$1" >/dev/null 2>&1 || fail "need '$1' to install seniorkit"
}

say() { printf '%s\n' "$*"; }

fail() {
  printf 'seniorkit install: %s\n' "$*" >&2
  exit 1
}

main "$@"
