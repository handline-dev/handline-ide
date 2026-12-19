#!/usr/bin/env bash
# The skew check: this tree's master with a runner on the newest release (v0.1.*), as a cluster meets it after every release. It builds
# handlined and hl from that tag, reads its Wire and MinWire (go/internal/runner/wire.go; a release from before them speaks 0), and runs
# the skew tests: the cluster works while the two wires meet, and shows the floor (no new session, an update) when they do not; and this
# tree's Wire is not below the release's. A change that breaks the release's runners without raising MinWire fails here. The release's
# handlined runs under this tree's cluster harness (its flags, env and log lines): a red that names none of the wire may come from there.
# Usage: tools/skew.sh [<ref>]   (default: the newest v0.1.* tag)
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
repo="$here/.."
ref="${1:-$(git -C "$repo" for-each-ref --count=1 --sort=-v:refname --format='%(refname:short)' 'refs/tags/v0.1.*')}"
[ -n "$ref" ] || { echo "tools/skew.sh: no v0.1.* tag to test against (fetch the tags)" >&2; exit 1; }
wire=0 min=0
if src="$(git -C "$repo" show "$ref:go/internal/runner/wire.go" 2>/dev/null)"; then
    wire="$(sed -n 's/^const Wire = \([0-9][0-9]*\)$/\1/p' <<< "$src")" min="$(sed -n 's/^const MinWire = \([0-9][0-9]*\)$/\1/p' <<< "$src")"
    [ -n "$wire" ] && [ -n "$min" ] || { echo "tools/skew.sh: $ref's go/internal/runner/wire.go names no 'const Wire = <n>' and 'const MinWire = <n>': read them here as it writes them" >&2; exit 1; }
fi
tmp="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/skew.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
mkdir -p "$tmp/src" "$tmp/bin"
git -C "$repo" archive "$ref" go | tar -x -C "$tmp/src"
echo "tools/skew.sh: the runner is $ref, Wire $wire, MinWire $min" >&2
go -C "$tmp/src/go" build -ldflags "-X github.com/handline/handline/go/kit/version.Sha=$ref" -o "$tmp/bin/" ./cmd/handlined ./cmd/hl
out="$tmp/test.out"
r=0
HANDLINE_SKEW_BIN="$tmp/bin" HANDLINE_SKEW_WIRE="$wire" HANDLINE_SKEW_MIN_WIRE="$min" \
    "$here/test-go.sh" -count=1 -v -run '^(TestSkew|TestWireIsNotBelowTheLastReleases$)' ./internal/clustertest ./internal/runner > "$out" 2>&1 || r=1
grep -vE '^(=== (RUN|PAUSE|CONT)|    [0-9]{4}/)' "$out" >&2 || true
[ "$r" = 0 ] || exit 1
# A skip or a renamed test passes go test with nothing run: each skew test must have passed by name.
for t in TestSkewARunnerOnTheLastReleaseWorksOrIsAskedToUpdate TestWireIsNotBelowTheLastReleases; do
    grep -q -- "--- PASS: $t " "$out" || { echo "tools/skew.sh: $t did not run and pass" >&2; exit 1; }
done
