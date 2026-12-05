#!/usr/bin/env bash
# The structural merge driver (.gitattributes merge=structural; tools/git-setup.sh defines it). Git runs it from the worktree top as
#   merge-structural.sh %O %A %B %L %P %S %X %Y
# and reads the merged file from %A: exit 0 is a clean merge, non-zero a conflict with its markers left in %A.
# Git's own line merge first, so a merge that was clean stays byte for byte what it was. Only its conflict goes to mergiraf, when it is
# on PATH; what mergiraf settles is formatted as the repo formats the path (mergiraf keeps import order and line breaks gofmt and
# prettier change), and a format that fails leaves it as it is.
base=$1 ours=$2 theirs=$3 size=$4 path=$5 lbase=$6 lours=$7 ltheirs=$8

git merge-file --marker-size="$size" -L "$lours" -L "$lbase" -L "$ltheirs" -p "$ours" "$base" "$theirs" >"$ours.line"
rc=$?
if [ "$rc" -eq 0 ] || ! command -v mergiraf >/dev/null; then
    cat "$ours.line" >"$ours"
    rm -f "$ours.line"
    [ "$rc" -eq 0 ] || exit 1
    exit 0
fi
mergiraf merge --git "$base" "$ours" "$theirs" -s "$lbase" -x "$lours" -y "$ltheirs" -p "$path" -l "$size"
rc=$?
if [ "$rc" -ne 0 ]; then
    cat "$ours.line" >"$ours"
    rm -f "$ours.line"
    exit 1
fi
rm -f "$ours.line"

format() {
    local out
    out=$(mktemp) || return
    if "$@" <"$ours" >"$out" 2>/dev/null; then
        cat "$out" >"$ours"
    fi
    rm -f "$out"
}

# lint-staged.config.mjs's pretty: the files the pre-commit hook and check.sh run prettier on.
pretty='^((packages|apps|web)/.*\.(ts|tsx|js|mjs|json|css)|[^/]*\.json)$'
case "$path" in
*.go) command -v gofmt >/dev/null && format gofmt ;;
*) [[ "$path" =~ $pretty ]] && [ -x node_modules/.bin/prettier ] && format node_modules/.bin/prettier --stdin-filepath "$path" ;;
esac
exit 0
