#!/usr/bin/env bash
# Write the licence notices for everything compiled into brennan: Go's runtime
# and standard library, then every module, for all three target systems (their
# dependencies differ). BSD, MIT, Apache and the fonts' OFL all require these
# notices to ship with binaries. Each module's licence files are collected from
# its whole tree (not testdata): some cover parts compiled in from subfolders,
# such as Fyne's fonts and GLFW's C code. Fails if a module has no licence file.
#
# Usage: third-party-licenses.sh [MODULE-LIST]
#   MODULE-LIST (for tests): lines of "path|version|dir"; default: from `go list`.
set -euo pipefail

if [[ $# -ge 1 ]]; then
  modules=$(cat "$1")
else
  modules=$(for os in linux darwin windows; do
    GOOS=$os CGO_ENABLED=1 go list -deps \
      -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/brennan
  done | sort -u)
fi

section() { # section <title> <root> <licence-file>...
  printf '%s\n' "================================================================================"
  printf '%s\n\n' "$1"
  local root=$2 f
  shift 2
  for f in "$@"; do
    printf -- '--- %s\n\n' "${f#"$root"/}"
    cat "$f"
    printf '\n'
  done
}

echo "Brennan Toolkit includes the following third-party software."
echo "Brennan Toolkit itself is under the MIT licence (see LICENSE)."
echo
# Go's licence: in GOROOT for official installs, one level up for Homebrew's.
goroot=$(go env GOROOT)
golicence=""
for f in "$goroot/LICENSE" "$goroot/../LICENSE"; do
  [[ -f "$f" ]] && { golicence=$f; break; }
done
if [[ -z "$golicence" ]]; then
  echo "third-party-licenses: Go's LICENSE not found near $goroot" >&2
  exit 1
fi
section "Go (runtime and standard library) $(go env GOVERSION)" "$(dirname "$golicence")" "$golicence"

missing=0
while IFS='|' read -r path ver dir; do
  [[ -z "$path" ]] && continue
  files=()
  while IFS= read -r f; do files+=("$f"); done < <(
    find "$dir" -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' \) \
      -not -path '*/testdata/*' | sort)
  if [[ ${#files[@]} -eq 0 ]]; then
    echo "third-party-licenses: no licence file for $path $ver in $dir" >&2
    missing=1
    continue
  fi
  section "$path $ver" "$dir" "${files[@]}"
done <<<"$modules"
exit "$missing"
