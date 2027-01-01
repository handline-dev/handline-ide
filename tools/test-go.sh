#!/usr/bin/env bash
# The Go daemon's required check, in two parts. `tools/test-go.sh [go test args]` runs only go test (all of ./... with no argument).
# `tools/test-go.sh --gates` runs what is not a package's test: go.mod tidy, dupl, a cgo-free build, the conformance fixtures.
# `tools/test-go.sh --fakes` runs the fakes build (-tags fakes): its packages' tests, then the fixtures with the tick on.
# tools/test.sh and tools/check.sh run all three; CI runs the packages in shards (tools/go-shard.sh) and each of the others in a job.
# -race only when HANDLINE_GO_RACE=1, set for a sha on the packages a change touches (the nightly run on main covers them all): a race
# build doubles the build cache, and every worktree runs this.
here="$(cd "$(dirname "$0")" && pwd)"
cd "$here/../go" || exit 1
if ! command -v go >/dev/null; then
    echo "tools/test-go.sh: no go on PATH; go test ./... is a required check" >&2
    exit 1
fi
. "$here/go-env.sh"
# The live tests spend real tokens: a shell that exported HANDLINE_LIVE still does not run them here.
unset HANDLINE_LIVE
# go test keys a cached result on the environment a test reads, so nothing per checkout or per agent is left in it: another worktree's
# run at the same commit is reused. A test binary with no home set gets its stand-in user home beside itself (go/kit/paths), and so do
# the processes it starts, never the live home.
unset HANDLINE_HOME HANDLINE_TEST_ROOT HANDLINE_AGENT HANDLINE_TEST_BIN
# Nor the folders the running agent's own logins are in: a CLI stand-in a test runs would write there (go/kit/paths drops the same).
unset CODEX_HOME CLAUDE_CONFIG_DIR GH_CONFIG_DIR XDG_CONFIG_HOME XDG_DATA_HOME XDG_STATE_HOME OPENCODE_CONFIG OPENCODE_CONFIG_DIR
real_protected="$HOME/.config/handline/protected"
protected_before="$(ls -A "$real_protected" 2>/dev/null)"
protected_unchanged() {
    local now name run_tmp
    now="$(ls -A "$real_protected" 2>/dev/null)"
    [ "$now" = "$protected_before" ] && return 0
    echo "FAIL  the real $real_protected changed during this run" >&2
    # The folder is machine-wide, so an entry may be another run's or a hand probe's. An entry's name is its home with every character
    # but a letter or digit made a dash (go/kit/protected), so the home read back is a guess and this run's TMPDIR is compared encoded.
    run_tmp="$(cd "${TMPDIR:-/tmp}" 2>/dev/null && pwd -P | tr -c 'A-Za-z0-9\n' '-')"
    comm -13 <(printf '%s\n' "$protected_before" | sort) <(printf '%s\n' "$now" | sort) | while IFS= read -r name; do
        [ -n "$name" ] || continue
        echo "      new entry $name (home ~ $(printf '%s' "$name" | tr '-' '/'), each / possibly another non-alphanumeric)" >&2
        if [ -n "$run_tmp" ] && [ "${name#"$run_tmp"-}" != "$name" ]; then
            echo "        its home is under this run's TMPDIR: this run wrote it" >&2
        else
            echo "        its home is not under this run's TMPDIR: likely another run or a hand probe on this Mac; a rerun shows whether this run wrote it" >&2
        fi
    done
    echo "      a probe that runs a built hl or handlined on a scratch home sets HANDLINE_TEST_ROOT (the tests' stand-in user home) so its protected store stays out of the real one" >&2
    return 1
}
# test_bin builds the handlined and hl the cluster tests run into a shared folder named by the binaries' hash, exported as
# HANDLINE_TEST_BIN: the name is what tells go test the daemon changed (the tests' own binary does not link it), and worktrees at one
# commit share it. The build records no checkout path, dirty flag or commit, so a commit that leaves the daemon as it was keeps the
# result. Built once per run and moved in whole, so two runs racing are safe; a folder no run has used for a day is removed.
test_bin() {
    [ -n "${HANDLINE_TEST_BIN:-}" ] && return 0
    # Beside the build cache, not under TMPDIR: tools/check.sh gives each run a TMPDIR of its own and counts what is left in it.
    local bins tmp sum
    bins="$(dirname "$(go env GOCACHE)")/handline-testbin"
    mkdir -p "$bins" && tmp="$(mktemp -d "$bins/.build.XXXXXX")" || return 1
    go build -trimpath -buildvcs=false -ldflags "-X github.com/handline/handline/go/kit/version.Sha=testbuild" -o "$tmp/" ./cmd/handlined ./cmd/hl ||
        { rm -rf "$tmp"; return 1; }
    sum="$(cat "$tmp/handlined" "$tmp/hl" | shasum -a 256 | cut -c1-16)"
    # rename(2) onto a folder another run already made fails, where mv would move this one inside it.
    python3 -c 'import os, sys; os.rename(sys.argv[1], sys.argv[2])' "$tmp" "$bins/$sum" 2>/dev/null || { rm -rf "$tmp"; touch -c "$bins/$sum"; }
    [ -x "$bins/$sum/handlined" ] || { echo "tools/test-go.sh: no handlined in $bins/$sum" >&2; return 1; }
    find "$bins" -mindepth 1 -maxdepth 1 -mmin +1440 -exec rm -rf {} +
    export HANDLINE_TEST_BIN="$bins/$sum"
}
gates= fakes=
# The modules beside the daemon's, each tested and built on its own (go/go.work lists them all).
nested="agentctl kit protocol data accounts taskboard scheduler"
[ "${1:-}" = --gates ] && { gates=1; shift; }
[ "${1:-}" = --fakes ] && { gates=1 fakes=1; shift; }
run=()
# The race build leaves the SQLite library (transpiled C, none of our code) without race and checkptr instrumentation: it
# does most of the work in a test that opens a database, and instrumented it ran our heaviest packages 10 to 17 times slower.
# The driver itself (modernc.org/sqlite, the later pattern wins) keeps race: it uses sync.Map, and the linker keeps one copy of that generic
# code for the whole program. Its uninstrumented copy hid sync.Map's ordering from the detector: false races in encoding/json and crypto/tls.
[ "${HANDLINE_GO_RACE:-}" = 1 ] && run=(-race "-gcflags=modernc.org/...=-race=false -d=checkptr=0" "-gcflags=modernc.org/sqlite=-d=checkptr=0")
# A package's whole run, bounded where only a hang reaches: a loaded machine runs a slow package past go test's 10 minutes.
run+=(-timeout 30m)
# A local run (tools/checkgate.py sets CHECK_WIDTH) leaves the rest of the machine at least half the cores.
[ -z "${CHECK_WIDTH:-}" ] || run+=(-p "$CHECK_WIDTH")
if [ -z "$gates" ]; then
    # A pattern under a nested module runs in that module, any other in the daemon's, and a flag goes to all; no pattern is all of each.
    main=() flags=() all=1
    for a in "$@"; do
        case "$a" in
        . | ./*) all= ;;
        *) flags+=("$a") ;;
        esac
    done
    for a in "$@"; do
        case "$a" in . | ./*) ;; *) continue ;; esac
        mine=1
        for m in $nested; do case "$a" in "./$m" | "./$m/"*) mine= ;; esac; done
        [ -n "$mine" ] && main+=("$a")
    done
    [ -n "$all" ] && main=(./...)
    for a in "${main[@]}"; do
        case "$a" in ./... | ./internal/... | ./internal/clustertest | ./internal/clustertest/ | ./internal/clustertest/... | ./internal/daemon | ./internal/daemon/ | ./internal/daemon/...) test_bin || exit 1 ;; esac
    done
    if [ ${#main[@]} -gt 0 ]; then
        echo "tools/test-go.sh: go test ${run[*]} ${flags[*]} ${main[*]}" >&2
        go test "${run[@]}" "${flags[@]}" "${main[@]}" || exit 1
    fi
    for m in $nested; do
        pats=()
        [ -n "$all" ] && pats=(./...)
        for a in "$@"; do case "$a" in "./$m") pats+=(.) ;; "./$m/"*) pats+=(".${a#./$m}") ;; esac; done
        [ ${#pats[@]} -gt 0 ] || continue
        echo "tools/test-go.sh: $m: go test ${run[*]} ${flags[*]} ${pats[*]}" >&2
        (cd "$m" && GOWORK=off go test "${run[@]}" "${flags[@]}" "${pats[@]}") || exit 1
    done
    protected_unchanged || exit 1
    exit 0
fi
if [ -z "$fakes" ]; then
    # go.mod and go.sum tidy, and no new copy of Go code came in.
    "$here/check-go-tidy.sh" || exit 1
    for m in $nested; do "$here/check-go-tidy.sh" "$here/../go/$m" || exit 1; done
    "$here/check-go-dupl.sh" || exit 1
    GOWORK=off go -C "$here/golint" test ./samefunc || exit 1
    CGO_ENABLED=0 go build -o /dev/null ./cmd/handlined || exit 1
    # Each nested module builds alone, with no workspace to lend it another module's packages; so does the daemon, through its replaces.
    for m in $nested; do (cd "$m" && GOWORK=off CGO_ENABLED=0 go build ./... && GOWORK=off go vet ./...) || exit 1; done
    GOWORK=off CGO_ENABLED=0 go build ./... || exit 1
else
    go test "${run[@]}" -tags fakes ./internal/layers || exit 1
    (cd data && GOWORK=off go test "${run[@]}" -tags fakes ./agenthost) || exit 1
    (cd agentctl && GOWORK=off go test "${run[@]}" -tags fakes ./term ./agent/...) || exit 1
fi

# The conformance fixtures against the built binary. Until the harness is on main there is nothing to run.
harness="$here/../contract/conformance.py"
if [ ! -f "$harness" ]; then
    echo "tools/test-go.sh: SKIPPED the conformance fixtures: contract/conformance.py is not on this branch yet" >&2
    exit 0
fi
work="$(mktemp -d "${TMPDIR:-/tmp}/handlined.XXXXXX")" || exit 1
trap 'rm -rf "$work"' EXIT
# The lists are kept one name per line in byte order, so two branches deleting neighbouring names merge instead of conflicting.
for list in "$here"/../go/conformance-{missing,needvar,skip,fakes-skip}.txt; do
    grep -v '^#' "$list" | LC_ALL=C sort -c 2>/dev/null || {
        echo "FAIL  $list is not sorted: run  grep -v '^#' it | LC_ALL=C sort -u  and keep the # header lines on top" >&2
        exit 1
    }
done
if [ -n "$fakes" ]; then "$here/build-go.sh" "$work/handlined" -tags fakes || exit 1; else "$here/build-go.sh" "$work/handlined" || exit 1; fi
# No socket file is bound (a sandbox may forbid it): tools/conformance_fds.py hands the daemon socketpairs, one per
# fixture, and mints the founder key in a scratch home; the agent role's socketpairs come from a process recorded as an agent's
# session there. A method the Go daemon does not serve yet is named in go/conformance-missing.txt: delete a line as its method
# lands. A fixture that needs a --var this run cannot seed yet is named in go/conformance-needvar.txt the same way, and one
# left failing on a known gap in go/conformance-skip.txt.
# The daemon runs with -claude and a fake CLI that answers --version.
FAKE_CLAUDE_VERSION=2.1.296
export FAKE_CLAUDE_VERSION
conformance() {
    python3 "$here/conformance_fds.py" "$work/handlined" "$@" --allow-missing-file "$here/../go/conformance-missing.txt" \
        --allow-needvar-file "$here/../go/conformance-needvar.txt" --skip-file "$here/../go/conformance-skip.txt" \
        "$here"/../contract/fixtures/*.json
}
if [ -n "$fakes" ]; then
    # The fakes run has its own skip list: what the tick recomputes under a seeded fixture (go/conformance-fakes-skip.txt).
    echo "tools/test-go.sh: conformance fixtures, the fakes build with the tick on" >&2
    python3 "$here/conformance_fds.py" "$work/handlined" --claude "$here/fake_claude.py" --fakes \
        --allow-missing-file "$here/../go/conformance-missing.txt" --allow-needvar-file "$here/../go/conformance-needvar.txt" \
        --skip-file "$here/../go/conformance-fakes-skip.txt" "$here"/../contract/fixtures/*.json || exit 1
    protected_unchanged
    exit
fi
echo "tools/test-go.sh: conformance fixtures, -claude" >&2
conformance --claude "$here/fake_claude.py" || exit 1
protected_unchanged
