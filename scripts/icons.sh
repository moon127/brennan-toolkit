#!/usr/bin/env bash
# Make the app's icon images from its drawing, assets/icon.svg (D51). macOS
# only: it draws with Quick Look and sizes with sips, both part of macOS, so
# nothing needs installing. The PNGs it makes are committed, so packaging on
# Linux and Windows doesn't need it.
#
#   assets/icon.png       1024x1024, for the macOS .icns (scripts/package.sh)
#   internal/ui/icon.png  256x256, built into the app for its window and
#                         taskbar (Windows, Linux): the tile alone, filling
#                         the square, with no macOS margin or shadow
#
# Usage: scripts/icons.sh            remake the PNGs
#        scripts/icons.sh --icns DIR make DIR/icon.icns from assets/icon.png
set -euo pipefail
here=$(pwd)
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

if [[ ${1:-} == --icns ]]; then
  # Not ${2:?}: under set -e, macOS's bash 3.2 exits 0 for that failure once
  # the EXIT trap is set.
  [[ ${2:-} ]] || { echo "usage: scripts/icons.sh --icns DIR" >&2; exit 1; }
  out=$2
  [[ $out == /* ]] || out=$here/$out
  set=$tmp/icon.iconset
  mkdir -p "$set"
  for s in 16 32 128 256 512; do
    sips -z "$s" "$s" assets/icon.png --out "$set/icon_${s}x${s}.png" >/dev/null
    sips -z $((s * 2)) $((s * 2)) assets/icon.png --out "$set/icon_${s}x${s}@2x.png" >/dev/null
  done
  iconutil -c icns -o "$out/icon.icns" "$set"
  exit 0
fi

# Quick Look draws onto a solid background, so the drawing is drawn on black
# and on white, and the two give back its transparency (its rounded corners
# and soft shadow).
draw() { # draw SVG OUT: OUT gets the drawing, with its transparency
  local bg
  for bg in black white; do
    sed "s#</defs>#</defs><rect width=\"1024\" height=\"1024\" fill=\"$bg\"/>#" "$1" >"$tmp/$bg.svg"
    rm -f "$tmp/$bg.svg.png"
    qlmanage -t -s 1024 -o "$tmp" "$tmp/$bg.svg" >/dev/null 2>&1
    [[ -s $tmp/$bg.svg.png ]] || { echo "icons: Quick Look didn't draw the icon" >&2; exit 1; }
    w=$(sips -g pixelWidth "$tmp/$bg.svg.png" | awk '/pixelWidth/ {print $2}')
    [[ $w == 1024 ]] || { echo "icons: Quick Look drew it $w pixels wide, want 1024" >&2; exit 1; }
  done
  go run ./cmd/iconalpha "$tmp/black.svg.png" "$tmp/white.svg.png" "$2"
}
draw assets/icon.svg assets/icon.png
# For windows and taskbars: no shadow, and only the tile.
sed 's# filter="url(\#shadow)"##' assets/icon.svg >"$tmp/flat.svg"
draw "$tmp/flat.svg" "$tmp/flat.png"
sips --cropToHeightWidth 824 824 "$tmp/flat.png" --out "$tmp/tile.png" >/dev/null
sips -z 256 256 "$tmp/tile.png" --out internal/ui/icon.png >/dev/null
ls -l assets/icon.png internal/ui/icon.png
