#!/usr/bin/env bash
# golangci-lint (pinned in tools/golint/go.mod, set up in go/.golangci.yml) on the Go packages a change touches, holding only the
# lines it adds or edits since it left <base>: what main already has does not fail.
#   tools/check-go-lint.sh [base]         (default origin/main)
#   tools/check-go-lint.sh --count        every finding on every package, counted per linter: the cleanup queue
here="$(cd "$(dirname "$0")" && pwd)"
root="$here/.."
mode=changed
[ "${1:-}" = --count ] && { mode=count; shift; }
base="${1:-origin/main}"
nested="accounts agentctl data kit protocol scheduler taskboard"

cd "$root/go" || exit 1

if [ "$mode" = changed ]; then
    from="$(git merge-base "$base" HEAD)" || { echo "FAIL  no merge base with $base" >&2; exit 1; }
    # The packages of the Go files added or edited since <base>, in the commits or not yet; all of them when the rules changed,
    # so a broken config fails now, not on the next Go change.
    pkgs="$({ git diff --relative --name-only --no-renames --diff-filter=AM "$from" -- '*.go'; git ls-files --others --exclude-standard -- '*.go'; } |
        while read -r f; do dirname "$f"; done | grep -vx ruleguard | LC_ALL=C sort -u | sed 's|^|./|')"
    if git diff --relative --name-only "$from" -- .golangci.yml ruleguard ../tools/golint | grep -q .; then mode=all; fi
    [ "$mode" = all ] || [ -n "$pkgs" ] || exit 0
fi
if [ "$mode" != changed ]; then
    pkgs="./..."
    for m in $nested; do pkgs="$pkgs ./$m/..."; done
fi
width=()
[ -z "${CHECK_WIDTH:-}" ] || width=(--concurrency "$CHECK_WIDTH")
toolchain="$(go env GOVERSION)" || { echo "FAIL  could not select the daemon Go toolchain" >&2; exit 1; }
bin="$(GOWORK=off GOTOOLCHAIN="$toolchain" go -C "$here/golint" tool -n golangci-lint)" || { echo "FAIL  golangci-lint did not build (tools/golint)" >&2; exit 1; }
# The fakes build adds the fake agent and terminal packages and drops no file, so a change to them is linted, not refused as a package
# with no Go files.
if [ "$mode" = count ]; then
    # shellcheck disable=SC2086
    "$bin" run "${width[@]}" --build-tags fakes --output.text.path stderr $pkgs 2>/dev/null
    exit 0
fi
# shellcheck disable=SC2086
"$bin" run "${width[@]}" --build-tags fakes --new-from-merge-base "$base" $pkgs || exit 1
[ "$mode" = all ] || exit 0
# The rules or the config changed, so the whole tree is held to the query rules (the old findings of the other rules do not fail), and
# the rule is probed on a sample that must give exactly one finding.
query='query text must|in a query must|of run-time text'
for m in "" $nested; do
    # shellcheck disable=SC2086
    out="$(cd "$root/go/$m" && "$bin" run "${width[@]}" --build-tags fakes --output.text.path stdout ./... 2>&1)"
    code=$?
    # 0 is clean and 1 is findings; anything else (a package that did not load, a broken binary) checked nothing.
    if [ "$code" -gt 1 ] || grep -q 'typecheck' <<<"$out"; then
        echo "FAIL  the whole-tree query pass could not check go/$m" >&2
        echo "$out" | tail -20 >&2
        exit 1
    fi
    if grep -E "$query" <<<"$out"; then
        echo "FAIL  a query is built from run-time text (above); a value goes in as a ? argument" >&2
        exit 1
    fi
done
sample="$root/go/internal/queryrulesample"
trap 'rm -rf "$sample"' EXIT
mkdir -p "$sample" && cp "$here/golint/queryrule_sample.go.txt" "$sample/sample.go"
found="$(cd "$root/go" && "$bin" run "${width[@]}" --build-tags fakes --output.text.path stdout ./internal/queryrulesample/ 2>/dev/null | grep -cE "$query")"
rm -rf "$sample"
[ "$found" = 1 ] || { echo "FAIL  the query rule found $found findings on its sample, want 1 (tools/golint/queryrule_sample.go.txt)" >&2; exit 1; }
