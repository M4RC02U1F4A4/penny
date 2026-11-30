#!/usr/bin/env sh
# Computes the next semver version from the highest plain semver tag (N.N.N,
# no "v" prefix, no pre-release suffix) merged into HEAD, applying every later
# commit in chronological order:
#   - "type!:" or "type(scope)!:", or a "BREAKING CHANGE:" footer
#                                   -> major (minor and patch reset to 0)
#   - "feat:" / "feat(scope):"      -> minor (patch reset to 0)
#   - anything else                 -> patch
# Merge commits are skipped. Prints the version (e.g. 0.92.3). If HEAD is already
# tagged it prints that version unchanged (the caller decides whether to skip).
# With no semver tag at all, it walks the whole history starting from 0.0.0.
set -eu

# Tags such as 1.2.3-rc1 or v1.2.3 are not releases of this repository: the
# arithmetic below only works on N.N.N.
tag=$(git tag --merged HEAD | grep -E '^[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -n 1)
if [ -n "$tag" ]; then
  base="$tag"
  range="${tag}..HEAD"
else
  base="0.0.0"
  range="HEAD"
fi

# With --previous it prints the starting tag (empty if there is none) instead of
# the next version: the workflow uses it to know which release to diff against
# and to retag from when nothing that ends up in the images has changed.
if [ "${1:-}" = "--previous" ]; then
  echo "$tag"
  exit 0
fi

major=${base%%.*}; rest=${base#*.}
minor=${rest%%.*};  patch=${rest#*.}

if [ -n "$tag" ] && [ "$(git rev-parse "$tag^{commit}")" = "$(git rev-parse HEAD)" ]; then
  echo "$base"
  exit 0
fi

# One commit per line, oldest first.
commits="${TMPDIR:-/tmp}/commits.$$"
git rev-list --reverse --no-merges "$range" > "$commits"

while IFS= read -r commit; do
  subject=$(git log -1 --format='%s' "$commit")
  # type, optional scope, optional "!", then ":"; or a breaking-change footer
  # (Conventional Commits accepts both spellings of the token).
  if printf '%s' "$subject" | grep -Eq '^[A-Za-z]+(\([^)]*\))?!:' ||
     git log -1 --format='%b' "$commit" | grep -Eq '^BREAKING[ -]CHANGE:'; then
    major=$((major + 1)); minor=0; patch=0
  elif printf '%s' "$subject" | grep -Eiq '^feat(\([^)]*\))?:'; then
    minor=$((minor + 1)); patch=0
  else
    patch=$((patch + 1))
  fi
done < "$commits"
rm -f "$commits"

echo "${major}.${minor}.${patch}"
