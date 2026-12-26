#!/usr/bin/env bash
# Build handlined and hl for the test bench into a scratch folder: tools/build-bench.sh [folder]. The bench tag makes the daemon
# advertise only the addresses HANDLINE_BENCH_ADDRESSES names (none when empty), so a device "on another network" reaches the others
# through the relay alone; fakes adds the fake vendors. Never a release build: tools/check-release-bench.sh refuses one that has bench.
top="$(cd "$(dirname "$0")/.." && pwd)" || exit 1
out="${1:-$(mktemp -d "${TMPDIR:-/tmp}/hl-bench.XXXXXX")}"
mkdir -p "$out" || exit 1
"$top/tools/build-go.sh" "$out/handlined" -tags bench,fakes || exit 1
"$top/tools/build-hl.sh" "$out/hl" -tags bench,fakes || exit 1
echo "$out"
