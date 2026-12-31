#!/usr/bin/env bash
# A workspace's handoff_check, run before work is handed to the lander: the commit handed on (HANDLINE_HANDOFF_TIP, else HEAD) merged
# with the latest main in a scratch worktree, then the quick checks of tools/check.sh. The branch and files it is run from are not
# touched. Exit 1 refuses the handoff; 125 says the check could not run. Like the commit hook, it takes no slot of the check gate.
# A GIT_DIR or GIT_INDEX_FILE of the caller's would aim the reset and clean below at the caller's own files.
unset $(git rev-parse --local-env-vars)
# Concurrent automatic cleanups in a shared clone can lose commits.
export GIT_CONFIG_COUNT=2 GIT_CONFIG_KEY_0=maintenance.auto GIT_CONFIG_VALUE_0=false GIT_CONFIG_KEY_1=gc.auto GIT_CONFIG_VALUE_1=0
top="$(git rev-parse --show-toplevel)" || exit 125
tip="$(git -C "$top" rev-parse --verify --quiet "${HANDLINE_HANDOFF_TIP:-HEAD}^{commit}")" || exit 125
# Each step says what it took, so a run past its limit shows where the time went.
since=$SECONDS
step() { echo "handoff-check: $1 took $((SECONDS - since))s" >&2; since=$SECONDS; }
git -C "$top" fetch -q origin main || echo "handoff-check: origin was not fetched: merging with the main this clone last saw" >&2
main="$(git -C "$top" rev-parse --verify --quiet origin/main)" || exit 125
step fetch
git -C "$top" merge-base --is-ancestor "$tip" "$main" && exit 0

command -v go >/dev/null || { echo "handoff-check: no go here" >&2; exit 125; }
. "$top/tools/go-env.sh"
# One scratch worktree for each agent and folder it is run from, kept, so its node_modules and the linter's cache hold from run to run.
id="$(printf '%s %s' "$top" "${HANDLINE_AGENT:-}" | git hash-object --stdin)" && [ -n "$id" ] || exit 125
scratch="$(dirname "$(go env GOCACHE)")/handline-handoff/${id:0:12}"
# The scratch worktree runs no hooks: nothing it commits leaves it.
inside() { git -C "$scratch" -c core.hooksPath=/dev/null "$@"; }
if [ ! -e "$scratch/.git" ] || ! inside rev-parse -q --verify HEAD >/dev/null 2>&1; then
    rm -rf "$scratch"
    mkdir -p "$(dirname "$scratch")" || exit 125
    git -C "$top" -c core.hooksPath=/dev/null worktree add -q -f --detach "$scratch" "$main" || exit 125
fi
# A run ended at its limit can leave the index locked; no other run uses this worktree.
rm -f "$(inside rev-parse --path-format=absolute --git-path index.lock)"
inside reset -q --hard && inside clean -qfd && inside checkout -q -f --detach "$main" || exit 125
if ! out="$(inside merge --no-ff --no-verify -m 'handoff check' -m 'Release-note: none' "$tip" 2>&1)"; then
    conflicts="$(inside diff --name-only --diff-filter=U)"
    [ -n "$conflicts" ] || { printf '%s\n' "$out" >&2; exit 125; }
    printf 'handoff-check: %s does not merge with origin/main (%s). Rebase on it. Conflicts:\n%s\n' "${tip:0:10}" "${main:0:10}" "$conflicts" >&2
    exit 1
fi

step merge
cd "$scratch" || exit 125
out="$(pnpm install --frozen-lockfile --ignore-scripts --prefer-offline 2>&1)" || { printf '%s\n' "$out" >&2; exit 125; }
step 'pnpm install'
CHECK_QUICK=1 CHECK_ALL='' exec tools/check.sh "$main"
