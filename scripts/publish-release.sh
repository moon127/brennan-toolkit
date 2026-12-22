#!/usr/bin/env bash
# Put a tagged build's downloads on a *draft* GitHub release (D25). Run by
# release.yml. The owner reads the draft and publishes it by hand: pushing a tag
# never makes a release public on its own.
#
# Usage: publish-release.sh TAG DIR      draft the release from DIR's files
#        publish-release.sh --check TAG  only check the tag (release.yml runs this
#                                        first, before spending runners on builds)
# Run from the repo, with the tags fetched.
# Environment: GH_REPO (owner/name), GITHUB_SHA (the commit the run is for), GH_TOKEN.
set -euo pipefail

check_only=
if [[ ${1:-} == --check ]]; then
  check_only=1
  shift
fi
tag=${1:-}
dir=${2:-}
[[ -n $tag && (-n $check_only || -d $dir) ]] || {
  echo "usage: publish-release.sh TAG DIR | --check TAG" >&2
  exit 2
}
: "${GH_REPO:?}" "${GITHUB_SHA:?}"

stable='^v[0-9]+\.[0-9]+\.[0-9]+$'
# vX.Y.Z, or vX.Y.Z-rc.N for a release candidate (marked as a pre-release).
if [[ ! $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[0-9]+)?$ ]]; then
  echo "::error::$tag is not a release tag (vX.Y.Z or vX.Y.Z-rc.N)"
  exit 1
fi
version=${tag#v}

# The tag must still name the commit this run built, here and on GitHub (it
# could have been moved while the builds ran).
commit=$(git rev-parse "$tag^{commit}")
remote=$(gh api "repos/$GH_REPO/commits/$tag" --jq .sha)
if [[ $commit != "$GITHUB_SHA" || $remote != "$GITHUB_SHA" ]]; then
  echo "::error::$tag names $commit here and $remote on GitHub, but this run built $GITHUB_SHA"
  exit 1
fi

# Only release what's on main: the tagged commit is main itself or behind it.
status=$(gh api "repos/$GH_REPO/compare/main...$commit" --jq .status)
if [[ $status != identical && $status != behind ]]; then
  echo "::error::$tag ($commit) isn't on main (compare status: $status)"
  exit 1
fi
if [[ -n $check_only ]]; then
  echo "$tag is a release tag for $commit, on main"
  exit 0
fi

shopt -s nullglob
files=("$dir"/*)
if [[ ${#files[@]} -eq 0 ]]; then
  echo "::error::No builds to publish in $dir"
  exit 1
fi
for f in "${files[@]}"; do
  [[ $f == *.sha256 ]] && continue
  (cd "$dir" && sha256sum -- "$(basename "$f")" >"$(basename "$f").sha256")
done
files=("$dir"/*)

# The notes: commit subjects since the previous stable release (release
# candidates and stray tags don't count). CLAUDE.md asks for subjects written for
# a reader; the owner edits the draft before publishing.
prev=$(git tag --merged "$tag^" --sort=-v:refname 2>/dev/null | grep -E "$stable" | head -1 || true)
range=$tag
[[ -n $prev ]] && range=$prev..$tag
log=$(git log --no-merges --format='- %s' "$range")
notes=$(
  echo "## What's new"
  echo
  echo "$log"
  echo
  echo "The downloads are unsigned. Windows: choose More info, then Run anyway."
  echo "macOS (13 or later): the first open is refused; then go to System Settings >"
  echo "Privacy & Security and choose Open Anyway."
  echo "Linux: needs glibc 2.35 or later (e.g. Ubuntu 22.04, Debian 12, Raspberry Pi OS"
  echo "Bookworm) and a desktop."
  if [[ -n $prev ]]; then
    echo
    echo "Changes since $prev: https://github.com/$GH_REPO/compare/$prev...$tag"
  fi
)

errors=$(mktemp)
trap 'rm -f "$errors"' EXIT
if state=$(gh release view "$tag" --json isDraft --jq .isDraft 2>"$errors"); then
  if [[ $state != true ]]; then
    echo "::error::release $tag is already published; not changing it"
    exit 1
  fi
  # A rerun: replace the draft's files (removing any this run didn't build) and notes.
  names=$(gh release view "$tag" --json assets --jq '.assets[].name')
  while IFS= read -r name; do
    [[ -z $name || -e $dir/$name ]] || gh release delete-asset "$tag" "$name" --yes
  done <<<"$names"
  gh release upload "$tag" "${files[@]}" --clobber
  gh release edit "$tag" --draft --notes "$notes"
elif grep -q "release not found" "$errors"; then
  args=(--draft --verify-tag --title "Brennan Toolkit $version" --notes "$notes")
  [[ $tag == *-rc.* ]] && args+=(--prerelease)
  gh release create "$tag" "${files[@]}" "${args[@]}"
else
  # Any other failure (network, rate limit): don't risk a second draft.
  echo "::error::couldn't check for an existing release: $(cat "$errors")"
  exit 1
fi
echo "Draft release $tag ready for the owner: ${files[*]}"
