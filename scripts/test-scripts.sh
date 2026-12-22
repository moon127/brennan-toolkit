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

if [[ $fails -gt 0 ]]; then
  echo "$fails script test(s) failed"
  exit 1
fi
echo "all script tests passed"
