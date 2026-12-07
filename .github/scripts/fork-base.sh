#!/usr/bin/env bash
# Prints the commit that fork changes are measured from. CI sets UPSTREAM_TAG
# after replaying the fork onto it; locally an upstream remote is used when present.
set -euo pipefail

if [ -n "${FORK_BASE:-}" ]; then
  git rev-parse "${FORK_BASE}^{commit}"
  exit
fi
if [ -n "${UPSTREAM_TAG:-}" ]; then
  git rev-list -n 1 "${UPSTREAM_TAG}"
  exit
fi
for ref in upstream/Meta upstream/Alpha; do
  if git rev-parse -q --verify "${ref}^{commit}" >/dev/null; then
    git merge-base HEAD "${ref}"
    exit
  fi
done
echo "fork-base: no upstream ref, checking uncommitted changes only (git remote add upstream https://github.com/MetaCubeX/mihomo.git && git fetch upstream Meta)" >&2
git rev-parse HEAD
