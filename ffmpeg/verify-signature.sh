#!/usr/bin/env bash
# Check ffmpeg's release signature on the downloaded source (D24): accept only a
# good signature by the pinned FFmpeg release key, whatever else the key file
# holds. Run after `ffmpeg/build.sh fetch`. Needs gpg and network access.
#
# Usage: ffmpeg/verify-signature.sh
# Environment: FFMPEG_CACHE (download folder, default ffmpeg/.cache).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
# FFmpeg release signing key <ffmpeg-devel@ffmpeg.org>
FPR=FCF986EA15E6E293A5644F10B4322F04D67658D8
v=$("$here/build.sh" version)
src=${FFMPEG_CACHE:-$here/.cache}/ffmpeg-$v.tar.xz
[[ -f $src ]] || { echo "verify-signature: $src missing (run ffmpeg/build.sh fetch)" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export GNUPGHOME=$work/gnupg
mkdir -m 700 "$GNUPGHOME"
gpg --batch --quiet --import "$here/ffmpeg-release-key.asc"
# The signature is kept beside the source, so a cached source needs no download
# (an ffmpeg.org outage mustn't stop a publish); it's checked every time anyway.
sig=$src.asc
if [[ ! -s $sig ]]; then
  curl -sSfL --proto =https --retry 3 -o "$work/sig.asc" "https://ffmpeg.org/releases/ffmpeg-$v.tar.xz.asc"
  sig=$work/sig.asc
fi
status=$(gpg --batch --status-fd 1 --verify "$sig" "$src" 2>/dev/null) || true
if ! grep -qE "^\[GNUPG:\] VALIDSIG .* $FPR\$" <<<"$status"; then
  echo "verify-signature: ffmpeg-$v.tar.xz has no good signature by $FPR" >&2
  echo "$status" >&2
  exit 1
fi
[[ $sig == "$src.asc" ]] || cp "$sig" "$src.asc"
echo "ffmpeg-$v.tar.xz: good signature by $FPR"
