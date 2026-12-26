#!/usr/bin/env bash
# A release build has no bench code: build the daemon the way a release does and fail when the bench env name is in the binary.
top="$(cd "$(dirname "$0")/.." && pwd)" || exit 1
tmp="$(mktemp -d "${TMPDIR:-/tmp}/hl-release-bench.XXXXXX")" || exit 1
trap 'rm -rf "$tmp"' EXIT
"$top/tools/build-go.sh" "$tmp/handlined" || exit 1
if grep -aq HANDLINE_BENCH "$tmp/handlined"; then
    echo "check-release-bench: a release build of handlined holds bench code (HANDLINE_BENCH)" >&2
    exit 1
fi
