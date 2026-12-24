#!/usr/bin/env bash
# Check a build from ffmpeg/build.sh: it's LGPL with nothing GPL or nonfree in it,
# it converts generated tones through every format the toolkit writes, it reads
# every format in ffmpeg/testdata (made with a full ffmpeg, since ours can't write
# them), and it carries cover art across (D4, D24).
#
# Usage: ffmpeg/smoke-test.sh BINDIR   (the folder holding ffmpeg and ffprobe)
set -euo pipefail

bin=${1:?usage: smoke-test.sh BINDIR}
testdata=$(cd "$(dirname "$0")" && pwd)/testdata
exe=""
[[ -f $bin/ffmpeg.exe ]] && exe=.exe
ff=$bin/ffmpeg$exe
fp=$bin/ffprobe$exe
tmp=$(mktemp -d "${TMPDIR:-/tmp}/ffsmoke.XXXXXX")
# Under macOS's bash 3.2 an expansion error exits 0 with an EXIT trap, so the
# trap fails the run unless it reached the end.
trap 'rm -rf "$tmp"; [[ -n ${finished:-} ]] || exit 1' EXIT
fails=0

check() { # check <description> <command...>
  local desc=$1
  shift
  if "$@" >"$tmp/out" 2>&1; then
    echo "ok:   $desc"
  else
    echo "FAIL: $desc"
    sed 's/^/      /' "$tmp/out" | tail -5
    fails=$((fails + 1))
  fi
}

# Run ffmpeg/ffprobe quietly; Windows builds print CRLF, so strip \r.
ffq() { "$ff" -hide_banner -loglevel error -nostdin -y "$@"; }
probe() { "$fp" -v error -of default=nw=1:nk=1 "$@" | tr -d '\r'; }

# --- licence ---
# The text wraps: LGPL builds say "GNU Lesser General Public" + "License ... version
# 2.1", GPL builds "GNU General Public License".
licence() {
  local t
  t=$("$ff" -hide_banner -L | tr -d '\r' | tr '\n' ' ')
  [[ $t == *"GNU Lesser General Public License"*"version 2.1"* && $t != *"GNU General Public License"* ]]
}
# Capture first, then match: "! prog | grep" would pass if prog couldn't run.
not_gpl() {
  local t
  t=$("$ff" -hide_banner -buildconf) || return 1
  ! grep -qE -- '--enable-(gpl|nonfree|version3)' <<<"$t"
}
check "licence is the LGPL" licence
check "configured without GPL, nonfree or version3" not_gpl
check "ffprobe runs" "$fp" -hide_banner -version

# --- encode a 2-second 24-bit 96 kHz stereo tone into each output format ---
ffq -f lavfi -i "sine=frequency=440:sample_rate=96000:duration=2" -ac 2 -c:a pcm_s24le "$tmp/src.wav" || true # checked next
check "make a hi-res source" test -s "$tmp/src.wav"
check "WAV CD quality (16-bit 44.1k, dithered)" \
  ffq -i "$tmp/src.wav" -af aresample=44100:dither_method=triangular -c:a pcm_s16le "$tmp/cd.wav"
check "FLAC" ffq -i "$tmp/src.wav" -c:a flac "$tmp/a.flac"
check "ALAC in M4A" ffq -i "$tmp/src.wav" -c:a alac "$tmp/a.m4a"
check "AAC in M4A" ffq -i "$tmp/src.wav" -c:a aac -b:a 256k "$tmp/aac.m4a"
check "MP3 320k (LAME)" ffq -i "$tmp/src.wav" -ar 44100 -c:a libmp3lame -b:a 320k "$tmp/a.mp3"
check "MP3 V0 (LAME)" ffq -i "$tmp/src.wav" -ar 44100 -c:a libmp3lame -q:a 0 "$tmp/v0.mp3"

# --- tags survive into the MP3, as the JB7 copy needs ---
check "tags written" ffq -i "$tmp/src.wav" -metadata artist="Test Artist" -metadata title="Tést Títle" \
  -metadata album="Album" -metadata track=3 -ar 44100 -c:a libmp3lame -b:a 128k "$tmp/tags.mp3"
tag() { [[ $(probe -show_entries format_tags="$1" "$tmp/tags.mp3") == "$2" ]]; }
check "artist tag read back" tag artist "Test Artist"
check "non-ASCII title read back" tag title "Tést Títle"
check "track tag read back" tag track 3

# --- probe and decode each file back ---
is() { [[ $(probe -select_streams a:0 -show_entries stream="$2" "$1") == "$3" ]]; }
check "CD WAV is pcm_s16le" is "$tmp/cd.wav" codec_name pcm_s16le
check "CD WAV is 44100 Hz" is "$tmp/cd.wav" sample_rate 44100
check "FLAC keeps 96 kHz" is "$tmp/a.flac" sample_rate 96000
check "M4A holds ALAC" is "$tmp/a.m4a" codec_name alac
check "M4A holds AAC" is "$tmp/aac.m4a" codec_name aac
check "MP3 is mp3" is "$tmp/a.mp3" codec_name mp3
check "MP3 is stereo" is "$tmp/a.mp3" channels 2
for f in cd.wav a.flac a.m4a aac.m4a a.mp3 v0.mp3; do
  check "decode $f" ffq -i "$tmp/$f" -f null -
done
dur() { awk -v d="$(probe -show_entries format=duration "$1")" 'BEGIN { exit !(d > 1.9 && d < 2.2) }'; }
check "MP3 duration about 2 s" dur "$tmp/a.mp3"
check "loudness measurement (ebur128)" ffq -i "$tmp/cd.wav" -af ebur128 -f null -
# The JB7's own WAVs have a plain 44-byte header: no metadata chunks (D19).
check "plain 44-byte WAV header" ffq -i "$tmp/src.wav" -map 0:a -map_metadata -1 -fflags +bitexact \
  -af aresample=44100:dither_method=triangular -c:a pcm_s16le "$tmp/plain.wav"
header44() { [[ $(od -An -c -j 36 -N 4 "$tmp/plain.wav" | tr -d ' ') == data ]]; }
check "...with the data chunk at byte 36" header44

# --- every input format in testdata decodes ---
for f in "$testdata"/*; do
  case $f in *.jpg | *.png) continue ;; esac
  check "read $(basename "$f")" ffq -i "$f" -map 0:a -f null -
done

# --- cover art survives into MP3 and M4A (it needs decoding for its size) ---
art() { # art <file>: has an attached picture with a real width
  local w
  w=$(probe -select_streams v -show_entries stream=width "$1" | head -1)
  [[ $w =~ ^[0-9]+$ ]] && ((w > 0))
}
for f in "$testdata"/*-art.*; do
  b=$(basename "$f")
  check "art: $b to MP3" ffq -i "$f" -map 0 -c:a libmp3lame -b:a 128k -c:v copy -id3v2_version 3 "$tmp/$b.mp3"
  check "art: $b to MP3 keeps the picture" art "$tmp/$b.mp3"
  check "art: $b to M4A" ffq -i "$f" -map 0 -c:a aac -b:a 128k -c:v copy -disposition:v attached_pic "$tmp/$b.m4a"
  check "art: $b to M4A keeps the picture" art "$tmp/$b.m4a"
done
check "art: a separate cover.jpg" ffq -i "$tmp/src.wav" -i "$testdata/cover.jpg" -map 0:a -map 1 \
  -ar 44100 -c:a libmp3lame -b:a 128k -c:v copy -id3v2_version 3 "$tmp/cover.mp3"
check "art: ...is in the MP3" art "$tmp/cover.mp3"

# --- things that must NOT be in the build ---
hasnt() {
  local t
  t=$("$ff" -hide_banner "$1" | tr -d '\r') || return 1
  ! grep -qE "$2" <<<"$t"
}
check "no video encoders" hasnt -encoders '^ V[.A-Z]{5} [a-z0-9_]'
check "no network protocols" hasnt -protocols '^ *(https?|tcp|udp|rtmp)$'
check "no libfdk_aac (nonfree)" hasnt -encoders 'libfdk'

finished=1
if [[ $fails -gt 0 ]]; then
  echo "$fails smoke test(s) failed"
  exit 1
fi
echo "all smoke tests passed"
