#!/usr/bin/env bash
set -euo pipefail

workflow_file=".github/workflows/monthly-rss-review.yml"
source_repo="groovy-sky/rsscollector"
branches_file=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --workflow)
      workflow_file="$2"
      shift 2
      ;;
    --source-repo)
      source_repo="$2"
      shift 2
      ;;
    --branches-file)
      branches_file="$2"
      shift 2
      ;;
    -h|--help)
      cat <<'EOF'
Usage: sync-monthly-branches.sh [--workflow PATH] [--source-repo OWNER/REPO|URL] [--branches-file PATH]
EOF
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      exit 2
      ;;
  esac
done

if [[ ! -f "$workflow_file" ]]; then
  echo "Workflow file not found: $workflow_file" >&2
  exit 1
fi

mapfile -t branches < <(
  if [[ -n "$branches_file" ]]; then
    sed 's/\r$//' "$branches_file" | sed '/^[[:space:]]*$/d' | LC_ALL=C sort -u
  else
    repo_url="$source_repo"
    if [[ "$repo_url" != *"://"* && "$repo_url" != /* ]]; then
      repo_url="https://github.com/${repo_url%.git}.git"
    fi
    git ls-remote --heads "$repo_url" 'refs/heads/rss/*' |
      awk '{print $2}' |
      sed 's|^refs/heads/||' |
      LC_ALL=C sort -u
  fi
)

if [[ "${#branches[@]}" -eq 0 ]]; then
  echo "No rss/* branches found in $source_repo." >&2
  exit 1
fi

for branch in "${branches[@]}"; do
  if [[ ! "$branch" =~ ^rss/[A-Za-z0-9._/-]+$ ]]; then
    echo "Unsupported branch name: $branch" >&2
    exit 1
  fi
done

tmp_branches="$(mktemp)"
tmp_output="$(mktemp)"
trap 'rm -f "$tmp_branches" "$tmp_output"' EXIT
printf '%s\n' "${branches[@]}" > "$tmp_branches"

awk -v branches_path="$tmp_branches" '
  BEGIN {
    count = 0
    while ((getline line < branches_path) > 0) {
      branches[++count] = line
    }
    close(branches_path)
    in_block = 0
    found_begin = 0
    found_end = 0
  }
  {
    eol = ""
    raw = $0
    if (sub(/\r$/, "", raw)) {
      eol = "\r"
    }
    if (raw ~ /^[[:space:]]*# BEGIN RSS BRANCH OPTIONS$/) {
      found_begin = 1
      in_block = 1
      match(raw, /^[[:space:]]*/)
      indent = substr(raw, 1, RLENGTH)
      print raw eol
      for (i = 1; i <= count; i++) {
        print indent "- " branches[i] eol
      }
      next
    }
    if (raw ~ /^[[:space:]]*# END RSS BRANCH OPTIONS$/) {
      if (!in_block) {
        print "END marker appeared before BEGIN marker" > "/dev/stderr"
        exit 1
      }
      found_end = 1
      in_block = 0
      print raw eol
      next
    }
    if (!in_block) {
      print raw eol
    }
  }
  END {
    if (!found_begin || !found_end || in_block) {
      print "Missing BEGIN/END RSS BRANCH OPTIONS markers" > "/dev/stderr"
      exit 1
    }
  }
' "$workflow_file" > "$tmp_output"

mv "$tmp_output" "$workflow_file"
printf '%s\n' "${branches[@]}"
