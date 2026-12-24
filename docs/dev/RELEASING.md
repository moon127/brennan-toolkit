# Releasing

There are two channels, both built by GitHub Actions with `make dist`
(`scripts/package.sh`) on each system:

| Channel | Built from | Where | Version |
|---|---|---|---|
| **edge** | every push to `main` that passes CI (`edge.yml`) | the rolling pre-release `edge` | `git describe`: the last release tag plus commits since, e.g. `0.2.0-5-gabc1234`; before the first tag, the default in `internal/version` |
| **release** | a tag `vX.Y.Z` or `vX.Y.Z-rc.N` on `main` (`release.yml`) | a draft GitHub Release, published by hand | `X.Y.Z` |

Each build produces:

- `brennan-macos-universal.zip`: `Brennan Toolkit.app` (Intel and Apple silicon,
  ad-hoc signed, macOS 13 or later, with its icon);
- `brennan-windows-x64.zip`: `Brennan Toolkit.exe` (the app) and `brennan.exe`
  (the command line), both with the app's icon;
- `brennan-linux-x64.tar.gz` and `brennan-linux-arm64.tar.gz`: `brennan` (built
  on Ubuntu 22.04, so it needs glibc 2.35 or later: Debian 12, Raspberry Pi OS
  Bookworm and newer);
- in each: our `ffmpeg` and `ffprobe` beside `brennan` (inside the app on
  macOS), and `LICENSE`, `THIRD_PARTY_LICENSES.txt` (`make licenses`) and an
  `ffmpeg-licenses` folder ([FFMPEG.md](FFMPEG.md));
- `ffmpeg-VERSION-HASH-source.tar`: ffmpeg's exact sources and build script, the
  LGPL's source offer;
- a `.sha256` checksum file next to each (one per file, because on the rolling
  edge release each system's file can come from a different commit).

The builds are unsigned (the Mac app ad-hoc signed only). How to open them the
first time is in the user guide, [INSTALL.md](../INSTALL.md).

## Edge builds

`edge.yml` runs on every push to `main`:

1. CI (`ci.yml`), without its macOS test job;
2. a build on Linux (x64, arm64) and Windows, and a separate macOS job that runs
   the tests first. GitHub often has no macOS machine free, so macOS is built and
   published on its own and never holds up the others;
3. publish (`scripts/publish-edge.sh`): replace the files on the `edge`
   pre-release with whatever built, then update the notes and move the `edge` tag
   to the commit. A system that didn't build keeps its previous file. If `main`
   has moved on in the meantime, nothing is published.

To package locally: `make dist` writes this machine's file into `dist/`.

## Releases

**Stable releases are the owner's call**, agreed each time. Nothing here runs
until someone pushes a tag, and even then the result is a draft only the owner
publishes.

1. Agree the release with the owner. Run `make check` on the commit, which must
   be on `main` and already have a green edge build, **including `build-macos`**:
   GitHub often cancels that job for lack of Mac machines, and the run's other
   builds still publish. Check with `gh run view <id> --json jobs`; if it was
   cancelled, re-run it (`gh run rerun <id> --failed`) and wait for it.
2. Tag and push: `git tag -a vX.Y.Z -m "Brennan Toolkit X.Y.Z"`, then
   `git push origin vX.Y.Z`. For a release candidate use `vX.Y.Z-rc.N`: it's
   marked as a pre-release.
3. `release.yml` first checks the tag (`publish-release.sh --check`), so a bad
   tag costs no builds. Then it runs the full CI (macOS included, so a release
   waits for a macOS machine) and builds all four downloads with the tag's
   version passed to `make` (the Linux build must report exactly that version).
   Last, `scripts/publish-release.sh` creates a **draft** release with the files,
   a `.sha256` for each, and notes listing the commit subjects since the last
   stable release. The first release's notes list every commit: trim them.
4. The owner reads the draft, edits the notes, and publishes it on GitHub.
5. Optionally bump the default in `internal/version/version.go` to the next
   `X.Y.(Z+1)-dev`. Builds made from git describe themselves after the tag; the
   default only shows in builds made without git history.

The script refuses:

- a tag that isn't `vX.Y.Z` or `vX.Y.Z-rc.N`;
- a tag that isn't on `main` (an older commit on `main` is allowed, so an old
  commit can be released on purpose);
- a tag that was moved while the builds ran;
- a release that's already published: it never changes one;
- carrying on when it can't tell whether a release exists, so a network error
  can't make a second draft.

Re-running the workflow on a draft replaces its files (removing any it didn't
build) and notes.

Commit subjects become the release notes, so write them for a reader.

---

[Back to the docs index](../README.md)
