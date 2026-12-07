#!/usr/bin/env bash
# Lists Go packages touched since the fork base, including uncommitted and untracked files.
set -euo pipefail

base="$1"
shift
dirs=$(
  {
    git diff --name-only "${base}" -- '*.go'
    git ls-files --others --exclude-standard -- '*.go'
  } | grep -v '^test/' | xargs -r -n1 dirname | sort -u | while read -r dir; do
    [ -d "${dir}" ] && echo "./${dir}"
  done
)
[ -n "${dirs}" ] || exit 0
# shellcheck disable=SC2086
go list -e "$@" -f '{{if and (not .Error) (or .GoFiles .TestGoFiles .XTestGoFiles)}}{{.ImportPath}}{{end}}' ${dirs}
