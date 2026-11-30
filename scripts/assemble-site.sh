#!/usr/bin/env bash
set -euo pipefail

repository="${REVIEWER_REPOSITORY:-$PWD}"
site_root="${SITE_ROOT:-$repository/site}"
temporary="$(mktemp -d)"
worktrees=()
cd "$repository"

cleanup() {
  for worktree in "${worktrees[@]}"; do
    git -C "$repository" worktree remove --force "$worktree" \
      >/dev/null 2>&1 || true
  done
  rm -rf "$temporary"
}
trap cleanup EXIT

git -C "$repository" fetch --quiet origin \
  '+refs/heads/rss/*:refs/remotes/origin/rss/*'

mapfile -t refs < <(
  git -C "$repository" for-each-ref \
    --format='%(refname)' \
    refs/remotes/origin/rss
)
if [[ "${#refs[@]}" -eq 0 ]]; then
  printf 'No rss/* branches found.\n' >&2
  exit 1
fi

generator="$temporary/build-site-content"
go build -trimpath -o "$generator" ./cmd/build-site-content
sources=()
for ref in "${refs[@]}"; do
  branch="${ref#refs/remotes/origin/}"
  safe_branch="${branch//\//-}"
  worktree="$temporary/$safe_branch"
  git -C "$repository" worktree add --quiet --detach "$worktree" "$ref"
  worktrees+=("$worktree")
  sources+=(--source "$branch=$worktree")
done

"$generator" --site-root "$site_root" "${sources[@]}"
