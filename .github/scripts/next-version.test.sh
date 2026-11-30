#!/usr/bin/env sh
# Checks next-version.sh against throwaway repositories. Run from anywhere:
#   sh .github/scripts/next-version.test.sh
set -eu

script="$(cd "$(dirname "$0")" && pwd)/next-version.sh"
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
git init -q
git config user.email ci@example.com
git config user.name ci

commit() { git commit -q --allow-empty -m "$1"; }
expect() {
  want=$1; shift
  got=$(sh "$script" "$@")
  if [ "$got" != "$want" ]; then
    echo "FAIL: next-version.sh $* -> '$got', want '$want'" >&2
    exit 1
  fi
}

# No semver tag: the whole history counts, from 0.0.0.
commit "fix: a"
commit "feat: b"
commit "fix(ui): c"
expect 0.1.1
expect "" --previous

# From a tag: feat resets patch, "!" resets minor and patch, the rest bumps patch.
git tag 1.2.3
expect 1.2.3                  # HEAD is the tag itself
commit "feat(api): d"
expect 1.3.0
commit "docs: e"
expect 1.3.1
commit "refactor(core)!: f"
commit "fix: g"
expect 2.0.1
expect 1.2.3 --previous

# A BREAKING CHANGE footer is a major bump, like "!"; either spelling.
git tag 2.0.1
commit "fix: h"
git commit -q --allow-empty -m "fix: i" -m "BREAKING CHANGE: the old field is gone"
expect 3.0.0
commit "feat: j"
git commit -q --allow-empty -m "docs: k" -m "BREAKING-CHANGE: the old route is gone"
expect 4.0.0
# The words alone, not at the start of a footer line, are not a footer.
commit "fix: l mentions BREAKING CHANGE: in the subject"
expect 4.0.1

# Pre-release, prefixed and four-part tags are not releases: they are
# neither the base nor a reason to stop.
git tag 9.0.0-rc1
git tag v9.0.0
git tag 9.0.0.1
expect 4.0.1
expect 2.0.1 --previous

# The highest release merged into HEAD, not the nearest tag, and not a tag on
# a branch that was never merged.
main=$(git rev-parse --abbrev-ref HEAD)
git checkout -q -b side
commit "fix: m"
git tag 8.0.0
git checkout -q "$main"
expect 4.0.1
expect 2.0.1 --previous
git tag 6.0.0 HEAD~2   # older than 2.5.0 below, but higher
git tag 2.5.0 HEAD~1
expect 7.0.1                  # k (breaking), then l
expect 6.0.0 --previous

echo "next-version.sh: all checks passed"
