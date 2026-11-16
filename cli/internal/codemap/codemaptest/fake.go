// Package codemaptest holds a fake graphify CLI for tests, so no test runs
// the real one.
package codemaptest

// Graphify stands in for the graphify CLI: --version prints
// $FAKE_GRAPHIFY_VERSION; extract logs its arguments to $FAKE_GRAPHIFY_LOG,
// the snapshot's files to .files, and any AI key it can see to .env, then
// writes one node per code file, one per `func Name`, and an import edge
// for each `// uses: path` line. $FAKE_GRAPHIFY_MODE "fail" fails and "bad"
// writes broken JSON.
const Graphify = `#!/bin/sh
log="${FAKE_GRAPHIFY_LOG:-/dev/null}"
if [ "$1" = "--version" ]; then echo "graphify ${FAKE_GRAPHIFY_VERSION:-0.9.63}"; exit 0; fi
[ "$1" = extract ] || { echo "unexpected: $*" >&2; exit 2; }
src="$2"; out=; prev=
for a in "$@"; do [ "$prev" = --out ] && out="$a"; prev="$a"; done
echo "$*" >> "$log"
env | grep -E '_API_KEY=|^ANTHROPIC_|^OPENAI_' | sed 's/=.*//' >> "$log.env"
case "$FAKE_GRAPHIFY_MODE" in
fail) echo "boom: the parser crashed" >&2; exit 1;;
bad) mkdir -p "$out/graphify-out"; echo '{nope' > "$out/graphify-out/graph.json"; exit 0;;
esac
(cd "$src" && find . -type f | sed 's|^\./||' | sort) > "$log.files"
mkdir -p "$out/graphify-out"
nodes=; links=
for f in $(cd "$src" && find . -type f \( -name '*.go' -o -name '*.ts' -o -name '*.tsx' \) | sed 's|^\./||' | sort); do
  nodes="$nodes,{\"id\":\"$f\",\"label\":\"$(basename "$f")\",\"source_file\":\"$f\",\"source_location\":\"L1\"}"
  for s in $(grep -o 'func [A-Za-z]*' "$src/$f" | sed 's/func //'); do
    nodes="$nodes,{\"id\":\"$f#$s\",\"label\":\"$s()\",\"source_file\":\"$f\",\"source_location\":\"L2\"}"
  done
  for u in $(grep -o '// uses: [^ ]*' "$src/$f" | sed 's|// uses: ||'); do
    links="$links,{\"source\":\"$f\",\"target\":\"$u\",\"relation\":\"imports\"}"
  done
done
printf '{"directed":true,"nodes":[%s],"links":[%s]}' "${nodes#,}" "${links#,}" > "$out/graphify-out/graph.json"
`
