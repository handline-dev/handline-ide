#!/usr/bin/env bash
# The quick Go checks of a commit (tools/githooks/pre-commit): format and lint of the staged lines, and the package layer and size
# tests. They run on a copy of the index, so an unstaged edit neither passes nor fails a commit. It takes no slot of the machine's
# check gate (tools/checkgate.py): a commit does not wait for another worktree's full check.
top="$(git rev-parse --show-toplevel)" || exit 1
git -C "$top" diff --cached --quiet -- go tools/golint tools/layer-watch.json && exit 0
if ! command -v go >/dev/null; then
    echo "pre-commit: no go here: the staged Go files are not checked here (check.sh and CI still check them)" >&2
    exit 0
fi
. "$top/tools/go-env.sh"
gitdir="$(git rev-parse --absolute-git-dir)" index="$(git rev-parse --path-format=absolute --git-path index)" || exit 1
# One folder per worktree, the same each time, so the linter's cache holds from commit to commit.
id="$(printf '%s' "$top" | git hash-object --stdin)" && [ -n "$id" ] || exit 1
copy="$(dirname "$(go env GOCACHE)")/handline-staged/${id:0:12}"
rm -rf "$copy" && mkdir -p "$copy/tree" || exit 1
trap 'rm -rf "$copy"' EXIT
# The scripts below run git in the copy: they get an index of their own, so nothing they refresh reaches the one being committed.
cp "$index" "$copy/index" || exit 1
export GIT_DIR="$gitdir" GIT_INDEX_FILE="$copy/index" GIT_WORK_TREE="$copy/tree"
git checkout-index --all --prefix="$copy/tree/" || exit 1
rc=0
# A step's output only when it fails.
quiet() { local out; out="$("$@" 2>&1)" || { printf '%s\n' "$out" >&2; rc=1; }; }
quiet "$copy/tree/tools/check-go-lint.sh" HEAD
quiet "$copy/tree/tools/test-go.sh" ./internal/layers
exit "$rc"
