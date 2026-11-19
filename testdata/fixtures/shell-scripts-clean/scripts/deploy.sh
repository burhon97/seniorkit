#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "usage: deploy.sh <environment>" >&2
  exit 2
}

main() {
  local environment=${1:-}
  [[ $environment == staging || $environment == production ]] || usage
  command -v rsync >/dev/null || {
    echo "error: rsync is required" >&2
    exit 1
  }

  local build_dir
  build_dir=$(mktemp -d)
  trap 'rm -rf -- "${build_dir:?}"' EXIT

  local args=(--archive --delete --exclude .git)
  rsync "${args[@]}" ./dist/ "$build_dir/"
  echo "deploying to $environment"
}

main "$@"
