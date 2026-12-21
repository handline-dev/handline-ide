#!/usr/bin/env bash
# GitHub Actions records a deployment for the exact commit Apple accepted, which can be newer than the push that started the run.
set -euo pipefail

environment=phone-testflight
task=testflight-upload

case "${1:?expected last-upload, has-changes or record-upload}" in
  last-upload)
    deployments="repos/${GITHUB_REPOSITORY:?}/deployments"
    rows="$(gh api --paginate "$deployments?environment=$environment&task=$task&per_page=100" --jq '.[] | [.id, .sha] | @tsv')"
    while IFS=$'\t' read -r id sha; do
      [ -n "$id" ] || continue
      accepted="$(gh api "$deployments/$id/statuses" --jq '[.[] | select(.state == "success")][0].created_at // empty')"
      if [ -n "$accepted" ]; then
        printf '%s\t%s\n' "$sha" "$accepted"
        break
      fi
    done <<< "$rows"
    ;;
  has-changes)
    previous="${2-}"
    if [ -z "$previous" ]; then
      echo true
      exit 0
    fi
    root="$(git rev-parse --show-toplevel)"
    workspaces="$(pnpm --filter-prod @handline/phone... list --depth -1 --parseable)"
    go_packages="$(GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go -C go list -deps \
      -f '{{with .Module}}{{if or .Main .Replace}}{{$.Dir}}{{end}}{{end}}' ./mobile/phone)"
    inputs=(package.json pnpm-workspace.yaml pnpm-lock.yaml .npmrc tools/testflight.sh
      go/go.mod go/go.sum go/go.work go/go.work.sum ':(glob)go/*/go.mod' ':(glob)go/*/go.sum'
      apps/web/public/town/agents/heads ':(glob)apps/web/public/town/agents/body/**/walk-front.png')
    while IFS= read -r dir; do
      if [[ "$dir" == "$root/"* ]]; then inputs+=("${dir#"$root"/}"); fi
    done <<< "$workspaces"$'\n'"$go_packages"
    if git diff --quiet "$previous" HEAD -- "${inputs[@]}" \
      ':(exclude,glob)**/README.md' ':(exclude,glob)**/test/**' ':(exclude,glob)**/*_test.go'; then
      echo false
    else
      status=$?
      [ "$status" -eq 1 ] || exit "$status"
      echo true
    fi
    ;;
  record-upload)
    deployments="repos/${GITHUB_REPOSITORY:?}/deployments"
    sha="$(git rev-parse HEAD)"
    id="$(gh api "$deployments" -f ref="$sha" -f task="$task" -f environment="$environment" \
      -F auto_merge=false -F 'required_contexts[]' --jq '.id')"
    [ -n "$id" ]
    for attempt in 1 2 3 4 5; do
      if gh api "$deployments/$id/statuses" -f state=success -F auto_inactive=false \
        -f log_url="${GITHUB_SERVER_URL:?}/$GITHUB_REPOSITORY/actions/runs/${GITHUB_RUN_ID:?}" >/dev/null; then
        exit 0
      fi
      sleep "$attempt"
    done
    exit 1
    ;;
  *)
    echo "expected last-upload, has-changes or record-upload" >&2
    exit 2
    ;;
esac
