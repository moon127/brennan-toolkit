# Releasing

> **Not set up yet.** The release and edge workflows come later in Phase 0, once
> the owner approves them. This page describes the intended process.

There will be two channels, both built by GitHub Actions:

| Channel | Built from | Where | Version |
|---|---|---|---|
| **release** | a tag `vX.Y.Z` | GitHub Release `vX.Y.Z` | `X.Y.Z` |
| **edge** | every push to `main` once CI passes | the pre-release `edge` | `X.Y.Z-dev` plus the commit |

Each build will produce:

- a macOS universal app (`.zip`);
- a Windows x64 `.zip` holding `Brennan Toolkit.exe` (the app) and `brennan.exe`
  (the command line), built by `make build`;
- Linux x64 and arm64 `.tar.gz` files;
- the bundled ffmpeg and its source;
- a `SHA256SUMS` file.

The builds are unsigned. How to open them the first time will be in the user
guide.

## Steps (intended)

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
