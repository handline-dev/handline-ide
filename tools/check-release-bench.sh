#!/usr/bin/env bash
# A release build has neither the bench network state nor the fake vendor.
top="$(cd "$(dirname "$0")/.." && pwd)" || exit 1
tmp="$(mktemp -d "${TMPDIR:-/tmp}/hl-release-bench.XXXXXX")" || exit 1
trap 'rm -rf "$tmp"' EXIT
"$top/tools/build-go.sh" "$tmp/handlined" || exit 1
"$top/tools/build-hl.sh" "$tmp/hl" || exit 1
for binary in handlined hl; do
    if grep -aEq 'HANDLINE_BENCH|HANDLINE_FAKE_CONFIG_DIR|bench-offline-login|bench-door' "$tmp/$binary"; then
        echo "check-release-bench: a release build of $binary holds bench or fake code" >&2
        exit 1
    fi
done
