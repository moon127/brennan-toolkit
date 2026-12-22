# Releasing

There are two channels, both built by GitHub Actions with `make dist`
(`scripts/package.sh`) on each system:

| Channel | Built from | Where | Version |
|---|---|---|---|
| **edge** | every push to `main` that passes CI (`edge.yml`) | the rolling pre-release `edge` | the default in `internal/version` plus the commit |
| **release** | a tag `vX.Y.Z` (not set up yet) | GitHub Release `vX.Y.Z` | `X.Y.Z` |

Each build produces:

- `brennan-macos-universal.zip`: `Brennan Toolkit.app` (Intel and Apple silicon,
  ad-hoc signed, macOS 13 or later);
- `brennan-windows-x64.zip`: `Brennan Toolkit.exe` (the app) and `brennan.exe`
  (the command line);
- `brennan-linux-x64.tar.gz` and `brennan-linux-arm64.tar.gz`: `brennan` (built
  on Ubuntu 22.04, so it needs glibc 2.35 or later: Debian 12, Raspberry Pi OS
  Bookworm and newer);
- in each: `LICENSE` and `THIRD_PARTY_LICENSES.txt` (`make licenses`);
- a `.sha256` checksum file next to each (one per file, because on the rolling
  edge release each system's file can come from a different commit).

Later: the bundled ffmpeg and its source.

The builds are unsigned. How to open them the first time will be in the user
guide.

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

## Releases (intended)

1. Run `make check` on the commit to release. (The version comes from the tag:
   the Makefile and the release build read it with `git describe`.)
2. Tag and push: `git tag -a vX.Y.Z -m "Brennan Toolkit X.Y.Z"`, then
   `git push origin main vX.Y.Z`.
3. Untagged builds after that report the default version in
   `internal/version/version.go`; bump it to the next `X.Y.(Z+1)-dev`.

**Stable releases are the owner's call.** Commit subjects become the release
notes, so write them for a reader.

---

[Back to the docs index](../README.md)
