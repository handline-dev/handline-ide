#!/usr/bin/env bash
# Every check CI runs, as named groups; CI's jobs only set up and call `tools/check.sh --group <name>`, so local green is CI green.
# Usage: tools/check.sh [--group apps|files|go|go-lint|contract|fakes|secrets|app-smoke|skew] [--shard <go-shard.sh name>] [--plan] [<base>]
# (base: origin/main when it exists, else main). The last line is `check.sh: PASS` or `check.sh: FAIL <groups>`.
# A local run with no group does the quick checks first (files, lint of the changed files, duplicate code, layers) and stops there when one
# fails, before the long suites; CHECK_ALL=1 runs everything anyway. CHECK_QUICK=1 runs the quick checks alone (tools/handoff-check.sh),
# exit 125 when it cannot start them.

# No group runs all of them on the change against <base>; Go groups run for a change outside docs/ and design/. go tests only the modules
# tools/go-modules.py selects (a shard of another module says so and passes); without --shard, the packages the change reaches in them
# (CHECK_FULL=1: all). --plan prints kind=<none|docs|go> and apps=<no|app-data|turbo>, runs nothing.
# app-smoke (local only, a Mac): tools/app-smoke.mjs, run unasked for a change to the app's main, owner or follow. A failing step does not stop the rest.
cd "$(dirname "$0")/.." || exit 1
group="" shard="" plan=""
while [ $# -gt 0 ]; do
    case "$1" in
        --group) group="${2:-}"; shift 2 ;;
        --shard) shard="${2:-}"; shift 2 ;;
        --plan) plan=1; shift ;;
        *) break ;;
    esac
done
# Read once and not passed on: the tests this runs start check.sh themselves.
quick="${CHECK_QUICK:-}"; unset CHECK_QUICK
if [ $# -ge 1 ]; then base="$1"
elif git rev-parse --verify -q origin/main >/dev/null; then base=origin/main
else base=main; fi
case "$group" in ""|apps|files|go|go-lint|contract|fakes|secrets|app-smoke|skew) ;; *) echo "tools/check.sh: no group '$group'" >&2; exit 2 ;; esac
needs_node() { [ -d node_modules ] || { echo "tools/check.sh: no node_modules for the $1 checks: run  pnpm install --frozen-lockfile" >&2; return 1; }; }
# The quick checks say what each took (tools/handoff-check.sh runs them against a limit).
timed() {
    local name="$1" since=$SECONDS r=0; shift
    [ -z "$quick" ] || echo "check.sh: $name ..." >&2 # names the step a run ended at its limit was in
    "$@" || r=$?
    [ -z "$quick" ] || echo "check.sh: $name took $((SECONDS - since))s" >&2
    return "$r"
}
# Whether a check is of something the change touches: a full run takes every one, the quick checks of a handoff only those whose files changed.
reaches() { [ -z "$quick" ] || grep -qE "$1" <<< "$changed"; }
# A step's output only when it fails.
quiet() { local out; out="$("$@" 2>&1)" || { printf '%s\n' "$out" >&2; return 1; }; }

# What the change touches: from where HEAD left <base>, not what main did since. No base (a first push) is no change.
case "$base" in ""|0000000000000000000000000000000000000000) base="" changed="" ;; *) changed="$(git diff --name-only --no-renames "$base...HEAD")" || exit 1 ;; esac
kind=none
while IFS= read -r path; do
    [ -n "$path" ] || continue
    case "$path" in
        contract/*|skill/*|AGENTS.md) kind=go; break ;;
        docs/*|design/*|*.md) [ "$kind" = none ] && kind=docs ;;
        *) kind=go ;;
    esac
done <<< "$changed"
apps=no
case "$kind" in go) grep -qE '^(apps|web|packages)/|^(package\.json|pnpm-lock\.yaml|pnpm-workspace\.yaml|turbo\.json|contract/package\.json|contract/protocol\.ts|contract/settings\.gen\.ts|contract/gen/.*\.ts|contract/generate\.py)$|^contract/spec/' <<< "$changed" && apps=turbo || apps=app-data ;; esac
# A push to main runs the Go groups always and the apps only when they changed: that warms the caches a pull request reads. Its Go
# tests still cover only the modules the push reaches, against the commit before it.
if [ "${GITHUB_EVENT_NAME:-}" = push ]; then kind=go; [ "$apps" = turbo ] || apps=no; fi
[ -z "${CHECK_FULL:-}" ] || kind=go # the whole Go suite, even with nothing changed (the nightly run)
if [ -n "$plan" ]; then printf 'kind=%s\napps=%s\n' "$kind" "$apps"; exit 0; fi

# A local run of everything on a clean tree that already passed is not run again: the lander's rebase often leaves the tree its builder
# checked. The record is per tree and plan (tools/check_passed.py).
remember=""
if [ -z "$group$quick" ] && [ -z "${GITHUB_ACTIONS:-}" ] && [ -z "$(git status --porcelain)" ]; then
    remember="kind=$kind,apps=$apps,full=${CHECK_FULL:-}"
    if when="$(tools/check_passed.py lookup "$remember" 2>/dev/null)"; then echo "check.sh: PASS (this tree passed at $when)" >&2; exit 0; fi
fi

failed=()
fail() { case " ${failed[*]:-} " in *" $1 "*) ;; *) failed+=("$1") ;; esac; }
# The last line, whatever ended the run.
trap 'c=$?; if [ "$c" = 0 ] && [ ${#failed[@]} = 0 ]; then [ -z "$remember" ] || tools/check_passed.py record "$remember" 2>/dev/null; echo "check.sh: PASS" >&2; else echo "check.sh: FAIL ${failed[*]:-setup}" >&2; [ "$c" != 0 ] || c=1; fi; exit "$c"' EXIT

# A local run needs disk (a Go build is gigabytes). CHECK_MIN_FREE_GB (default 5) is the free space under which it does not start.
if [ "$kind" = go ] && [ -z "${GITHUB_ACTIONS:-}" ]; then
    free_gb="$(df -Pk "${TMPDIR:-/tmp}" | awk 'NR==2 {printf "%d", $4 / 1048576}')"
    if [ "${free_gb:-0}" -lt "${CHECK_MIN_FREE_GB:-5}" ]; then
        echo "tools/check.sh: only ${free_gb} GB free (floor ${CHECK_MIN_FREE_GB:-5} GB): not starting. Free space (tools/gocache_prune.py --cap-gb 10, old worktrees: tools/prune_worktrees.py) and run again." >&2
        [ -z "$quick" ] || exit 125
        exit 1
    fi
fi

want() { [ -z "$group" ] || [ "$group" = "$1" ]; }
# A Go group has nothing to run for a change that is not Go.
golike() { [ "$kind" = go ] && { want go || want go-lint || want contract || want fakes || [ "$group" = skew ]; }; }
# The heavy children of a local run wait for a slot on the machine and run niced and narrower than its cores (tools/checkgate.py); CI runs them as they are.
# The quick checks alone take no slot, as the commit hook: a handoff does not wait for another worktree's full check.
heavy() { if [ -n "$quick" ]; then "$@"; else tools/checkgate.py run "$@"; fi; }
gotest() {
    if [ -n "${GITHUB_ACTIONS:-}" ]; then tools/leakcheck.py run --dir "$RUNNER_TEMP/hlc" tools/test-go.sh "$@"
    else heavy tools/test-go.sh "$@"; fi
}

group_apps() {
    [ "$apps" = no ] || needs_node app || return 1
    if [ "$apps" = turbo ]; then
        local r=0
        # On the 4-vCPU runner turbo's default of ten tasks at once starved vitest's worker link; two at a time keep the web suite near its quiet time.
        local concurrency=()
        [ -z "${GITHUB_ACTIONS:-}" ] || concurrency=(--concurrency=2)
        heavy pnpm turbo test typecheck lint --continue "${concurrency[@]}" || r=1
        # a local run with no group already ran dupes.sh in the quick checks
        if [ -n "$group" ] || [ -n "${GITHUB_ACTIONS:-}" ] || [ -n "${CHECK_ALL:-}" ] || [ "$kind" != go ]; then tools/dupes.sh || r=1; fi
        return "$r"
    elif [ "$apps" = app-data ]; then pnpm --dir packages/app-data test
    else echo "no app change: the app checks are not run" >&2; fi
}

# eslint on the changed app and package files only: max-lines and the rest fail in seconds, not at the end of turbo.
quick_lint() {
    [ "$apps" = turbo ] || return 0
    needs_node lint || return 1
    local r=0 dir files
    for dir in $(git diff --name-only --no-renames --diff-filter=AM "$base...HEAD" | grep -E '^(apps|packages)/[^/]+/.*\.(ts|tsx|js|mjs)$' | cut -d/ -f1-2 | sort -u); do
        [ -f "$dir/eslint.config.js" ] || [ -f "$dir/eslint.config.mjs" ] || continue
        files="$(git diff --name-only --no-renames --diff-filter=AM "$base...HEAD" -- "$dir" | grep -E '\.(ts|tsx|js|mjs)$' | sed "s|^$dir/||")"
        # shellcheck disable=SC2086
        (cd "$dir" && pnpm exec eslint $files) || r=1
    done
    return "$r"
}
quick_go() {
    reaches '^(go|contract|tools)/' || return 0
    local r=0
    timed golangci-lint group_golint || r=1
    timed go-dupl tools/check-go-dupl.sh || r=1
    timed release-bench tools/check-release-bench.sh || r=1
    timed layers gotest ./internal/layers || r=1
    return "$r"
}

group_files() {
    needs_node file || return 1
    local r=0 pretty
    # The tools' own tests. These read Go, the contract or .gitattributes, so every change runs them.
    timed 'tree tests' quiet python3 -m unittest tools/test_check_hl_commands.py tools/test_go_modules.py tools/test_cluster_reach.py tools/test_merge_drivers.py || r=1
    if reaches '^(tools|\.github)/'; then
        timed 'tools unit tests' quiet python3 -m unittest tools/test_pr_checks.py tools/test_app.py tools/test_leakcheck.py tools/test_checkgate.py tools/test_gocache_prune.py tools/test_check_guard.py tools/test_handoff_check.py tools/test_release_notes.py tools/test_localrefs.py tools/test_go_schema.py tools/test_check_passed.py || r=1
        timed 'bench tests' quiet node --test tools/bench/*.test.mjs || r=1
    fi
    timed 'hl commands' python3 tools/check_hl_commands.py || r=1
    timed layer-watch node tools/layer-watch.mjs || r=1
    [ -n "$base" ] || return "$r"
    timed pr-checks python3 tools/pr_checks.py files "$base" || r=1
    # Before the push: a commit not by the account gh pushes as. CI reads its event's account instead (commit-identity.yml, pr-rules.yml).
    # The quick checks leave it to the push: it asks GitHub, and a session that cannot would be refused its handoff.
    [ -n "${GITHUB_ACTIONS:-}$quick" ] || python3 tools/localrefs.py authors "$base..HEAD" || r=1
    # Nor one without its Release-note line; CI reads the pushed range instead (commit-identity.yml).
    [ -n "${GITHUB_ACTIONS:-}" ] || python3 tools/release_notes.py --check "$base..HEAD" || r=1
    pretty="$(git diff --name-only --no-renames --diff-filter=AM "$base...HEAD" |
        grep -E '^((packages|apps|web)/.*\.(ts|tsx|js|mjs|json|css)|[^/]*\.json)$')"
    [ -z "$pretty" ] || timed prettier xargs pnpm exec prettier --check <<< "$pretty" || r=1
    return "$r"
}

# The Go modules the change needs tested (tools/go-modules.py says which and why), one directory under go/ a line; every module with
# no base or CHECK_FULL=1.
go_modules() {
    if [ -z "$base" ]; then tools/go-modules.py --all "there is no base to compare with"
    elif [ -n "${CHECK_FULL:-}" ]; then tools/go-modules.py --all "CHECK_FULL=1"
    else printf '%s\n' "$changed" | tools/go-modules.py -; fi
}

group_go() {
    local pkgs mods m
    mods="$(go_modules)" || return 1
    if [ -n "$shard" ]; then
        m=.
        [ ! -f "go/$shard/go.mod" ] || m="$shard" # a nested module's shard is named after it; the daemon's are not
        grep -qxF "$m" <<< "$mods" || { echo "shard $shard: its module is not selected, nothing to test" >&2; return 0; }
        pkgs="$(tools/go-shard.sh "$shard")" && [ -n "$pkgs" ] || { echo "no packages for shard $shard" >&2; return 1; }
    else
        pkgs="$(tools/go-affected.py $changed)" || pkgs=ALL
        [ -z "${CHECK_FULL:-}" ] || pkgs=ALL
        if [ "$pkgs" = ALL ]; then
            pkgs=""
            for m in $mods; do if [ "$m" = . ]; then pkgs="$pkgs ./..."; else pkgs="$pkgs ./$m/..."; fi; done
            [ -n "$pkgs" ] || { echo "no Go module is selected: nothing to test" >&2; return 0; }
        fi
    fi
    # A local run with no group leaves out the cluster tests (a long run) for a change that reaches no code that runs between machines
    # (tools/cluster-reach.py); CI, a named group and CHECK_FULL=1 always run them.
    if [ -z "$group$shard${GITHUB_ACTIONS:-}${CHECK_FULL:-}" ] && grep -qxF ./internal/clustertest <<< "$pkgs"; then
        # shellcheck disable=SC2086
        tools/cluster-reach.py $changed >&2 || pkgs="$(grep -vxF ./internal/clustertest <<< "$pkgs")"
    fi
    local r=0
    [ -z "$pkgs" ] || gotest $pkgs || r=1
    return "$r"
}

# golangci-lint on the packages the change touches, holding only its own lines (go/.golangci.yml).
group_golint() { [ -z "$base" ] || heavy tools/check-go-lint.sh "$base"; }

group_contract() {
    local r=0
    python3 contract/generate.py --check || r=1
    # -count=1: the files it reads are outside the go module, so the test cache would not see them change.
    heavy go -C go test -count=1 ./internal/settingsreg -run '^TestSettingsFilesAreCurrent$' || r=1
    python3 contract/test_generate_app.py || r=1
    python3 contract/test_conformance_keys.py || r=1
    python3 tools/go_schema.py --check || r=1
    gotest --gates || r=1
    return "$r"
}

group_fakes() {
    gotest --fakes || return 1
    gotest -tags=bench,fakes ./internal/benchnet || return 1
    gotest -tags=bench,fakes -run 'TestBench|TestOfflineBench|TestEveryVerbHasAUsage' ./internal/daemon ./internal/runner ./cmd/hl
}

# This tree's master with a runner on the newest release (tools/skew.sh): CI runs it on each push to main, and only when asked.
group_skew() {
    if [ -n "${GITHUB_ACTIONS:-}" ]; then tools/leakcheck.py run --dir "$RUNNER_TEMP/hlc" tools/skew.sh
    else tools/skew.sh; fi
}

# The app on a scratch home through a follow restart, a quit and a kill -9. Not a CI job: it needs a Mac.
group_smoke() { [ "$(uname -s)" = Darwin ] || { echo "tools/check.sh: app-smoke needs a Mac" >&2; return 1; }; node tools/app-smoke.mjs; }

# Only what the change adds: <base>..HEAD; a first push has no base, so the head commit alone.
group_secrets() {
    local version=8.30.1 sha256=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb  # gitleaks_<version>_checksums.txt, linux_x64
    local bin range tmp f
    bin="$(command -v gitleaks)" || {
        [ "$(uname -sm)" = "Linux x86_64" ] || { echo "tools/check.sh: gitleaks is not installed: brew install gitleaks" >&2; return 1; }
        # The release binary, pinned and checked: gitleaks-action needs a paid licence for an organisation's repository.
        tmp="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"; f="gitleaks_${version}_linux_x64.tar.gz"
        curl -sSfL -o "$tmp/$f" "https://github.com/gitleaks/gitleaks/releases/download/v$version/$f" &&
            echo "$sha256  $tmp/$f" | sha256sum -c - && tar -xzf "$tmp/$f" -C "$tmp" gitleaks || return 1
        bin="$tmp/gitleaks"
    }
    if [ -n "$base" ]; then range="$base..HEAD"; else range="-1 HEAD"; fi
    "$bin" git --no-banner --redact --log-opts="$range" .
}

# The long groups of a local run, the app suite beside the Go groups (they share nothing), in the one slot checkgate gives: each side
# keeps its output apart, and the logs are printed in order (apps, contract, go, fakes) once both end. long_failed names the failed groups.
long_side_by_side() {
    local dir name rc
    dir="$(mktemp -d "${TMPDIR:-/tmp}/check-long.XXXXXX")" || { long_failed="apps contract go fakes"; return; }
    export dir apps kind base changed group shard
    export -f want heavy gotest needs_node group_apps group_contract group_go group_fakes go_modules
    heavy bash -c '
        ( group_apps >"$dir/apps.log" 2>&1; echo $? >"$dir/apps.rc" ) &
        for name in contract go fakes; do
            ( "group_$name" >"$dir/$name.log" 2>&1; echo $? >"$dir/$name.rc" )
        done
        wait'
    long_failed=""
    for name in apps contract go fakes; do
        [ -s "$dir/$name.log" ] && { echo "== $name ==" >&2; cat "$dir/$name.log" >&2; }
        [ "$(cat "$dir/$name.rc" 2>/dev/null || echo 1)" = 0 ] || long_failed="$long_failed $name"
    done
    rm -rf "$dir"
}

if golike; then
    if [ -z "${GITHUB_ACTIONS:-}" ]; then
        run="$(tools/leakcheck.py begin "$$")" || exit 1
        export TMPDIR="$run/tmp/" TMUX_TMPDIR="$run"
        # Stopped by a signal, the run still says what it left and takes its directory with it, once the step it was in has ended.
        stopped() { trap - INT TERM HUP; tools/leakcheck.py end --interrupted "$run"; exit "$1"; }
        trap 'stopped 130' INT; trap 'stopped 143' TERM; trap 'stopped 129' HUP
    fi
fi
if [ "$kind" = none ]; then echo "nothing changed against $base: no tests to run" >&2; fi
want secrets && { group_secrets || fail secrets; }
if [ "$group" = app-smoke ] || { [ -z "$group$quick" ] && [ -z "${GITHUB_ACTIONS:-}" ] && [ "$(uname -s)" = Darwin ] &&
    grep -qE '^apps/electron/src/(main|owner|own|follow|follow-app|leftovers|relaunch|window-place)\.ts$|^apps/electron/(launch|build)\.ts$|^tools/app-smoke\.mjs$' <<< "$changed"; }; then
    group_smoke || fail app-smoke
fi
want files && { group_files || fail files; }
if [ -z "$group" ] && [ -z "${GITHUB_ACTIONS:-}" ] && [ -z "${CHECK_ALL:-}" ] && [ "$kind" = go ] && [ ${#failed[@]} = 0 ]; then
    timed eslint quick_lint || fail apps
    [ "$apps" != turbo ] || timed dupes tools/dupes.sh || fail apps
    [ ${#failed[@]} != 0 ] || quick_go || fail go
fi
if [ -n "$quick" ]; then :
elif [ ${#failed[@]} != 0 ] && [ -z "$group" ] && [ -z "${CHECK_ALL:-}" ]; then
    echo "check.sh: a quick check failed: the long suites are not run (CHECK_ALL=1 runs them anyway)" >&2
else
    if [ "$kind" = go ] && [ -z "$group" ] && [ -z "${GITHUB_ACTIONS:-}" ] && [ -z "${CHECK_GATE_HELD:-}" ]; then
        # A local run of everything: the app suite beside the Go groups, under one slot of the gate.
        long_side_by_side
        long_groups_failed=" ${long_failed:-} "
        for name in apps contract go fakes; do case "$long_groups_failed" in *" $name "*) fail "$name" ;; esac; done
    else
    [ "$kind" = go ] && want apps && { group_apps || fail apps; }
    fi
    if [ "$kind" = docs ] && [ -z "$group" ]; then echo "documentation only: the suite is not run" >&2; fi
    # A local run with no group linted in the quick checks.
    [ "$kind" = go ] && want go-lint && [ -n "$group${CHECK_ALL:-}${GITHUB_ACTIONS:-}" ] && { group_golint || fail go-lint; }
    if [ -z "${long_groups_failed:-}" ]; then
        [ "$kind" = go ] && want contract && { group_contract || fail contract; }
        [ "$kind" = go ] && want go && { group_go || fail go; }
        [ "$kind" = go ] && want fakes && { group_fakes || fail fakes; }
    fi
    [ "$group" = skew ] && { group_skew || fail skew; }
fi
[ -n "${run:-}" ] && { tools/leakcheck.py end "$run" || fail leakcheck; }
[ ${#failed[@]} = 0 ]
