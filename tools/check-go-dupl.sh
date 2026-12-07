#!/usr/bin/env bash
# No new copies of Go code. dupl (pinned as a tool in go/go.mod) finds clones of at least TOKENS syntax tokens; each copy is a
# fragment, and the fragments in the code and in its tests may not number more than today's. Fewer fails too, asking for the
# lower number, so the bar stays at today's level. Counted apart: go/ with the modules it imports, but go/agentctl (which may copy a
# helper rather than import another module); then each nested module alone.
#   tools/check-go-dupl.sh [module dir]   (default go/)
#   tools/check-go-dupl.sh --list [dir]   the clone groups, most copied lines first: the cleanup queue
here="$(cd "$(dirname "$0")" && pwd)"
godir="$(cd "$here/../go" && pwd)"
TOKENS=50
CODE_MAX=20
TESTS_MAX=28
AGENTCTL_CODE_MAX=0
AGENTCTL_TESTS_MAX=2
KIT_CODE_MAX=0
KIT_TESTS_MAX=0
PROTOCOL_CODE_MAX=0
PROTOCOL_TESTS_MAX=2
DATA_CODE_MAX=4
DATA_TESTS_MAX=0
ACCOUNTS_CODE_MAX=2
ACCOUNTS_TESTS_MAX=0
TASKBOARD_CODE_MAX=0
TASKBOARD_TESTS_MAX=6
SCHEDULER_CODE_MAX=0
SCHEDULER_TESTS_MAX=2
SAMEFUNC_MAX=67

list=
[ "${1:-}" = "--list" ] && { list=1; shift; }
cd "${1:-$here/../go}" || exit 1

# files code|tests [agentctl|kit|protocol|data|accounts|taskboard|scheduler]: the Go files of that kind in the daemon's module, or in the nested one named, in byte order.
files() {
    local where=(. -not -path './agentctl/*')
    [ -n "${2:-}" ] && where=("./$2")
    if [ "$1" = tests ]; then
        find "${where[@]}" -name '*_test.go' -not -path './vendor/*'
    else
        find "${where[@]}" -name '*.go' -not -name '*_test.go' -not -name '*_gen.go' -not -path './vendor/*' # *_gen.go: a generated table
    fi | LC_ALL=C sort
}

if [ -n "$list" ]; then
    # One line per group: copied lines (each copy past the first), copies, then where each copy is.
    for kind in code tests; do
        files "$kind" | go tool dupl -files -t "$TOKENS" | awk -v kind="$kind" '
            function flush() { if (n) printf "%d\t%d\t%s\t%s\n", extra, n, kind, where }
            /^found [0-9]+ clones:/ { flush(); n = 0; extra = 0; where = ""; next }
            /^  / { split($1, a, ":"); split(a[2], r, ","); if (n++) extra += r[2] - r[1] + 1; where = where (where ? " " : "") $1 }
            END { flush() }'
    done | sort -t "$(printf '\t')" -k1,1nr -k4,4 | awk -F '\t' '{ printf "%3d. %d lines, %d copies (%s): %s\n", NR, $1, $2, $3, $4 }'
    GOWORK=off go -C "$here/golint" run ./samefunc "$godir" | sed "s|$godir/||g" | sort -rn
    exit 0
fi

rc=0
for scope in "" agentctl kit protocol data accounts taskboard scheduler; do for kind in code tests; do
    max=CODE_MAX
    [ "$kind" = tests ] && max=TESTS_MAX
    [ -n "$scope" ] && max="$(tr a-z A-Z <<<"$scope")_$max"
    out="$(files "$kind" $scope | go tool dupl -files -plumbing -t "$TOKENS")" || { echo "FAIL  dupl did not run over the $kind" >&2; exit 1; }
    n="$(awk 'NF { print $1 }' <<<"$out" | sort -u | wc -l | tr -d ' ')"
    if [ "$n" -gt "${!max}" ]; then
        echo "FAIL  Go $kind${scope:+ in $scope}: $n copied fragments of $TOKENS+ tokens, more than the $((${!max})) allowed: a new copy. Share the code instead:" >&2
        echo "$out" >&2
        rc=1
    elif [ "$n" -lt "${!max}" ]; then
        echo "FAIL  Go $kind${scope:+ in $scope}: $n copied fragments, fewer than $((${!max})): set $max=$n in tools/check-go-dupl.sh, so the bar stays here" >&2
        rc=1
    fi
done; done
# A helper of a few tokens is under dupl's floor (at 25 tokens it finds 1200 fragments and still misses most such helpers), so
# tools/golint/samefunc finds a function declared again with the same signature and body, across every module and the tests
# aside; its extra copies may not number more than SAMEFUNC_MAX, nor fewer, the same way.
same="$(GOWORK=off go -C "$here/golint" run ./samefunc "$godir")" || { echo "FAIL  samefunc did not run" >&2; exit 1; }
same="${same//$godir\//}"
n="$(awk 'NF { n += $1 - 1 } END { print n + 0 }' <<<"$same")"
if [ "$n" -gt "$SAMEFUNC_MAX" ]; then
    echo "FAIL  Go code: $n extra copies of a whole function, more than the $SAMEFUNC_MAX allowed: a new copy. Share it instead:" >&2
    echo "$same" >&2
    rc=1
elif [ "$n" -lt "$SAMEFUNC_MAX" ]; then
    echo "FAIL  Go code: $n extra copies of a whole function, fewer than $SAMEFUNC_MAX: set SAMEFUNC_MAX=$n in tools/check-go-dupl.sh, so the bar stays here" >&2
    rc=1
fi
exit "$rc"
