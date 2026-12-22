#!/usr/bin/env bash
# Build and package Brennan Toolkit for this machine into dist/, as the edge and
# release workflows publish it (D23). Run through `make dist`, which passes the
# link flags; THIRD_PARTY_LICENSES.txt must already exist (`make licenses`).
#
#   Linux:   dist/brennan-linux-<arch>.tar.gz   brennan, licences
#   Windows: dist/brennan-windows-<arch>.zip    Brennan Toolkit.exe, brennan.exe, licences
#   macOS:   dist/brennan-macos-universal.zip   Brennan Toolkit.app (Intel + Apple
#            silicon, ad-hoc signed), licences
#
# Environment: LDFLAGS (both programs), APP_LDFLAGS (the Windows app),
# APP_VERSION (for the macOS Info.plist), GO (default go).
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
: "${LDFLAGS?LDFLAGS must be set (run make dist)}"
: "${APP_LDFLAGS?APP_LDFLAGS must be set (run make dist)}"
: "${APP_VERSION:?APP_VERSION must be set (run make dist)}"
APP_ID=io.github.moon127.brennantoolkit
APP_NAME="Brennan Toolkit"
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
  cp LICENSE THIRD_PARTY_LICENSES.txt "$stage/"
  tar -C "$dist/stage" -czf "$dist/$name.tar.gz" "$name"
  ;;
windows)
  name=brennan-windows-$arch
  stage=$dist/stage/$name
  mkdir -p "$stage"
  build "$stage/brennan.exe" "$LDFLAGS"
  build "$stage/$APP_NAME.exe" "$APP_LDFLAGS"
  # The packaged programs must be the right kinds (D20).
  py=python; python3 -c '' 2>/dev/null && py=python3
  [[ $("$py" scripts/pe-subsystem.py "$stage/$APP_NAME.exe") == gui ]]
  [[ $("$py" scripts/pe-subsystem.py "$stage/brennan.exe") == console ]]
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
  info_plist >"$app/Contents/Info.plist"
  plutil -lint "$app/Contents/Info.plist" >/dev/null
  # Unsigned builds still need an ad-hoc signature over the whole bundle, or
  # Apple silicon Macs call the downloaded app "damaged" (D11).
  xattr -cr "$app"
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
