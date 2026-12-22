#!/usr/bin/env bash
# Tests for the shell scripts (coverage gate, commit-msg hook) and .gitignore rules.
# Run by `make test` and CI. Uses a temp dir; changes nothing in the repo.
set -uo pipefail
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fails=0

expect() { # expect <wanted-exit> <description> <command...>
  local want=$1 desc=$2
  shift 2
  "$@" >/dev/null 2>&1
  local got=$?
  if [[ $got -ne $want ]]; then
    echo "FAIL: $desc (exit $got, want $want)"
    fails=$((fails + 1))
  else
    echo "ok:   $desc"
  fi
}

# --- coverage gate ---
# Profiles must name real source lines: `go tool cover -func` reads the files.
# The two blocks are the first two lines inside version.String, found by name so
# edits elsewhere in version.go don't break this test.
v=github.com/moon127/brennan-toolkit/internal/version/version.go
m=github.com/moon127/brennan-toolkit/cmd/brennan/main.go
fn=$(grep -n '^func String() string {' internal/version/version.go | cut -d: -f1)
a=$((fn + 1))
b=$((fn + 2))
cat >"$tmp/half.out" <<EOF
mode: atomic
$v:$a.2,$a.18 1 1
$v:$b.3,$b.10 1 0
$m:1.1,1.2 5 0
EOF
cat >"$tmp/full.out" <<EOF
mode: atomic
$v:$a.2,$a.18 1 1
$v:$b.3,$b.10 1 1
$m:1.1,1.2 5 0
EOF
: >"$tmp/empty.out"
expect 0 "gate passes at 50% with a 50% gate" scripts/coverage-gate.sh "$tmp/half.out" 50
expect 1 "gate fails at 50% with a 90% gate" scripts/coverage-gate.sh "$tmp/half.out" 90
expect 0 "main.go is excluded (100% without it)" scripts/coverage-gate.sh "$tmp/full.out" 100
expect 0 "fractional gate accepted" scripts/coverage-gate.sh "$tmp/half.out" 49.5
expect 2 "non-numeric gate rejected" scripts/coverage-gate.sh "$tmp/half.out" abc
expect 1 "empty profile fails" scripts/coverage-gate.sh "$tmp/empty.out" 90
expect 1 "missing profile fails" scripts/coverage-gate.sh "$tmp/missing.out" 90

# --- commit-msg hook ---
msg() { printf '%b' "$1" >"$tmp/msg"; echo "$tmp/msg"; }
expect 0 "plain message accepted" scripts/commit-msg "$(msg 'Add thing\n\nCo-Authored-By: Claude <noreply@anthropic.com>\n')"
expect 1 "Claude-Session trailer rejected" scripts/commit-msg "$(msg 'Add thing\n\nClaude-Session: abc\n')"
expect 1 "indented Claude-Session rejected" scripts/commit-msg "$(msg 'Add thing\n  Claude-Session: abc\n')"
expect 1 "claude.ai/code link rejected" scripts/commit-msg "$(msg 'See https://claude.ai/code/123\n')"
expect 1 "claude.com/code link rejected" scripts/commit-msg "$(msg 'See https://claude.com/code/123\n')"
expect 1 "claude.ai/share link rejected" scripts/commit-msg "$(msg 'See https://claude.ai/share/123\n')"
expect 0 "link in a comment line ignored" scripts/commit-msg "$(msg 'Add thing\n# see claude.ai/code/x\n')"
expect 0 "link below the -v scissors ignored" scripts/commit-msg "$(msg 'Add thing\n# ------------------------ >8 ------------------------\n+ claude.ai/code/x\n')"

# --- .gitignore ---
expect 1 "audio under testdata/ is not ignored" git check-ignore -q internal/x/testdata/a.wav
expect 0 "audio elsewhere is ignored" git check-ignore -q music/a.flac
expect 0 "coverage output is ignored" git check-ignore -q coverage.gate.out

# --- pe-subsystem.py (CI's check of the two Windows programs, D20) ---
printf 'package main\n\nfunc main() {}\n' >"$tmp/hello.go"
xbuild() { (cd "$tmp" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build "$@" hello.go); }
expect 0 "cross-compile a Windows GUI test program" xbuild -ldflags "-H windowsgui" -o gui.exe
expect 0 "cross-compile a Windows console test program" xbuild -o con.exe
pe() { [[ "$(scripts/pe-subsystem.py "$1")" == "$2" ]]; }
expect 0 "-H windowsgui build reads as gui" pe "$tmp/gui.exe" gui
expect 0 "plain build reads as console" pe "$tmp/con.exe" console
expect 1 "console build is not gui" pe "$tmp/con.exe" gui
expect 1 "non-Windows file rejected" scripts/pe-subsystem.py go.mod
expect 1 "missing file rejected" scripts/pe-subsystem.py "$tmp/nope.exe"
head -c 64 "$tmp/con.exe" >"$tmp/short.exe"
expect 1 "truncated program rejected" scripts/pe-subsystem.py "$tmp/short.exe"

# --- third-party-licenses.sh ---
mkdir -p "$tmp/mod-ok" "$tmp/mod-none"
echo "Permission is hereby granted" >"$tmp/mod-ok/LICENSE.txt"
mkdir -p "$tmp/mod-ok/font" "$tmp/mod-ok/testdata"
echo "SIL Open Font License" >"$tmp/mod-ok/font/LICENSE_Font.txt"
echo "test fixture licence" >"$tmp/mod-ok/testdata/LICENSE"
printf 'example.com/ok|v1.0.0|%s\n' "$tmp/mod-ok" >"$tmp/list-ok"
printf 'example.com/ok|v1.0.0|%s\nexample.com/none|v2.0.0|%s\n' "$tmp/mod-ok" "$tmp/mod-none" >"$tmp/list-none"
licences() { scripts/third-party-licenses.sh "$1" >"$tmp/tpl.out" 2>/dev/null; }
has() { grep -q "$1" "$tmp/tpl.out"; }
expect 0 "licences: a module with a licence passes" licences "$tmp/list-ok"
expect 0 "licences: includes the module's licence text" has "Permission is hereby granted"
expect 0 "licences: names the module and version" has "^example.com/ok v1.0.0$"
expect 0 "licences: includes licences in subfolders (e.g. fonts)" has "SIL Open Font License"
expect 0 "licences: labels each file with its path" has "^--- font/LICENSE_Font.txt$"
expect 1 "licences: leaves out testdata" has "test fixture licence"
expect 0 "licences: includes Go's own licence" has "^Go (runtime and standard library)"
expect 1 "licences: a module without a licence fails" licences "$tmp/list-none"

# --- package.sh (the builds themselves run in the edge workflow on each system) ---
pv() { [[ "$(scripts/package.sh --plist-version "$1")" == "$2" ]]; }
expect 0 "package: plist version 1.2.3 kept" pv 1.2.3 1.2.3
expect 0 "package: plist version 0.1.0-dev becomes 0.1.0" pv 0.1.0-dev 0.1.0
expect 0 "package: plist version 1.2.3+meta becomes 1.2.3" pv 1.2.3+meta 1.2.3
expect 0 "package: junk plist version becomes 0.0.0" pv "abc" 0.0.0
# Run the guards from a folder holding only the licence files, and check the
# message: if a guard were lost, the script must not go on to build here.
repo=$PWD
mkdir -p "$tmp/pkg" "$tmp/empty"
touch "$tmp/pkg/LICENSE" "$tmp/pkg/THIRD_PARTY_LICENSES.txt"
says() { # says <text> <dir> <env...>: package.sh fails there, saying <text>
  local text=$1 dir=$2
  shift 2
  local out
  if out=$(cd "$dir" && env -u LDFLAGS -u APP_LDFLAGS -u APP_VERSION "$@" "$repo/scripts/package.sh" 2>&1); then
    return 1
  fi
  grep -q -- "$text" <<<"$out"
}
expect 0 "package: refuses to run without LDFLAGS" says "LDFLAGS must be set" "$tmp/pkg" APP_LDFLAGS=x APP_VERSION=1
expect 0 "package: refuses to run without APP_VERSION" says "APP_VERSION must be set" "$tmp/pkg" LDFLAGS=x APP_LDFLAGS=x
expect 0 "package: refuses without licence files" says "LICENSE missing" "$tmp/empty" LDFLAGS=x APP_LDFLAGS=x APP_VERSION=1

# --- publish-edge.sh, against a stand-in gh that records its calls ---
mkdir -p "$tmp/fakebin" "$tmp/assets"
cat >"$tmp/fakebin/gh" <<'GH'
#!/usr/bin/env bash
echo "gh $*" >>"$GH_LOG"
case "$1 $2" in
"api repos/"*) [[ $2 == */commits/main ]] && { echo "$FAKE_HEAD"; exit 0; } ;;
"release view") [[ -n ${FAKE_RELEASE:-} ]] && exit 0 || exit 1 ;;
esac
[[ $* == "api -X PATCH"* && -n ${FAKE_NO_TAG:-} ]] && exit 1
exit 0
GH
chmod +x "$tmp/fakebin/gh"
publish() { # publish <mode> <extra env...>
  local mode=$1
  shift
  rm -f "$tmp/gh.log" "$tmp/assets"/*.sha256
  env PATH="$tmp/fakebin:$PATH" GH_LOG="$tmp/gh.log" GH_REPO=o/r GITHUB_SHA=abc1234def FAKE_HEAD=abc1234def "$@" \
    scripts/publish-edge.sh "$mode" "$tmp/assets" >/dev/null 2>&1
}
logged() { grep -q -- "$1" "$tmp/gh.log"; }
order() { # order <first> <second>: both logged, first before second
  local a b
  a=$(grep -n -- "$1" "$tmp/gh.log" | head -1 | cut -d: -f1)
  b=$(grep -n -- "$2" "$tmp/gh.log" | tail -1 | cut -d: -f1)
  [[ -n $a && -n $b && $a -lt $b ]]
}
expect 1 "publish: no files is an error" publish all
echo zip >"$tmp/assets/brennan-linux-x64.tar.gz"
expect 0 "publish: existing release" publish all FAKE_RELEASE=1
expect 0 "publish: writes a checksum per file" test -s "$tmp/assets/brennan-linux-x64.tar.gz.sha256"
expect 0 "publish: uploads files and checksums" logged "release upload edge .*tar.gz .*tar.gz.sha256 --clobber"
expect 0 "publish: files before notes" order "release upload" "release edit"
expect 0 "publish: notes before moving the tag" order "release edit" "git/refs/tags/edge"
expect 1 "publish: doesn't recreate an existing release" logged "release create"
expect 0 "publish: missing release" publish all
expect 0 "publish: tag moved before creating the release" order "git/refs/tags/edge" "release create"
expect 0 "publish: missing tag" publish all FAKE_RELEASE=1 FAKE_NO_TAG=1
expect 0 "publish: creates a missing tag" logged "-X POST repos/o/r/git/refs -f ref=refs/tags/edge -f sha=abc1234def"
expect 0 "publish: main moved on" publish all FAKE_RELEASE=1 FAKE_HEAD=fff
expect 1 "publish: uploads nothing when main moved on" logged "release upload"
expect 0 "publish files: macOS job" publish files FAKE_RELEASE=1
expect 0 "publish files: uploads" logged "release upload edge"
expect 1 "publish files: leaves notes alone" logged "release edit"
expect 1 "publish files: leaves the tag alone" logged "git/refs/tags/edge"
expect 2 "publish: bad mode rejected" scripts/publish-edge.sh nope "$tmp/assets"

# --- ffmpeg/build.sh (the builds themselves run in the ffmpeg workflow) ---
ffv() { [[ "$(ffmpeg/build.sh version)" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; }
expect 0 "ffmpeg build: prints its pinned version" ffv
expect 2 "ffmpeg build: no arguments is a usage error" ffmpeg/build.sh
# An empty cache: an unknown target must be refused before anything is downloaded.
expect 2 "ffmpeg build: unknown target rejected" env FFMPEG_CACHE="$tmp/ffcache-empty" ffmpeg/build.sh nope "$tmp/ffout"
expect 1 "ffmpeg build: ...without downloading" test -e "$tmp/ffcache-empty/ffmpeg-$(ffmpeg/build.sh version).tar.xz"
mkdir -p "$tmp/ffcache-bad"
echo "not the real source" >"$tmp/ffcache-bad/ffmpeg-$(ffmpeg/build.sh version).tar.xz"
badsum() {
  local out
  out=$(FFMPEG_CACHE="$tmp/ffcache-bad" ffmpeg/build.sh fetch 2>&1) && return 1
  grep -q "checksum mismatch" <<<"$out"
}
expect 0 "ffmpeg build: a tampered source is refused" badsum
kept() { test -e "$tmp/ffcache-bad/ffmpeg-$(ffmpeg/build.sh version).tar.xz"; }
expect 1 "ffmpeg build: ...and deleted, so a retry downloads it again" kept

# The smoke test must fail, not pass vacuously, when the programs can't run.
mkdir -p "$tmp/ffbroken"
printf '#!/bin/sh\nexit 127\n' >"$tmp/ffbroken/ffmpeg"
cp "$tmp/ffbroken/ffmpeg" "$tmp/ffbroken/ffprobe"
chmod +x "$tmp/ffbroken/ffmpeg" "$tmp/ffbroken/ffprobe"
brokensmoke() {
  local out
  out=$(ffmpeg/smoke-test.sh "$tmp/ffbroken" 2>&1) && return 1
  grep -q "FAIL: configured without GPL, nonfree or version3" <<<"$out" &&
    grep -q "FAIL: no video encoders" <<<"$out"
}
expect 0 "ffmpeg smoke test: fails its guards when ffmpeg can't run" brokensmoke

# check-linkage.sh against canned objdump/otool output.
fakebin="$tmp/fakelink"
mkdir -p "$fakebin/bin"
touch "$fakebin/bin/ffmpeg" "$fakebin/bin/ffprobe" "$fakebin/bin/ffmpeg.exe" "$fakebin/bin/ffprobe.exe"
cat >"$fakebin/objdump" <<'FAKE'
#!/bin/sh
# FAKE_LINK picks the canned answer.
case "$1:$FAKE_LINK" in
-p:win-ok) printf '\tDLL Name: KERNEL32.dll\n\tDLL Name: msvcrt.dll\n\tDLL Name: bcrypt.dll\n' ;;
-p:win-bad) printf '\tDLL Name: KERNEL32.dll\n\tDLL Name: libwinpthread-1.dll\n' ;;
-p:linux-extra) printf '  NEEDED               libz.so.1\n' ;;
-p:linux-*) printf '  NEEDED               libm.so.6\n  NEEDED               libc.so.6\n' ;;
-T:linux-extra) printf '0 DF *UND* 0 (GLIBC_2.17) a\n' ;;
-T:linux-ok) printf '0 DF *UND* 0 (GLIBC_2.17) a\n0 DF *UND* 0 (GLIBC_2.34) b\n' ;;
-T:linux-new) printf '0 DF *UND* 0 (GLIBC_2.38) a\n' ;;
esac
FAKE
chmod +x "$fakebin/objdump"
cat >"$fakebin/otool" <<'FAKE'
#!/bin/sh
echo "$2 (architecture x86_64):"
printf '\t/usr/lib/libSystem.B.dylib (compatibility version 1.0.0)\n'
[ "$FAKE_LINK" = mac-bad ] && printf '\t/opt/homebrew/lib/libmp3lame.0.dylib (compatibility version 1.0.0)\n'
echo "$2 (architecture arm64):"
printf '\t/System/Library/Frameworks/CoreFoundation.framework/Versions/A/CoreFoundation (x)\n'
FAKE
chmod +x "$fakebin/otool"
maclink() { FAKE_LINK=$1 OTOOL="$fakebin/otool" ffmpeg/check-linkage.sh macos-universal "$fakebin/bin" >/dev/null; }
expect 0 "ffmpeg linkage: universal macOS with system libraries passes" maclink mac-ok
expect 1 "ffmpeg linkage: a Homebrew library fails" maclink mac-bad
link() { FAKE_LINK=$1 OBJDUMP="$fakebin/objdump" ffmpeg/check-linkage.sh "$2" "$fakebin/bin" >/dev/null; }
expect 0 "ffmpeg linkage: system DLLs only pass" link win-ok windows-x64
expect 1 "ffmpeg linkage: a MinGW DLL fails" link win-bad windows-x64
expect 0 "ffmpeg linkage: glibc 2.34 passes" link linux-ok linux-x64
expect 1 "ffmpeg linkage: glibc 2.38 fails" link linux-new linux-arm64
expect 1 "ffmpeg linkage: a library outside glibc fails" link linux-extra linux-x64
expect 2 "ffmpeg linkage: unknown target" link linux-ok plan9
expect 2 "ffmpeg linkage: missing folder" ffmpeg/check-linkage.sh linux-x64 "$tmp/nowhere"

if [[ $fails -gt 0 ]]; then
  echo "$fails script test(s) failed"
  exit 1
fi
echo "all script tests passed"
