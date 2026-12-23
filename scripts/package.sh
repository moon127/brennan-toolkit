#!/usr/bin/env bash
# Build and package Brennan Toolkit for this machine into dist/, as the edge and
# release workflows publish it (D23). Run through `make dist`, which passes the
# link flags; THIRD_PARTY_LICENSES.txt must already exist (`make licenses`).
#
#   Linux:   dist/brennan-linux-<arch>.tar.gz   brennan, ffmpeg, ffprobe, licences
#   Windows: dist/brennan-windows-<arch>.zip    Brennan Toolkit.exe, brennan.exe
#            (both with the app's icon), ffmpeg.exe, ffprobe.exe, licences
#   macOS:   dist/brennan-macos-universal.zip   Brennan Toolkit.app (Intel + Apple
#            silicon, ad-hoc signed, with ffmpeg and ffprobe inside, and its
#            icon), licences
# Every download has an ffmpeg-licenses folder too (D30).
#
# Environment: LDFLAGS (both programs), APP_LDFLAGS (the Windows app),
# APP_VERSION (for the macOS Info.plist), GO (default go), FFMPEG_DIR (our ffmpeg
# build for this system, from ffmpeg/build.sh), NO_FFMPEG=1 (package without
# ffmpeg, for trying things locally only).
set -euo pipefail

# The CFBundleShortVersionString must be numbers only: 1.2.3-dev becomes 1.2.3.
plist_version() {
  local v=${1%%[-+]*}
  [[ $v =~ ^[0-9]+(\.[0-9]+){0,2}$ ]] || v=0.0.0
  printf '%s' "$v"
}
if [[ ${1:-} == --plist-version ]]; then # for scripts/test-scripts.sh
  plist_version "${2:-}"
  exit 0
fi

GO=${GO:-go}
APP_NAME="Brennan Toolkit"

# The Windows programs' icon, as Explorer shows it (D51): go-winres puts it in a
# .syso file, which go build links into a Windows program. The icon, names and
# version only: no manifest, so nothing else about how Windows runs the app
# changes. go-winres is pinned in tools/winres (its go.sum), apart from the app.
ROOT=$(cd "$(dirname "$0")/.." && pwd)
gowinres() { # run go-winres, built for this machine whatever the build targets
  (cd "$ROOT/tools/winres" && env -u GOOS -u GOARCH "$GO" tool go-winres "$@")
}
winres() { # winres <dir> <arch> [version] [description]: write <dir>/rsrc_windows_<arch>.syso
  local dir syso icon v
  dir=$(cd "$1" && pwd)
  syso=$dir/rsrc_windows_$2.syso
  v=$(plist_version "${3:-}") # numbers only, as Windows wants them
  # go-winres only warns about an icon it can't find, so the path is checked here.
  icon=$ROOT/internal/ui/icon.png
  [[ -s $icon ]] || { echo "package: no icon at $icon" >&2; exit 1; }
  gowinres simply --arch "$2" --out "$dir/rsrc" --manifest none \
    --icon "$icon" --product-name "$APP_NAME" --file-description "${4:-$APP_NAME}" \
    --product-version "$v" --file-version "$v"
  [[ -s $syso ]] || { echo "package: go-winres made no $syso" >&2; exit 1; }
}
if [[ ${1:-} == --winres ]]; then # for scripts/test-scripts.sh
  # Not ${2:?}: bash 3.2 would exit 0 if an EXIT trap were ever set first.
  [[ ${2:-} && ${3:-} ]] || { echo "usage: package.sh --winres DIR ARCH [VERSION]" >&2; exit 1; }
  winres "$2" "$3" "${4:-}"
  exit 0
fi
if [[ ${1:-} == --gowinres ]]; then # for scripts/test-scripts.sh: go-winres itself
  shift
  gowinres "$@"
  exit 0
fi

: "${LDFLAGS?LDFLAGS must be set (run make dist)}"
: "${APP_LDFLAGS?APP_LDFLAGS must be set (run make dist)}"
: "${APP_VERSION:?APP_VERSION must be set (run make dist)}"
APP_ID=io.github.moon127.brennantoolkit
# Oldest macOS the app supports: Go 1.27's own code targets macOS 13. Without
# this, cgo code targets the build machine's macOS and the app won't open on
# anything older (D23).
MACOS_MIN=13.0

goos=$($GO env GOOS)
goarch=$($GO env GOARCH)
arch=$goarch
[[ $arch == amd64 ]] && arch=x64

for f in LICENSE THIRD_PARTY_LICENSES.txt; do
  [[ -f $f ]] || { echo "package: $f missing (run make licenses)" >&2; exit 1; }
done

# Our ffmpeg goes beside brennan, where the toolkit looks first after a
# configured one (D30). Checked before anything is built.
exe=
[[ $goos == windows ]] && exe=.exe
ffmpeg_licences=(COPYING.LGPLv2.1.txt FFMPEG-LICENSE.md LAME-COPYING.txt ZLIB-LICENSE.txt BUILD-INFO.txt)
if [[ ${NO_FFMPEG:-} != 1 ]]; then
  : "${FFMPEG_DIR:?FFMPEG_DIR must be our ffmpeg build for this system (ffmpeg/build.sh), or set NO_FFMPEG=1}"
  for f in "bin/ffmpeg$exe" "bin/ffprobe$exe" "${ffmpeg_licences[@]}"; do
    [[ -f $FFMPEG_DIR/$f ]] || { echo "package: $FFMPEG_DIR/$f missing" >&2; exit 1; }
  done
  ffmpeg_version=$(ffmpeg/build.sh version)
  ffmpeg_source=$(ffmpeg/build.sh source-name)
fi

# add_ffmpeg <bindir> <stage>: the two programs into <bindir>, checked to run
# and to be our pinned version, and the licences into <stage>/ffmpeg-licenses.
add_ffmpeg() {
  [[ ${NO_FFMPEG:-} == 1 ]] && return 0
  local bin=$1 stage=$2 p line
  for p in ffmpeg ffprobe; do
    cp "$FFMPEG_DIR/bin/$p$exe" "$bin/"
    chmod +x "$bin/$p$exe" # artifacts lose the executable bit
    line=$("$bin/$p$exe" -hide_banner -version)
    line=${line%%$'\n'*}
    if [[ $line != "$p version $ffmpeg_version "* ]]; then
      echo "package: bundled $p says \"$line\", want version $ffmpeg_version" >&2
      exit 1
    fi
  done
  mkdir -p "$stage/ffmpeg-licenses"
  for p in "${ffmpeg_licences[@]}"; do cp "$FFMPEG_DIR/$p" "$stage/ffmpeg-licenses/"; done
  cat >"$stage/ffmpeg-licenses/README.txt" <<README
The ffmpeg and ffprobe programs that come with Brennan Toolkit are FFmpeg
$ffmpeg_version, built by the Brennan Toolkit project with only the audio parts
it needs. Brennan Toolkit uses them to read and convert music files.

They are free software under the GNU Lesser General Public License, version
2.1 or later (COPYING.LGPLv2.1.txt and FFMPEG-LICENSE.md). They include LAME,
for MP3 encoding (LGPL, LAME-COPYING.txt), and zlib, for reading cover art
(ZLIB-LICENSE.txt). BUILD-INFO.txt lists the exact sources and build options.

The complete source code is attached to the same release as this download:
$ffmpeg_source
It holds the FFmpeg, LAME and zlib release files and the script that builds
them. The current version of that script is at
https://github.com/moon127/brennan-toolkit/blob/main/ffmpeg/build.sh

You may use your own ffmpeg instead: point Brennan Toolkit to another copy
(for example with brennan scan --ffmpeg). On Linux and Windows you can also
replace these two programs; on a Mac, don't change anything inside the app,
as that breaks its signature.
README
}

build() { # build <output> <ldflags> [env...]
  local out=$1 flags=$2
  shift 2
  env "$@" "$GO" build -trimpath -ldflags "$flags" -o "$out" ./cmd/brennan
}

# zipdir <zip> <dir>: a zip holding <dir> itself, with Python (on every runner).
zipdir() {
  local py
  if python3 -c '' 2>/dev/null; then py=python3; else py=python; fi
  (cd "$(dirname "$2")" && "$py" -m zipfile -c "$1" "$(basename "$2")")
}

info_plist() {
  local v
  v=$(plist_version "$APP_VERSION")
  cat <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleName</key><string>$APP_NAME</string>
	<key>CFBundleDisplayName</key><string>$APP_NAME</string>
	<key>CFBundleIdentifier</key><string>$APP_ID</string>
	<key>CFBundleExecutable</key><string>brennan</string>
	<key>CFBundleIconFile</key><string>icon</string>
	<key>CFBundlePackageType</key><string>APPL</string>
	<key>CFBundleShortVersionString</key><string>$v</string>
	<key>CFBundleVersion</key><string>$v</string>
	<key>LSMinimumSystemVersion</key><string>$MACOS_MIN</string>
	<key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST
}

rm -rf dist
mkdir -p dist/stage
dist=$(cd dist && pwd)

case $goos in
linux)
  name=brennan-linux-$arch
  stage=$dist/stage/$name
  mkdir -p "$stage"
  build "$stage/brennan" "$LDFLAGS"
  add_ffmpeg "$stage" "$stage"
  cp LICENSE THIRD_PARTY_LICENSES.txt "$stage/"
  tar -C "$dist/stage" -czf "$dist/$name.tar.gz" "$name"
  ;;
windows)
  name=brennan-windows-$arch
  stage=$dist/stage/$name
  mkdir -p "$stage"
  trap 'rm -f cmd/brennan/rsrc_windows_*.syso' EXIT # built in, not kept
  # Each program its own description, so Task Manager tells them apart.
  winres cmd/brennan "$goarch" "$APP_VERSION" "$APP_NAME (command line)"
  build "$stage/brennan.exe" "$LDFLAGS"
  winres cmd/brennan "$goarch" "$APP_VERSION"
  build "$stage/$APP_NAME.exe" "$APP_LDFLAGS"
  # The packaged programs must be the right kinds (D20).
  py=python; python3 -c '' 2>/dev/null && py=python3
  [[ $("$py" scripts/pe-subsystem.py "$stage/$APP_NAME.exe") == gui ]]
  [[ $("$py" scripts/pe-subsystem.py "$stage/brennan.exe") == console ]]
  # ...and both have the icon: the app is linked by gcc, not Go's own linker.
  for p in "$stage/$APP_NAME.exe" "$stage/brennan.exe"; do
    [[ $("$py" scripts/pe-subsystem.py --icon "$p") == yes ]] || { echo "package: $p has no icon" >&2; exit 1; }
  done
  add_ffmpeg "$stage" "$stage"
  cp LICENSE THIRD_PARTY_LICENSES.txt "$stage/"
  zipdir "$dist/$name.zip" "$stage"
  ;;
darwin)
  name=brennan-macos-universal
  stage=$dist/stage/$name
  app=$stage/$APP_NAME.app
  mkdir -p "$app/Contents/MacOS"
  # The CGO_ flags are part of Go's build cache key, so cached C objects built for
  # another target aren't reused; MACOSX_DEPLOYMENT_TARGET covers the linker.
  min=(CGO_ENABLED=1 "MACOSX_DEPLOYMENT_TARGET=$MACOS_MIN"
    CGO_CFLAGS="-O2 -g -mmacosx-version-min=$MACOS_MIN"
    CGO_LDFLAGS="-mmacosx-version-min=$MACOS_MIN")
  build "$dist/stage/brennan-amd64" "$LDFLAGS" "${min[@]}" GOARCH=amd64
  build "$dist/stage/brennan-arm64" "$LDFLAGS" "${min[@]}" GOARCH=arm64
  for a in amd64 arm64; do
    got=$(vtool -show-build "$dist/stage/brennan-$a" | awk '$1 == "minos" {print $2}')
    if [[ $got != "$MACOS_MIN" ]]; then
      echo "package: brennan-$a needs macOS $got, want $MACOS_MIN" >&2
      exit 1
    fi
  done
  lipo -create -output "$app/Contents/MacOS/brennan" "$dist/stage/brennan-amd64" "$dist/stage/brennan-arm64"
  add_ffmpeg "$app/Contents/MacOS" "$stage"
  if [[ ${NO_FFMPEG:-} != 1 ]]; then
    for p in ffmpeg ffprobe; do
      archs=$(lipo -archs "$app/Contents/MacOS/$p")
      if [[ $archs != *x86_64* || $archs != *arm64* ]]; then
        echo "package: bundled $p is for $archs, want Intel and Apple silicon" >&2
        exit 1
      fi
    done
  fi
  mkdir -p "$app/Contents/Resources"
  scripts/icons.sh --icns "$app/Contents/Resources"
  info_plist >"$app/Contents/Info.plist"
  plutil -lint "$app/Contents/Info.plist" >/dev/null
  # Unsigned builds still need an ad-hoc signature over the whole bundle, or
  # Apple silicon Macs call the downloaded app "damaged" (D11). ffmpeg and
  # ffprobe are signed first: the bundle's seal covers signed nested programs.
  xattr -cr "$app"
  for p in ffmpeg ffprobe; do
    [[ -f $app/Contents/MacOS/$p ]] && codesign --force --sign - "$app/Contents/MacOS/$p"
  done
  codesign --force --sign - "$app"
  codesign --verify --deep --strict "$app"
  cp LICENSE THIRD_PARTY_LICENSES.txt "$stage/"
  ditto -c -k --norsrc --noextattr --noqtn --keepParent "$stage" "$dist/$name.zip"
  ;;
*)
  echo "package: unsupported system $goos" >&2
  exit 1
  ;;
esac

rm -rf "$dist/stage"
ls -l "$dist"
