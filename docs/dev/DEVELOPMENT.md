# Development

How to build Brennan Toolkit from source and run its checks.

## Before you start

- **Go**: the version in `go.mod` (1.27.5 or later).
- **A C compiler**: Fyne, the GUI toolkit, uses cgo.
  - macOS: `xcode-select --install`
  - Debian/Ubuntu: `sudo apt-get install gcc libgl1-mesa-dev xorg-dev libxkbcommon-dev libwayland-dev wayland-protocols`
  - Fedora: `sudo dnf install gcc libXcursor-devel libXrandr-devel mesa-libGL-devel libXi-devel libXinerama-devel libXxf86vm-devel libxkbcommon-devel wayland-devel wayland-protocols-devel`
  - Windows: a MinGW-w64 GCC on `PATH`, plus `make` and bash (MSYS2 or Git Bash provide them).
- **golangci-lint** v2.16.0, the version CI pins: `brew install golangci-lint`, or see
  <https://golangci-lint.run/welcome/install/>. An older v2 may disagree with CI.
- **shellcheck**, for the shell scripts: `brew install shellcheck` or
  `sudo apt-get install shellcheck`. With it installed, actionlint also checks the
  shell inside the workflows, as CI does.

## Build and run

```bash
make build      # writes bin/brennan (on Windows: bin/brennan.exe and bin/Brennan Toolkit.exe)
make run        # builds and opens the app
./bin/brennan version
./bin/brennan --help
```

With no arguments `brennan` opens the app; with a command it runs on the command line.

On Windows the same code is built twice: `brennan.exe` is a console program for
the command line, and `Brennan Toolkit.exe` is linked as a GUI program
(`-H windowsgui`, so no console window) with `cli.AppOnly=true`, so it always opens
the app. A plain `go build` or `go run` gives the console program.

## Checks

```bash
make lint       # gofmt, go vet, golangci-lint, shellcheck
make test       # tests (race detector), the 90% coverage gate, the script tests
make check      # both: exactly what CI runs
make cover      # opens an HTML coverage report
make fmt        # formats the code
```

Install the git hooks once per clone:

```bash
make hooks
```

- **pre-commit** runs `make lint test`. It checks your working tree, not only what's
  staged, so CI is the authority. Skip it once with `git commit --no-verify`.
- **commit-msg** rejects messages containing a `Claude-Session:` trailer or a
  claude.ai session link.

### The coverage gate

`make test` measures statement coverage across all packages (`-coverpkg=./...`)
and fails below 90%. Only `cmd/brennan/main.go` is excluded: it holds nothing but
wiring. The exclusion lives in `scripts/coverage-gate.sh`. Adding another needs a
decision in `plan.md`.

`scripts/test-scripts.sh` tests the gate, the commit-msg hook and the `.gitignore`
rules. `make test` runs it. The scripts must work with macOS's own bash 3.2,
which GitHub's Mac machines use: on a Mac, the script tests run them with it
(see the bash gotcha in `CLAUDE.md`).

The version comes from the latest `vX.Y.Z` git tag. Untagged builds report the
default in `internal/version` with the commit. Override it with
`make build BRENNAN_VERSION=1.2.3`.

## Layout

```
cmd/brennan/          entry point (wiring only)
internal/cli/         the command line (cobra): flags and text, over the engine
internal/ui/          the Fyne GUI, over the same engine
internal/pipeline/    a task from start to end (add, eject), for both front ends
internal/settings/    the app's remembered choices
internal/…            the engine: layout, device, probe, library, drive, encode,
                      transfer, shrink, idfile, musicbrainz, ffmpeg
internal/version/     version string, set at link time
scripts/              coverage gate, git hooks
docs/                 user docs (screenshots in docs/images); docs/dev/ contributor docs
```

`plan.md` §4 describes the packages, and §12 why they are as they are.

## Testing conventions

- Table-driven tests where possible.
- External effects (running ffmpeg, the clock, HTTP) sit behind interfaces and are
  faked in tests. Filesystem tests use real temporary folders (`t.TempDir()`).
- GUI tests use Fyne's headless driver (`fyne.io/fyne/v2/test`): no display needed.
  That driver runs `fyne.Do` at once on the calling goroutine, so work the app
  hands to its main goroutine goes through `onMain`, which the tests replace with
  a loop they run themselves (`fakeMain`, `until`). Wait with `until`, never by
  reading widgets while a task's goroutine may change them: `-race` catches that.
- `make screenshots` redraws the app's screenshots in `docs/images` (a test that
  runs only when asked). Run it after changing a screen the docs show.
- The app's icon is drawn in `assets/icon.svg`. After changing it, run `make icons`
  on a Mac and commit the two PNGs it makes: `assets/icon.png` (for the Mac app's
  `.icns`, which packaging makes) and `internal/ui/icon.png` (built into the app
  for its windows). Quick Look draws it on black and on white, and
  `cmd/iconalpha` works out the transparency from the two. Packaging builds the
  Windows icon resource from `internal/ui/icon.png` with go-winres, each time;
  go-winres is pinned in `tools/winres` (`go get -tool` there to update it).
- Never commit real music. Generate test audio with ffmpeg (`-f lavfi -i sine`)
  or use tiny files made for the purpose.

## Gotchas

- On macOS, builds print `ld: warning: ignoring duplicate libraries: '-lobjc'`.
  It's harmless (cgo and Apple's linker) and can be ignored.

---

[Back to the docs index](../README.md)
