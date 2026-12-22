#!/usr/bin/env bash
# Check a build links only to libraries every user already has (D24): system DLLs
# on Windows (a stray MinGW DLL would work in CI, where Git puts them on PATH, and
# fail for users); the C library on Linux, needing glibc 2.35 at most (Ubuntu
# 22.04, Debian 12, Raspberry Pi OS Bookworm); system libraries on macOS.
#
# Usage: ffmpeg/check-linkage.sh TARGET BINDIR
# Environment: OBJDUMP (Linux: objdump; Windows: x86_64-w64-mingw32-objdump), OTOOL.
set -euo pipefail

target=${1:-}
bin=${2:-}
[[ -n $target && -d $bin ]] || {
  echo "usage: check-linkage.sh TARGET BINDIR" >&2
  exit 2
}
GLIBC_MAX=2.35
fails=0
bad() {
  echo "FAIL: $*"
  fails=$((fails + 1))
}

for p in ffmpeg ffprobe; do
  case $target in
  windows-*)
    f=$bin/$p.exe
    dlls=$("${OBJDUMP:-x86_64-w64-mingw32-objdump}" -p "$f" | awk '/DLL Name:/ { print $3 }')
    [[ -n $dlls ]] || bad "$p.exe: no DLLs listed (could not read it?)"
    while IFS= read -r d; do
      [[ -z $d ]] && continue
      case $(tr '[:upper:]' '[:lower:]' <<<"$d") in
      kernel32.dll | msvcrt.dll | ucrtbase.dll | api-ms-win-* | advapi32.dll | bcrypt.dll | \
        shell32.dll | user32.dll | ole32.dll | shlwapi.dll | psapi.dll) ;;
      *) bad "$p.exe needs $d, which users won't have" ;;
      esac
    done <<<"$dlls"
    ;;
  linux-*)
    f=$bin/$p
    needed=$("${OBJDUMP:-objdump}" -p "$f" | awk '$1 == "NEEDED" { print $2 }')
    [[ -n $needed ]] || bad "$p: no libraries listed (could not read it?)"
    while IFS= read -r l; do
      [[ -z $l ]] && continue
      case $l in
      libc.so.6 | libm.so.6 | libpthread.so.0 | libdl.so.2 | ld-linux*.so.*) ;;
      *) bad "$p needs $l, which not every system has" ;;
      esac
    done <<<"$needed"
    newest=$("${OBJDUMP:-objdump}" -T "$f" | grep -o 'GLIBC_[0-9.]*' | sed 's/GLIBC_//' | sort -uV | tail -1)
    if [[ -n $newest && $(printf '%s\n%s\n' "$newest" "$GLIBC_MAX" | sort -V | tail -1) != "$GLIBC_MAX" ]]; then
      bad "$p needs glibc $newest, newer than $GLIBC_MAX"
    fi
    ;;
  macos-*)
    f=$bin/$p
    # Library lines are indented; a universal binary adds a header per architecture.
    libs=$("${OTOOL:-otool}" -L "$f" | awk '/^[[:space:]]/ { print $1 }')
    [[ -n $libs ]] || bad "$p: no libraries listed (could not read it?)"
    while IFS= read -r l; do
      [[ -z $l ]] && continue
      case $l in
      /usr/lib/* | /System/Library/*) ;;
      *) bad "$p needs $l, which isn't part of macOS" ;;
      esac
    done <<<"$libs"
    ;;
  *)
    echo "check-linkage: unknown target $target" >&2
    exit 2
    ;;
  esac
done

if [[ $fails -gt 0 ]]; then
  exit 1
fi
echo "linkage ok ($target)"
