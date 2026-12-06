# Releasing

A release is a `vX.Y.Z` tag. `.github/workflows/release.yml` then:

1. Tests the CLI on Windows and macOS; the release stops if either fails.
2. Checks that the tagged commit is on `main` (a tag on an unmerged commit would otherwise get a valid signature), that `cli/go.mod` requires a tagged packs module, and that `cli/vX.Y.Z` points at the same commit. The signed build restores no Go cache, and the write token is not left in `.git/config` while it runs.
3. Runs `make verify-mvp`.
4. Builds the CLI with goreleaser for macOS, Linux, and Windows on amd64 and arm64, statically (`CGO_ENABLED=0`, `-trimpath`) and reproducibly (`mod_timestamp`).
5. Writes an SPDX SBOM per archive (syft) and `checksums.txt`, signs the checksums keylessly with cosign, verifies that signature, and records GitHub build provenance for every archive.
6. Creates a **draft** GitHub release. Homebrew is optional: only when the `HOMEBREW_TAP_TOKEN` secret is set does it push the cask to `burhon97/homebrew-tap` (not set up yet, so releases skip it).
7. Runs `go install …@vX.Y.Z` in a clean `golang` container.

Try the build locally first with `make release-dry`, which writes every archive to `dist/` without signing or publishing.

## One-time setup

- [ ] The repository is public. `go install`, the curl installer, and the plugin marketplace all fetch from GitHub without credentials.
- [ ] Optional, for Homebrew: the `burhon97/homebrew-tap` repository exists, plus a fine-grained token with `contents: write` on it only, saved as the `HOMEBREW_TAP_TOKEN` Actions secret.
- [ ] Branch protection on `main` requires `ci-ok` and `security`.
- [ ] A tag ruleset (Settings → Rules → Rulesets, target tags `v*`, `cli/v*`, `packs/v*`) restricts creating, moving, and deleting release tags to maintainers. The workflow already refuses a tag that is not on `main`; the ruleset also stops a tag from being moved after the release.

## Why there are three tags

The CLI and the packs are separate Go modules (ADR-0001). `go install` ignores `replace` directives, so a released `cli/go.mod` must require a tagged packs version, and Go finds a nested module's version through a tag with its directory as prefix:

| Tag | Used by |
|---|---|
| `packs/vX.Y.Z` | `go install` resolving the packs module the CLI requires |
| `cli/vX.Y.Z` | `go install github.com/burhon97/seniorkit/cli/cmd/seniorkit@vX.Y.Z` |
| `vX.Y.Z` | the release workflow, the GitHub release, the curl installer, and Homebrew when set up |

## Checklist

Copy this into the release issue and tick each line.

**Before tagging**

- [ ] `main` is green (`ci-ok`, which includes the e2e tests and `make verify-mvp`).
- [ ] If a parser changed since the last release, `make fuzz` (10 minutes per target) passed on this commit. The nightly `fuzz` workflow runs every target for 3 minutes; this is the longer pass.
- [ ] `CHANGELOG.md` has a section for this version with today's date.
- [ ] `plugin/.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json` carry the version; the plugin's `--min-version` is the oldest CLI it works with (`go test ./test/plugin` checks they agree).
- [ ] Pack versions are bumped in any `packs/*/pack.yaml` that changed.

**Tagging** (from a clean checkout of `main`)

```sh
V=v0.1.0
git tag "packs/$V" && git push origin "packs/$V"

# Require the tagged packs module instead of the local copy.
cd cli
go mod edit -dropreplace=github.com/burhon97/seniorkit/packs -require="github.com/burhon97/seniorkit/packs@$V"
GOWORK=off GOPROXY=direct go mod tidy
GOWORK=off go build ./...
cd ..
git commit -am "release: cli requires packs $V" && git push

git tag "cli/$V" && git tag "$V" && git push origin "cli/$V" "$V"
```

After the release, local development keeps working unchanged, because `go.work` uses `./packs` ahead of any required version.

**After the workflow**

- [ ] The release job verified the cosign signature, and the `go-install` job passed.
- [ ] If Homebrew is set up, on a Mac: `brew install burhon97/tap/seniorkit && seniorkit version` prints `vX.Y.Z`.
- [ ] On a fresh machine, follow [quick-start.md](quick-start.md) word for word, from install to a first audit report, in under 10 minutes (SC12).
- [ ] In a real Claude Code session, the generated hooks block a commit with a planted secret and a commit with a failing test (SC9; record it).
- [ ] Publish the draft release with the CHANGELOG section as its notes.
- [ ] On macOS and on Linux, `curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh` installs the new version (`seniorkit version`); with cosign installed it prints "Signature OK."
- [ ] On Windows, `irm https://burhon97.github.io/seniorkit/install.ps1 | iex` installs the new version (`seniorkit version`).

## Verifying a release

Every archive is listed in `checksums.txt`, which is signed by this repository's release workflow:

```sh
cosign verify-blob checksums.txt \
  --bundle checksums.txt.sigstore.json \
  --certificate-identity "https://github.com/burhon97/seniorkit/.github/workflows/release.yml@refs/tags/v0.1.0" \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --check --ignore-missing checksums.txt
```

Each archive also has GitHub build provenance, which ties it to the workflow run and commit that built it:

```sh
gh attestation verify seniorkit_0.1.0_linux_amd64.tar.gz --repo burhon97/seniorkit
```

v0.1.0 has the signature but no provenance; later releases have both. Each archive has an SPDX SBOM next to it (`*.sbom.json`). The builds are reproducible: on a checkout of the tag, `goreleaser build --clean` (v2.18.3) gives byte-identical binaries.
