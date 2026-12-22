# Our ffmpeg build

Brennan Toolkit converts and inspects audio with **ffmpeg** and **ffprobe**. We
build our own: audio only, LGPL only, from pinned source. This page covers what's
in it, how it's built and checked, and how to update it.

## What's in it

`ffmpeg/build.sh` turns everything off (`--disable-everything`) and then turns on
only what the toolkit needs:

| | Formats |
|---|---|
| Reads | WAV (including 8-bit, float, A-law and µ-law), AIFF, CAF, FLAC, ALAC and AAC (`.m4a`), MP3, Ogg Vorbis and Opus, WMA, Monkey's Audio, WavPack, Matroska audio; JPEG, PNG and BMP cover art, embedded or as a separate file |
| Writes | WAV, FLAC, ALAC and AAC in `.m4a`, MP3 (with LAME) |
| Filters | resampling and dithering (`aresample`, `aformat`), `atrim`, `volume`, `ebur128` loudness, and the `sine`/`anullsrc` test tones |

There's no video, no network and no autodetected system library. Each binary
is about 3.7 MB per architecture (so about 7 MB in the universal macOS build).

Cover art is decoded only so it can be copied: the MP3 and M4A writers need the
picture's size, which only a decoder finds out.

### How the toolkit must call it

- Always say which streams you want: `-map 0:a` for audio only, or
  `-map 0 -c:v copy` to keep cover art. Without `-map`, ffmpeg tries to
  *encode* the cover art, finds no encoder (there's no video), and fails.
- For a JB7 WAV, add `-map_metadata -1 -fflags +bitexact`: that gives the plain
  44-byte header the JB7's own WAVs have, with no metadata chunk.
- By default ffprobe replaces tag bytes that aren't UTF-8 (old Latin-1 tags)
  with U+FFFD, losing them. `internal/probe` asks for
  `-print_format json=string_validation=ignore` to get the raw bytes, and reads
  them as Windows-1252.

Sources, pinned by SHA-256 in `ffmpeg/build.sh`:

- **ffmpeg** from ffmpeg.org. CI also checks its release signature against
  `ffmpeg/ffmpeg-release-key.asc`, whose fingerprint is pinned in the workflow;
- **LAME** (the MP3 encoder, LGPL) from SourceForge, built as a static library;
- **zlib** (zlib licence) from its GitHub release, built as a static library. It
  decodes PNG cover art and compressed MP4 headers.

The build tools themselves (compilers, `nasm`) come unpinned from the runner's
packages, so builds aren't byte-for-byte reproducible.

## Building it

```sh
ffmpeg/build.sh macos-universal ffmpeg/out/macos   # or linux-x64, linux-arm64, windows-x64
ffmpeg/smoke-test.sh ffmpeg/out/macos/bin
```

- Linux targets build natively on that system (CI uses Ubuntu 22.04, so glibc
  2.35 is enough, as for the app).
- `windows-x64` cross-compiles on Linux with mingw-w64 (`gcc-mingw-w64-x86-64`),
  statically, so it needs no DLLs.
- macOS builds both architectures on a Mac and joins them with `lipo`, targeting
  macOS 13 like the app.
- `nasm` speeds up the x86 builds. Without it the script warns and builds without
  assembly; CI sets `REQUIRE_ASM=1` so that can't happen silently.

Downloads are cached in `ffmpeg/.cache/` (git-ignored).

## How it's checked

`ffmpeg/smoke-test.sh` runs on every build (on Windows for the Windows build). It:

- checks the licence is the LGPL 2.1 and that nothing GPL, nonfree or version3
  is configured;
- makes a 24-bit 96 kHz test tone and converts it to CD-quality WAV (dithered),
  FLAC, ALAC, AAC and MP3 (320k and V0), then probes each result and decodes it
  back;
- checks tags, including non-ASCII ones, survive into an MP3, and that a JB7
  WAV has a plain 44-byte header;
- reads every file in `ffmpeg/testdata/`: tiny files in formats our build can
  read but not write (AIFF, CAF, A-law WAV, Ogg, WMA, WavPack and so on), made
  with a full ffmpeg;
- copies the cover art in those files into an MP3 and an M4A, and checks the
  picture arrives with its size;
- checks there are no video encoders, no network protocols and no `libfdk_aac`.

Homebrew's full build fails those last checks, which shows they work.

On macOS, CI also smoke-tests the Intel half of the universal build under
Rosetta. `ffmpeg/check-linkage.sh` then checks each build links only to what
every user has: system DLLs on Windows (Git Bash puts MinGW's DLLs on `PATH` in
CI, so a stray dependency wouldn't show up in the Windows smoke test), the C
library with at most glibc 2.35 on Linux, and system libraries on macOS.

The `ffmpeg` workflow (`.github/workflows/ffmpeg.yml`) runs when anything under
`ffmpeg/` changes, and keeps the binaries and an `ffmpeg-source` artifact for
30 days.

## How it's bundled

Every download carries our ffmpeg and ffprobe beside the `brennan` program: the
top folder of the Linux and Windows downloads, and `Contents/MacOS` in the macOS
app. That's where the toolkit looks for a bundled copy (after a configured one,
before `PATH`). Next to them goes an `ffmpeg-licenses` folder: the four licences,
`BUILD-INFO.txt`, and a `README.txt` saying what ffmpeg is, its licence, and where
its source is.

The edge and release workflows get the binaries through a shared step,
`.github/actions/ffmpeg`. It restores them from the Actions cache, keyed on the
target and `ffmpeg/build.sh`, or builds them when that script has changed, then
smoke-tests and linkage-checks them either way. Release builds skip the cache and
always build: any job on `main` can write the cache, and a release ships what it
builds. The Linux and Windows builds are
made in their own jobs on Linux (Windows' is cross-compiled, and the Windows
build job runs the smoke test on Windows); the macOS job builds or restores its
own, so a missing macOS runner holds up nothing else. Caches made on `main` are
there for release tags too.

A second step, `.github/actions/ffmpeg-source`, fetches the sources (checking the
SHA-256 pins and ffmpeg's signature, `ffmpeg/verify-signature.sh`) and packs them
with the build script as `ffmpeg-VERSION-HASH-source.tar`, where HASH is the
start of `build.sh`'s SHA-256 (`ffmpeg/build.sh source-name`): a change to any pin
or option gives a new name, so on the rolling edge release an older download's
sources aren't replaced. It's attached to every edge build and release, and
nothing is published without it. Each download's `README.txt` names its file.

`scripts/package.sh` does the rest, and refuses to package without ffmpeg
(`NO_FFMPEG=1` skips it, for trying things locally):

- it copies the programs, `chmod +x`es them (artifacts lose the executable bit)
  and runs each to check it starts and is the pinned version;
- on macOS it checks both architectures are there, and signs ffmpeg and ffprobe
  before the app, so the app's seal covers them;
- on Windows, ffmpeg is a console program: the app runs it with no console
  window (`internal/ffmpeg` does this).

Locally, `make dist` uses `ffmpeg/out/TARGET` (for example
`ffmpeg/build.sh macos-universal ffmpeg/out/macos-universal`), or
`FFMPEG_DIR=...`.

## Licence obligations

We run ffmpeg as a separate program, so our own code stays MIT. When we ship
the binaries we must:

- include the licences: `COPYING.LGPLv2.1.txt`, `FFMPEG-LICENSE.md`,
  `LAME-COPYING.txt` and `ZLIB-LICENSE.txt` are in every build's folder, with
  `BUILD-INFO.txt` recording the sources and configure flags;
- provide the exact source: `ffmpeg-VERSION-HASH-source.tar`, attached to every
  edge build and release, holds the three tarballs and the build script;
- tell users what ffmpeg is, its licence and where its source is: in the
  download (`ffmpeg-licenses/README.txt`) and, once there is one, the app's
  About screen;
- let users swap in their own ffmpeg: the toolkit's lookup order (a configured
  path, then the bundled copy, then `PATH`) allows that.

Never enable `--enable-gpl` or `--enable-nonfree` (for example `libfdk_aac`): the
smoke test fails if anyone does.

## Updating

1. Change `FFMPEG_VERSION` (or `LAME_VERSION` or `ZLIB_VERSION`) and its SHA-256 in
   `ffmpeg/build.sh`. Take the checksum from the downloaded file, and let CI check
   ffmpeg's signature.
2. Build and smoke-test locally on one system, then push. The workflow builds
   and tests all four.
3. If ffmpeg renames a component, `configure` fails with a clear message: fix the
   list in `build.sh`.

---

[Back to the docs index](../README.md)
