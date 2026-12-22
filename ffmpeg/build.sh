#!/usr/bin/env bash
# Build our own audio-only, LGPL-only ffmpeg and ffprobe from pinned source (D4).
#
# Usage: ffmpeg/build.sh TARGET OUTDIR
#        ffmpeg/build.sh fetch      (download and verify the sources only)
#        ffmpeg/build.sh version    (print the pinned ffmpeg version)
#        ffmpeg/build.sh source-name (the source offer's file name: the version
#                                    and a hash of this script, which pins it all)
#   TARGET: linux-x64 | linux-arm64 | windows-x64 | macos-arm64 | macos-x64 |
#           macos-universal (both macOS ones, joined with lipo)
#   Linux targets build natively on that system; windows-x64 cross-compiles on
#   Linux with mingw-w64; macOS targets build on a Mac.
# OUTDIR gets bin/ffmpeg[.exe], bin/ffprobe[.exe], the licences and BUILD-INFO.txt.
#
# Environment: JOBS (parallel make), REQUIRE_ASM=1 to fail rather than build
# without assembly when nasm is missing (CI sets it), FFMPEG_CACHE (download
# folder, default ffmpeg/.cache).
set -euo pipefail

FFMPEG_VERSION=9.1
FFMPEG_SHA256=1a4d394ae63d190a526cd052eb4415c156b5c5e2df37efab41a7de0b8fde2433
LAME_VERSION=3.100
LAME_SHA256=ddfe36cab873794038ae2c1210557ad34857a4b6bdc515785d1da9e175b1da1e
ZLIB_VERSION=1.4 # for PNG cover art and compressed MP4 headers
ZLIB_SHA256=02dd159783677a749c04adbdd02b55b8a2bcc7e054f51b76b549199a916ad584
MACOS_MIN=13.0 # matches the app (scripts/package.sh)

FFMPEG_URL=https://ffmpeg.org/releases/ffmpeg-$FFMPEG_VERSION.tar.xz
LAME_URL=https://downloads.sourceforge.net/project/lame/lame/$LAME_VERSION/lame-$LAME_VERSION.tar.gz
ZLIB_URL=https://github.com/madler/zlib/releases/download/v$ZLIB_VERSION/zlib-$ZLIB_VERSION.tar.gz

# What the toolkit needs, and nothing else (plan §3.3). Reading: WAV, AIFF, FLAC,
# ALAC and AAC (M4A), MP3, Ogg Vorbis and Opus, WMA, Monkey's Audio, WavPack, and
# Matroska audio. Writing: WAV, FLAC, ALAC/AAC in M4A, MP3 (LAME). Cover art
# (JPEG, PNG, BMP) is decoded only so it can be copied: the muxers need its size.
# A separate cover.jpg or .png can be read too. The sine and
# anullsrc sources (through the lavfi input) let tests generate tones with our own
# build.
DEMUXERS=wav,w64,aiff,flac,mov,mp3,aac,ogg,asf,ape,wv,matroska,caf,image2,image_jpeg_pipe,image_png_pipe
DECODERS=pcm_s8,pcm_u8,pcm_s16le,pcm_s16le_planar,pcm_s24le,pcm_s32le,pcm_s64le,pcm_f32le,pcm_f64le,pcm_s16be,pcm_s24be,pcm_s32be,pcm_f32be,pcm_f64be,pcm_alaw,pcm_mulaw,flac,alac,aac,aac_latm,mp3,mp3float,mp2,mp2float,vorbis,opus,wmav1,wmav2,wmapro,wmalossless,ape,wavpack,mjpeg,png,bmp
ENCODERS=pcm_s16le,pcm_s24le,flac,alac,aac,libmp3lame
MUXERS=wav,flac,mp3,ipod,mp4,null
PARSERS=aac,aac_latm,flac,mpegaudio,vorbis,opus,mjpeg,png
FILTERS=aresample,aformat,anull,atrim,volume,sine,anullsrc,abuffer,abuffersink,ebur128
PROTOCOLS=file,pipe

target=${1:-}
out=${2:-}
if [[ $target == version ]]; then
  echo "$FFMPEG_VERSION"
  exit 0
fi
if [[ $target == source-name ]]; then
  h=$(if command -v sha256sum >/dev/null; then sha256sum "$0"; else shasum -a 256 "$0"; fi)
  echo "ffmpeg-$FFMPEG_VERSION-${h:0:8}-source.tar"
  exit 0
fi
[[ -n $target && ( -n $out || $target == fetch ) ]] || {
  sed -n '3,13p' "$0" >&2
  exit 2
}

case $target in
fetch | linux-x64 | linux-arm64 | windows-x64 | macos-arm64 | macos-x64 | macos-universal) ;;
*)
  echo "build: unknown target $target" >&2
  exit 2
  ;;
esac

here=$(cd "$(dirname "$0")" && pwd)
cache=${FFMPEG_CACHE:-$here/.cache}
jobs=${JOBS:-$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)}
mkdir -p "$cache"

sha256() { if command -v sha256sum >/dev/null; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1; }

fetch() { # fetch <url> <sha256>: download once into the cache and verify
  local url=$1 want=$2 f
  f=$cache/$(basename "$url")
  if [[ ! -f $f ]]; then
    curl -sSfL --proto =https --proto-redir =https --retry 3 -o "$f.part" "$url"
    mv "$f.part" "$f"
  fi
  local got
  got=$(sha256 "$f")
  if [[ $got != "$want" ]]; then
    echo "build: checksum mismatch for $f: got $got, want $want (deleted it; a retry downloads it again)" >&2
    rm -f "$f"
    exit 1
  fi
  printf '%s' "$f"
}

if [[ $target == macos-universal ]]; then
  mkdir -p "$out"
  out=$(cd "$out" && pwd)
  "$0" macos-arm64 "$out/arm64"
  "$0" macos-x64 "$out/x64"
  mkdir -p "$out/bin"
  for p in ffmpeg ffprobe; do
    lipo -create -output "$out/bin/$p" "$out/arm64/bin/$p" "$out/x64/bin/$p"
  done
  for f in COPYING.LGPLv2.1.txt FFMPEG-LICENSE.md LAME-COPYING.txt ZLIB-LICENSE.txt; do
    cp "$out/arm64/$f" "$out/"
  done
  { echo "macos-universal: macos-arm64 and macos-x64 joined with lipo"; echo
    cat "$out/arm64/BUILD-INFO.txt"; echo; cat "$out/x64/BUILD-INFO.txt"; } >"$out/BUILD-INFO.txt"
  rm -rf "$out/arm64" "$out/x64"
  echo "built $out (universal)"
  exit 0
fi

ffmpeg_tar=$(fetch "$FFMPEG_URL" "$FFMPEG_SHA256")
lame_tar=$(fetch "$LAME_URL" "$LAME_SHA256")
zlib_tar=$(fetch "$ZLIB_URL" "$ZLIB_SHA256")
if [[ $target == fetch ]]; then
  printf '%s\n' "$ffmpeg_tar" "$lame_tar" "$zlib_tar"
  exit 0
fi
mkdir -p "$out"
out=$(cd "$out" && pwd)

work=$(mktemp -d "${TMPDIR:-/tmp}/ffbuild.XXXXXX")
trap 'rm -rf "$work"' EXIT
prefix=$work/prefix
mkdir -p "$prefix"
tar -xJf "$ffmpeg_tar" -C "$work"
tar -xzf "$lame_tar" -C "$work"
tar -xzf "$zlib_tar" -C "$work"

cflags="-O2"
lame_host=()
ff=(--prefix="$prefix" --pkg-config-flags=--static)
exe=""
case $target in
linux-x64 | linux-arm64)
  ff+=(--enable-pthreads)
  ;;
windows-x64)
  cross=x86_64-w64-mingw32
  lame_host=("--host=$cross")
  export CC=$cross-gcc AR=$cross-ar RANLIB=$cross-ranlib
  ff+=(--enable-cross-compile --target-os=mingw32 --arch=x86_64 "--cross-prefix=$cross-"
    --enable-w32threads --extra-ldflags=-static)
  exe=.exe
  ;;
macos-arm64 | macos-x64)
  arch=arm64
  [[ $target == macos-x64 ]] && arch=x86_64
  cflags="-O2 -arch $arch -mmacosx-version-min=$MACOS_MIN"
  lame_host=(--host=x86_64-apple-darwin)
  [[ $arch == arm64 ]] && lame_host=(--host=aarch64-apple-darwin) # LAME's config.sub predates "arm64"
  export MACOSX_DEPLOYMENT_TARGET=$MACOS_MIN
  ff+=(--enable-pthreads --enable-cross-compile --target-os=darwin --arch="$arch"
    --extra-ldflags="-arch $arch -mmacosx-version-min=$MACOS_MIN")
  ;;
esac

if [[ $target == *x64 && $target != macos-arm64 ]] && ! command -v nasm >/dev/null; then
  if [[ ${REQUIRE_ASM:-} == 1 ]]; then
    echo "build: nasm is required (REQUIRE_ASM=1)" >&2
    exit 1
  fi
  echo "build: nasm not found; building without x86 assembly (slower)" >&2
  ff+=(--disable-x86asm)
fi

# zlib, static: compiled straight from its sources, the same way on every target.
(
  cd "$work/zlib-$ZLIB_VERSION" || exit 1
  for c in adler32 compress crc32 deflate gzclose gzlib gzread gzwrite infback inffast inflate inftrees trees uncompr zutil; do
    # shellcheck disable=SC2086 # cflags is several flags, meant to split
    ${CC:-cc} $cflags -DHAVE_UNISTD_H -c "$c.c" -o "$c.o" || exit 1
  done
  ${AR:-ar} rcs libz.a ./*.o || exit 1
  mkdir -p "$prefix/lib" "$prefix/include" && cp libz.a "$prefix/lib/" && cp zlib.h zconf.h "$prefix/include/"
) >"$work/zlib.log" 2>&1 || {
  tail -40 "$work/zlib.log" >&2
  exit 1
}

# LAME, static, library only. (Each step checks for itself: bash ignores set -e
# inside a subshell that is followed by ||.)
(
  cd "$work/lame-$LAME_VERSION" || exit 1
  CFLAGS="$cflags" ./configure --prefix="$prefix" "${lame_host[@]}" \
    --disable-shared --enable-static --disable-frontend --disable-decoder \
    --disable-gtktest --disable-dependency-tracking >"$work/lame-configure.log" 2>&1 || exit 1
  make -j"$jobs" >"$work/lame-make.log" 2>&1 || exit 1
  make install >/dev/null 2>&1 || exit 1
) || {
  tail -40 "$work"/lame-*.log >&2
  exit 1
}

# ffmpeg: everything off, then only what's listed above. No GPL, no nonfree, no
# autodetected system libraries, no network.
config=(
  --disable-everything --disable-autodetect --disable-network --disable-doc
  --disable-ffplay --disable-swscale
  --disable-gpl --disable-nonfree --disable-debug
  --enable-static --disable-shared
  --enable-ffmpeg --enable-ffprobe
  --enable-avcodec --enable-avformat --enable-avfilter --enable-swresample
  --enable-avdevice --enable-indev=lavfi
  --enable-libmp3lame --enable-zlib
  "--enable-demuxer=$DEMUXERS" "--enable-decoder=$DECODERS" "--enable-encoder=$ENCODERS"
  "--enable-muxer=$MUXERS" "--enable-parser=$PARSERS" "--enable-filter=$FILTERS"
  "--enable-protocol=$PROTOCOLS"
  --extra-cflags="$cflags -I$prefix/include" --extra-ldflags="-L$prefix/lib"
  "${ff[@]}"
)
(
  cd "$work/ffmpeg-$FFMPEG_VERSION" || exit 1
  ./configure "${config[@]}" >"$work/ffmpeg-configure.log" 2>&1 || exit 1
  make -j"$jobs" >"$work/ffmpeg-make.log" 2>&1 || exit 1
) || {
  tail -60 "$work"/ffmpeg-*.log >&2
  exit 1
}

src=$work/ffmpeg-$FFMPEG_VERSION
mkdir -p "$out/bin"
cp "$src/ffmpeg$exe" "$src/ffprobe$exe" "$out/bin/"
cp "$src/COPYING.LGPLv2.1" "$out/COPYING.LGPLv2.1.txt"
cp "$src/LICENSE.md" "$out/FFMPEG-LICENSE.md"
cp "$work/lame-$LAME_VERSION/COPYING" "$out/LAME-COPYING.txt"
cp "$work/zlib-$ZLIB_VERSION/LICENSE" "$out/ZLIB-LICENSE.txt"
{
  echo "ffmpeg $FFMPEG_VERSION ($FFMPEG_URL, sha256 $FFMPEG_SHA256)"
  echo "LAME $LAME_VERSION ($LAME_URL, sha256 $LAME_SHA256)"
  echo "zlib $ZLIB_VERSION ($ZLIB_URL, sha256 $ZLIB_SHA256)"
  echo "target: $target"
  echo "built with: Brennan Toolkit ffmpeg/build.sh"
  echo "configure (\$WORK is a temporary build folder):"
  printf '  %s\n' "${config[@]}" | sed "s|$work|\$WORK|g"
} >"$out/BUILD-INFO.txt"
echo "built $out ($target)"
