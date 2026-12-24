#!/usr/bin/env bash
# Tests for the shell scripts (coverage gate, commit-msg hook) and .gitignore rules.
# Run by `make test` and CI. Uses a temp dir; changes nothing in the repo.
set -uo pipefail
cd "$(dirname "$0")/.." || exit 1
# Run from a git hook (pre-commit), git exports variables such as
# GIT_INDEX_FILE that would make the test repos below use this repo's index.
unset GIT_INDEX_FILE GIT_DIR GIT_WORK_TREE GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
tmp=$(mktemp -d)
# Under bash 3.2 (macOS), an expansion error after an EXIT trap exits 0, which
# would end the suite early and green: fail unless the end was reached.
trap 'rm -rf "$tmp"; [[ -n ${finished:-} ]] || exit 1' EXIT
fails=0

# On a Mac, run the scripts with macOS's own bash 3.2, as GitHub's Mac machines
# do: Homebrew's newer bash is often first on PATH, and hides 3.2-only bugs
# (see CLAUDE.md, Gotchas).
if [[ $(uname) == Darwin && -x /bin/bash ]]; then
  mkdir -p "$tmp/oldbash" && ln -s /bin/bash "$tmp/oldbash/bash"
  export PATH="$tmp/oldbash:$PATH"
fi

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
expect 1 "--icon: non-Windows file rejected" scripts/pe-subsystem.py --icon go.mod
expect 1 "--icon: missing file rejected" scripts/pe-subsystem.py --icon "$tmp/nope.exe"
expect 1 "--icon: truncated program rejected" scripts/pe-subsystem.py --icon "$tmp/short.exe"
expect 1 "--icon: needs a file" scripts/pe-subsystem.py --icon

# --- the Windows programs' icon (package.sh --winres, D51) ---
# A .syso is linked only when building a package (a folder), not a file.
mkdir -p "$tmp/iconprog"
printf 'module iconprog\n\ngo 1.21\n' >"$tmp/iconprog/go.mod"
cp "$tmp/hello.go" "$tmp/iconprog/main.go"
ibuild() { (cd "$tmp/iconprog" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o "$1" .); }
res() { [[ "$(scripts/pe-subsystem.py --icon "$1")" == "$2" ]]; }
expect 0 "winres: makes the icon resource" scripts/package.sh --winres "$tmp/iconprog" amd64
expect 0 "winres: a program built with it" ibuild "$tmp/icon.exe"
expect 0 "winres: ...has the icon" res "$tmp/icon.exe" yes
expect 0 "winres: a program without it has none" res "$tmp/con.exe" no
expect 1 "winres: needs a folder and an arch" scripts/package.sh --winres "$tmp/iconprog"
# Run from elsewhere, it still finds the icon.
elsewhere() { (cd "$tmp/iconprog" && "$OLDPWD"/scripts/package.sh --winres "$tmp/iconprog" amd64); }
expect 0 "winres: from another folder" elsewhere
expect 0 "winres: ...a program built with it" ibuild "$tmp/icon2.exe"
expect 0 "winres: ...has the icon" res "$tmp/icon2.exe" yes
# The version, as numbers only, for File Explorer's Properties; and it runs
# with GOOS set for another system (go-winres itself is built for this one).
ver() {
  rm -f "$tmp/iconprog"/*.syso && GOOS=windows scripts/package.sh --winres "$tmp/iconprog" amd64 1.4.2-dev && ibuild "$tmp/ver.exe" &&
    scripts/package.sh --gowinres extract --dir "$tmp/ver" "$tmp/ver.exe" >/dev/null 2>&1 &&
    grep -q '"FileVersion": "1.4.2"' "$tmp/ver/winres.json"
}
expect 0 "winres: carries the app's version" ver
# Names but no icon: not taken for an icon.
names() { rm -f "$tmp/iconprog"/*.syso && scripts/package.sh --gowinres simply --arch amd64 --out "$tmp/iconprog/rsrc" --manifest none --product-name x; }
expect 0 "winres: names only" names
expect 0 "winres: ...built" ibuild "$tmp/names.exe"
expect 0 "winres: ...has no icon" res "$tmp/names.exe" no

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
# The Mac app's icon (D51): only where macOS's sips and iconutil are.
if [[ $(uname) == Darwin ]]; then
  icns() { mkdir -p "$tmp/icns" && scripts/icons.sh --icns "$tmp/icns" && [[ -s $tmp/icns/icon.icns ]]; }
  expect 0 "icons: makes the Mac app's icon" icns
  expect 1 "icons: --icns needs a folder" scripts/icons.sh --icns
else
  echo "skip: the Mac icon checks need macOS"
fi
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
  if out=$(cd "$dir" && env -u LDFLAGS -u APP_LDFLAGS -u APP_VERSION -u FFMPEG_DIR -u NO_FFMPEG "$@" "$repo/scripts/package.sh" 2>&1); then
    return 1
  fi
  grep -q -- "$text" <<<"$out"
}
expect 0 "package: refuses to run without LDFLAGS" says "LDFLAGS must be set" "$tmp/pkg" APP_LDFLAGS=x APP_VERSION=1
expect 0 "package: refuses to run without APP_VERSION" says "APP_VERSION must be set" "$tmp/pkg" LDFLAGS=x APP_LDFLAGS=x
expect 0 "package: refuses without licence files" says "LICENSE missing" "$tmp/empty" LDFLAGS=x APP_LDFLAGS=x APP_VERSION=1
expect 0 "package: refuses without our ffmpeg" says "FFMPEG_DIR must be our ffmpeg build" "$tmp/pkg" LDFLAGS=x APP_LDFLAGS=x APP_VERSION=1
mkdir -p "$tmp/ff/bin"
expect 0 "package: refuses an ffmpeg folder without the programs" says "bin/ffmpeg.* missing" "$tmp/pkg" LDFLAGS=x APP_LDFLAGS=x APP_VERSION=1 FFMPEG_DIR="$tmp/ff"
touch "$tmp/ff/bin/"{ffmpeg,ffprobe}{,.exe}
expect 0 "package: refuses an ffmpeg folder without its licences" says "COPYING.LGPLv2.1.txt missing" "$tmp/pkg" LDFLAGS=x APP_LDFLAGS=x APP_VERSION=1 FFMPEG_DIR="$tmp/ff"
mkdir -p "$tmp/nocache"
expect 1 "ffmpeg signature: refuses when the source isn't downloaded" env FFMPEG_CACHE="$tmp/nocache" ffmpeg/verify-signature.sh
if command -v gpg >/dev/null; then
  mkdir -p "$tmp/badsig"
  v=$(ffmpeg/build.sh version)
  echo source >"$tmp/badsig/ffmpeg-$v.tar.xz"
  echo junk >"$tmp/badsig/ffmpeg-$v.tar.xz.asc"
  expect 1 "ffmpeg signature: refuses a bad cached signature" env FFMPEG_CACHE="$tmp/badsig" ffmpeg/verify-signature.sh
else
  echo "skip: ffmpeg signature checks need gpg"
fi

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
echo tar >"$tmp/assets/ffmpeg-9.1-abcd1234-source.tar"
expect 1 "publish: the ffmpeg source alone isn't a build" publish all
nothing_published() { ! grep -qs release "$tmp/gh.log"; }
expect 0 "publish: ...and nothing is published" nothing_published
rm -f "$tmp/assets/ffmpeg-9.1-abcd1234-source.tar"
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

# --- publish-release.sh, in a throwaway repo with tags, against a stand-in gh ---
rel="$tmp/relrepo"
mkdir -p "$rel/dist" "$tmp/relbin"
(
  cd "$rel" && git init -q && git config user.name t && git config user.email t@example.invalid &&
    git commit -q --allow-empty -m "First feature" && git tag -a v0.1.0 -m v0.1.0 &&
    git commit -q --allow-empty -m "Add the second feature" &&
    git commit -q --allow-empty -m "Fix a bug users saw" && git tag -a v0.2.0 -m v0.2.0 &&
    git tag -a v0.2.1-rc.1 -m rc && git tag -a v2-bad -m bad &&
    git commit -q --allow-empty -m "Polish after the candidate" && git tag -a v0.2.1 -m v0.2.1 &&
    git commit -q --allow-empty -m "Third" && git tag v9-junk && git commit -q --allow-empty -m "Fourth" &&
    git tag -a v0.3.0 -m v0.3.0
) >/dev/null
touch "$rel/dist/brennan-linux-x64.tar.gz" "$rel/dist/brennan-windows-x64.zip"
cat >"$tmp/relbin/gh" <<'GH'
#!/usr/bin/env bash
printf 'gh' >>"$GH_LOG"; printf ' [%s]' "$@" >>"$GH_LOG"; echo >>"$GH_LOG"
case "$1 $2" in
"api repos/o/r/commits/"*) echo "${FAKE_TAGSHA:-$GITHUB_SHA}" ;;
"api repos/o/r/compare/"*) echo "${FAKE_COMPARE:-identical}" ;;
"release view")
  case ${FAKE_RELEASE:-} in
  draft) [[ $* == *assets* ]] && printf 'brennan-linux-x64.tar.gz\nold-name.zip\n' || echo true ;;
  published) echo false ;;
  error) echo "HTTP 502: Bad Gateway" >&2; exit 1 ;;
  *) echo "release not found" >&2; exit 1 ;;
  esac ;;
esac
exit 0
GH
chmod +x "$tmp/relbin/gh"
release() { # release <tag> <extra env...>
  local tag=$1 sha
  shift
  sha=$(cd "$rel" && git rev-parse "$tag^{commit}" 2>/dev/null || echo none)
  rm -f "$tmp/gh.log" "$rel/dist"/*.sha256
  # /bin/bash, not env's: macOS's bash 3.2 must cope too (empty arrays, set -u).
  (cd "$rel" && env PATH="$tmp/relbin:$PATH" GH_LOG="$tmp/gh.log" GH_REPO=o/r GITHUB_SHA="$sha" "$@" \
    /bin/bash "$repo/scripts/publish-release.sh" "$tag" dist >/dev/null 2>&1)
}
check() { # check <tag> <extra env...>: the gate job's --check
  local tag=$1 sha
  shift
  sha=$(cd "$rel" && git rev-parse "$tag^{commit}")
  rm -f "$tmp/gh.log"
  (cd "$rel" && env PATH="$tmp/relbin:$PATH" GH_LOG="$tmp/gh.log" GH_REPO=o/r GITHUB_SHA="$sha" "$@" \
    "$repo/scripts/publish-release.sh" --check "$tag" >/dev/null 2>&1)
}
expect 0 "release: drafts a new release" release v0.2.0
expect 0 "release: as a draft, verifying the tag" logged "\\[release\\] \\[create\\] \\[v0.2.0\\].*\\[--draft\\] \\[--verify-tag\\]"
expect 1 "release: not marked pre-release" logged "\\[--prerelease\\]"
expect 0 "release: compares the tag against main, in that order" logged "compare/main\\.\\.\\."
expect 0 "release: uploads checksums" logged "brennan-windows-x64.zip.sha256"
expect 0 "release: titled with the version" logged "\\[Brennan Toolkit 0.2.0\\]"
expect 0 "release: notes list commits since the last release" logged "- Fix a bug users saw"
expect 0 "release: ...including every one" logged "- Add the second feature"
expect 1 "release: ...and none from before it" logged "- First feature"
expect 0 "release: ...with a compare link" logged "compare/v0.1.0...v0.2.0"
expect 0 "release: the first release lists everything" release v0.1.0
expect 0 "release: ...with its first commit" logged "- First feature"
expect 0 "release: a release candidate" release v0.2.1-rc.1
expect 0 "release: ...is a pre-release" logged "\\[--prerelease\\]"
expect 0 "release: after a candidate" release v0.2.1
expect 0 "release: ...notes count from the last stable release" logged "compare/v0.2.0...v0.2.1"
expect 0 "release: a stray tag isn't taken as the last release" release v0.3.0
expect 0 "release: ...so notes count from v0.2.1" logged "compare/v0.2.1...v0.3.0"
expect 1 "release: a non-release tag is refused" release v2-bad
expect 1 "release: a tag not on main is refused" release v0.2.0 FAKE_COMPARE=diverged
expect 1 "release: ...without creating anything" logged "release.*create"
expect 1 "release: a tag ahead of main is refused" release v0.2.0 FAKE_COMPARE=ahead
expect 0 "release: a tag behind main is fine" release v0.2.0 FAKE_COMPARE=behind
expect 1 "release: a tag moved on GitHub is refused" release v0.2.0 FAKE_TAGSHA=0000
expect 1 "release: ...without creating anything" logged "\\[create\\]"
expect 1 "release: a tag that isn't the built commit is refused" release v0.2.0 GITHUB_SHA=0000
expect 0 "release: a rerun refreshes the draft" release v0.2.0 FAKE_RELEASE=draft
expect 0 "release: ...uploading over its files" logged "\\[upload\\] \\[v0.2.0\\].*\\[--clobber\\]"
expect 0 "release: ...removing files this run didn't build" logged "\\[delete-asset\\] \\[v0.2.0\\] \\[old-name.zip\\]"
expect 1 "release: ...keeping the ones it did" logged "\\[delete-asset\\].*linux-x64"
expect 1 "release: ...without creating another" logged "\\[create\\]"
expect 1 "release: a published release is never changed" release v0.2.0 FAKE_RELEASE=published
expect 1 "release: ...not even its files" logged "\\[upload\\]"
expect 1 "release: an API error doesn't risk a second draft" release v0.2.0 FAKE_RELEASE=error
expect 1 "release: ...so nothing is created" logged "\\[create\\]"
expect 0 "release check: a good tag passes" check v0.2.0
expect 1 "release check: ...and touches no release" logged "\\[release\\]"
expect 1 "release check: a tag not on main fails" check v0.2.0 FAKE_COMPARE=diverged
expect 1 "release check: a bad tag fails" check v2-bad
expect 2 "release: usage" scripts/publish-release.sh
expect 2 "release: usage without a tag" scripts/publish-release.sh --check
# The release build passes the tag's version to make, overriding git describe.
mkver() { grep -q "internal/version.Version=7.8.9" <<<"$(make -n dist BRENNAN_VERSION=7.8.9 2>/dev/null)"; }
expect 0 "release: make dist takes BRENNAN_VERSION" mkver

# --- ffmpeg/build.sh (the builds themselves run in the ffmpeg workflow) ---
ffv() { [[ "$(ffmpeg/build.sh version)" =~ ^[0-9]+\.[0-9]+(\.[0-9]+)?$ ]]; }
source_name_ok() { [[ $(ffmpeg/build.sh source-name) =~ ^ffmpeg-[0-9.]+-[0-9a-f]{8}-source\.tar$ ]]; }
expect 0 "ffmpeg build: names its source offer by version and script" source_name_ok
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

# A picture's width that isn't a number fails its check, not the whole run
# (bash 3.2 would end the script with 0 at "[[ N/A -gt 0 ]]").
mkdir -p "$tmp/ffnowidth"
printf '#!/bin/sh\necho N/A\n' >"$tmp/ffnowidth/ffprobe"
printf '#!/bin/sh\nexit 0\n' >"$tmp/ffnowidth/ffmpeg"
chmod +x "$tmp/ffnowidth/ffmpeg" "$tmp/ffnowidth/ffprobe"
nowidth() {
  local out
  out=$(ffmpeg/smoke-test.sh "$tmp/ffnowidth" 2>&1) && return 1
  grep -q "FAIL: art: .* keeps the picture" <<<"$out" && grep -q "smoke test(s) failed" <<<"$out"
}
expect 0 "ffmpeg smoke test: a width that isn't a number fails its check" nowidth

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

# The trap above relies on this: a script ending early must fail.
cat >"$tmp/early.sh" <<'SH'
#!/usr/bin/env bash
set -euo pipefail
t=$(mktemp -d)
trap 'rm -rf "$t"; [[ -n ${finished:-} ]] || exit 1' EXIT
echo "$undefined_variable"
finished=1
SH
expect 1 "an expansion error after the EXIT trap still fails" bash "$tmp/early.sh"

finished=1
if [[ $fails -gt 0 ]]; then
  echo "$fails script test(s) failed"
  exit 1
fi
echo "all script tests passed"
