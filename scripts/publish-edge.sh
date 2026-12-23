#!/usr/bin/env bash
# Publish built downloads to the rolling "edge" pre-release (D23). Run by edge.yml.
#
# Usage: publish-edge.sh all|files DIR
#   all    upload DIR's files, then update the notes and move the edge tag to
#          GITHUB_SHA (creating the release and tag if they're missing)
#   files  only upload DIR's files (the macOS job, which may finish much later;
#          the release must already exist)
# Environment: GH_REPO (owner/name), GITHUB_SHA, GH_TOKEN (for gh).
set -euo pipefail

mode=${1:-}
dir=${2:-}
[[ ($mode == all || $mode == files) && -d $dir ]] || {
  echo "usage: publish-edge.sh all|files DIR" >&2
  exit 2
}
: "${GH_REPO:?}" "${GITHUB_SHA:?}"
title="Edge build (latest main)"

shopt -s nullglob
files=("$dir"/*)
# The ffmpeg source offer comes with every run: on its own it isn't a build,
# and mustn't move the tag to a commit none of whose downloads arrived.
builds=0
# (An empty "${files[@]}" is an unbound variable to bash 3.2 under set -u.)
for f in ${files[@]+"${files[@]}"}; do [[ $f == *-source.tar ]] || builds=$((builds + 1)); done
if [[ $builds -eq 0 ]]; then
  echo "::error::No builds to publish in $dir"
  exit 1
fi

# A newer push supersedes this run: never publish an older commit over it.
head=$(gh api "repos/$GH_REPO/commits/main" --jq .sha)
if [[ $head != "$GITHUB_SHA" ]]; then
  echo "main has moved on to $head; not publishing $GITHUB_SHA"
  exit 0
fi

# One checksum file per download: on a rolling release a system that didn't build
# keeps its old file, which a single SHA256SUMS would leave out.
for f in "${files[@]}"; do
  (cd "$dir" && sha256sum -- "$(basename "$f")" >"$(basename "$f").sha256")
done
files=("$dir"/*)

if [[ $mode == files ]]; then
  gh release upload edge "${files[@]}" --clobber
  echo "Published: ${files[*]}"
  exit 0
fi

# Point the edge tag at GITHUB_SHA, creating it if it was deleted.
move_tag() {
  gh api -X PATCH "repos/$GH_REPO/git/refs/tags/edge" -f sha="$GITHUB_SHA" -F force=true >/dev/null ||
    gh api -X POST "repos/$GH_REPO/git/refs" -f ref=refs/tags/edge -f sha="$GITHUB_SHA" >/dev/null
}

notes=$(printf '%s\n' \
  "Automatic build of the latest \`main\` that passed CI, for testing. Not a release." \
  "" \
  "Last published from commit ${GITHUB_SHA:0:7} on $(date -u '+%Y-%m-%d %H:%M UTC')." \
  "Each file is the newest successful build for its system; the macOS one can lag" \
  "when GitHub has no macOS machine free. \`brennan version\` shows the commit." \
  "" \
  "The builds are unsigned. Windows: choose More info, then Run anyway." \
  "macOS (13 or later): the first open is refused; then go to System Settings >" \
  "Privacy & Security and choose Open Anyway." \
  "Linux: needs glibc 2.35 or later (e.g. Ubuntu 22.04, Debian 12, Raspberry Pi OS" \
  "Bookworm) and a desktop.")

if ! gh release view edge >/dev/null 2>&1; then
  # A tag left behind by a deleted release would otherwise be reused as it is.
  move_tag
  gh release create edge --prerelease --title "$title" --notes "$notes" --verify-tag
fi
# Files first, then the notes and the tag, so the tag never points at a commit
# whose files didn't arrive.
gh release upload edge "${files[@]}" --clobber
gh release edit edge --prerelease --title "$title" --notes "$notes"
move_tag
echo "Published: ${files[*]}"
