# Brennan JB7 Tools: plan, requirements and design log

One app (GUI + CLI) that prepares music for a **Brennan JB7** player. It replaces
three older Python/Tk tools.

Status: **signed off 2026-12-22** (owner: "+1"). Open questions are in §10.
Last updated 2026-12-22.

This file holds the **what and why**: requirements (by ID), architecture, phases,
the **design-decision log (§12)** and **Status (§13)**. `CLAUDE.md` holds the
**how**: rules, preferences and gotchas. Any design decision adds or amends a
`D<n>` row and updates Status, in the same commit as the change.

The way of working follows the owner's earlier project
[`microcloud-ui`](https://github.com/moon127/microcloud-ui): a decision log, a
Status section, ≥90% coverage, a two-agent code review, a docs review, live tests
for the owner, and owner-cut releases. Only the process carries over. The code
has nothing in common with it.

---

## 1. Goal

A non-technical JB7 owner downloads **one file** for Windows, macOS or Linux,
double-clicks it, and can:

- **add music to the JB7**, from an Apple Music/iTunes library, a VinylStudio
  export or any folder of albums, in the right layout and play order, with `id`
  files;
- **shrink music already on the JB7** by re-encoding lossless files.

No Python, venv, Tk or separately installed ffmpeg is needed. Technical users get
a full CLI and a reference manual.

## 2. Requirements

IDs are stable: tests, commits and the decision log refer to them. Tiers:
**1.0** (first release), **Later**. "Parity" means the requirement comes from an
existing tool and must not regress.

Source tools (reviewed 2026-12-22):
[`jb7-hardfi-encode`](https://github.com/moon127/jb7-hardfi-encode) (HE),
[`vinylstudio-to-jb7`](https://github.com/moon127/vinylstudio-to-jb7) (VS),
[`itunes-to-jb7`](https://github.com/moon127/itunes-to-jb7) (IT).

### 2.0 What we know about the JB7 (research, 2026-12-22)

The JB7 is an audio processor with very little general compute, so its
filesystem handling is strict (owner). Facts, with sources and confidence:

| Fact | Source | Confidence |
|---|---|---|
| Album dirs are `Artist   Album`, with **three spaces**; bespoke to the JB7 | owner; Brennan forum users ("vital") | **Confirmed** |
| The JB7's USB functions use a folder called `hardfi` | Brennan support page | Confirmed |
| **The JB7 plays only WAV and MP3** ("JB7 cannot play FLAC files", Brennan) | owner; Brennan support page; forum | **Confirmed** |
| `_` is not supported in names on the JB7, hence the old tool's `_` → `-` | owner (from memory) | Likely |
| `id` file format (ID-1) was published on a forum, and the owner tested it on the JB7 | owner; VS tool | **Confirmed working** |
| `idn` files are written by the JB7 itself (e.g. when it rips a CD); we don't write them | owner (from memory) | Likely |
| Backup drives must be **FAT32** (one section says FAT16 or FAT32); not NTFS; 2 TB max | Brennan support page | Confirmed (Brennan-wide) |
| Don't mix JB7 and B2-style backups on one drive | Brennan support page | Confirmed |
| Albums sit in `/hardfi/music/Artist   Album/` (a `music` level under `hardfi`) | forum users (search summary) | **Unverified**: the old VS tool writes `hardfi/Artist   Album/`. See Q8 |
| Track names come from **filenames**, not embedded tags | forum users | Likely |
| `id`/`idn` files are not needed for playback | forum users | Likely; what the JB7 does use them for is Q9 |
| **The JB7 itself must create the `hardfi` dir on the USB drive.** If Linux, macOS or Windows creates it, the JB7 refuses to import. The workaround is to let the JB7 make a small backup first, then add albums into its `hardfi` tree | **owner** (definite); forum users agree | **Confirmed** |
| The JB7 orders tracks by file creation time | owner's VS tool and README | Owner's experience |

Sources: [Brennan: music transfer and backup](https://brennan.co.uk/pages/music-transfer-backing),
[forum: transfer from USB to a JB7](https://www.thebrennanforum.com/post/jb7-how-to-transfer-files-from-an-external-usb-source-to-a-jb7-12337393),
[forum: reloading from an external drive](https://www.thebrennanforum.com/post/jb7-reloading-music-from-an-external-hard-drive-13807875?pid=1344246331),
[forum: tracks uploaded from USB with no names](https://www.thebrennanforum.com/post/finding-tracks-uploaded-from-a-usb-with-no-names-13622167?pid=1342461798).
The forum pages rate-limited automated reads and need a second look.

**Why an OS-made `hardfi` fails (hypothesis, to verify, R1).** FAT32 stores each
name twice: an 8.3 "short name", which is uppercase by the standard, and, when the
name needs it, a separate long-filename (LFN) entry. Lowercase `hardfi` doesn't fit
the uppercase 8.3 rules. An OS therefore writes the short name `HARDFI` and records
the lowercase spelling in one of two ways: a case flag (Windows, Linux) or an LFN
entry (macOS). A small embedded FAT driver probably ignores LFN entries and case
flags and compares the raw short name case-sensitively. The JB7's own firmware may
write lowercase `hardfi` straight into the short-name field, which a desktop OS
never does. To verify this, read the raw directory entries of a JB7-made drive
(read-only), compare them with an OS-made `hardfi`, and record the bytes.

- **1.0 behaviour (SY-11):** the app **never creates `hardfi`** (or `music`, if Q8
  confirms that level). If it's missing, the app stops and explains how to let the
  JB7 make a small backup first. (The old VS tool's `makedirs` would have created it:
  a latent bug, now fixed by design.) Album dirs inside a JB7-made `hardfi` work when
  created by the OS: the old tools rely on that.
- **Later (R1):** if the hypothesis holds, the app could check whether a `hardfi` dir
  is JB7-made (raw read), and perhaps even write a JB7-style entry itself. Raw disk
  access needs admin rights and carries risk, so that needs its own D row and the
  owner's say-so.

**The ground truth is a real JB7-made backup drive** (Q8). A listing of its tree,
with names only and no audio, becomes the layout fixture for the tests.

**Master library vs device copy (owner, 2026-12-22).** The computer holds the
*master* library, ideally lossless (FLAC, or uncompressed WAV). The JB7 gets a
*device copy* in a format it can play: WAV or MP3. Every flow follows from that
split. Brennan's later **B2, B3 and BB1** play FLAC natively, and the owner plans to
support them (Phase 8, §2.8). Device rules therefore live in a **device profile**
(D16): a JB7 profile now, with B2/B3/BB1 profiles added later without reworking the
engine.

### 2.1 JB7 layout and naming (LY)

| ID | Requirement | From | Tier |
|---|---|---|---|
| LY-1 | Device layout: `hardfi/[music/]Artist   Album/NN Title.ext`, with **three spaces** between artist and album (the `music/` level is pending Q8) | VS, IT, owner | 1.0 |
| LY-8 | FAT32-safe names: replace `" * / : < > ? \ |` and control characters, trim trailing dots and spaces, keep names ≤255 characters and paths within limits; files over 4 GB are refused | new | 1.0 |
| LY-9 | Track filename = what the JB7 displays: `NN Title.ext`, with titles taken from tags where the filename is poor (e.g. iTunes `1-01 title.m4a`) | new | 1.0 |
| LY-2 | Album dir name: `Artist   Album`; `_` replaced with `-` in **every** dir and file name written to the JB7 (the JB7 doesn't support `_`) | IT, owner | 1.0 |
| LY-3 | Multi-disc: file `D-NN Title.ext` → dir `Artist   Album CD<D>`, file `NN Title.ext` | IT | 1.0 |
| LY-4 | Optional dir suffix (default `[DL]`): `Artist   Album [DL]` | IT | 1.0 |
| LY-5 | Track-number check: the stem starts with digits followed by one of ` . - _ )` | IT | 1.0 |
| LY-6 | Optional strip of a leading track number (`^\d+\s+`) | VS | 1.0 |
| LY-7 | Parse an album dir: split on 2+ spaces; strip trailing `[...]` suffixes for lookups | VS | 1.0 |

### 2.2 Library scan (SC)

| ID | Requirement | From | Tier |
|---|---|---|---|
| SC-1 | Scan `Artist/Album/track` (iTunes), `Artist   Album/track` (VinylStudio/JB7) and any recursive folder; ignore hidden entries | IT, VS, HE | 1.0 |
| SC-2 | Auto-detect a `hardfi/` subdirectory and scan from there | HE | 1.0 |
| SC-3 | Formats: mp3, m4a, m4p, mp4, aac, flac, wav/wave, aiff/aif, wma, ogg | IT, HE | 1.0 |
| SC-4 | Codec detection, including ALAC vs AAC inside `.m4a` | HE, IT | 1.0 |
| SC-5 | DRM detection (`.m4p`, `drms` codec tag, or an unreadable `.m4a`) | IT | 1.0 |
| SC-6 | Per-album flags: small album (< N tracks, default 4), missing track numbers, contains DRM | IT | 1.0 |
| SC-7 | Summary: codec × count × bitrate range × compressible, and file type × DRM status | HE, IT | 1.0 |
| SC-8 | Select by artist (all albums) or by album; select all or none | IT, HE | 1.0 |

### 2.3 Writing to the JB7 (SY)

| ID | Requirement | From | Tier |
|---|---|---|---|
| SY-1 | **Paced copy**: one file at a time, in filename order, with a configurable pause (default 0.5 s), so creation times strictly increase. The JB7 orders tracks by creation time | VS | 1.0 |
| SY-2 | **Every** write to a JB7 drive goes through SY-1, including iTunes imports (the old IT tool did a plain copy, see G-1) | new | 1.0 |
| SY-3 | Smart source: a files-only source → `dest/<source-name>/`; a source with subdirectories → mirror them | VS | 1.0 |
| SY-4 | Write into `dest/hardfi/` when the target is a JB7 drive | VS | 1.0 |
| SY-5 | Conflicts: an existing dir → overwrite / skip / cancel; an existing file → skip / overwrite / overwrite all in this album / cancel. CLI: `--on-conflict` | VS | 1.0 |
| SY-6 | Cancel at any time, including during the pause | VS | 1.0 |
| SY-7 | Clean up `.DS_Store`, `._*`, `.localized` and `Thumbs.db` in the copied tree; run `dot_clean` on macOS | VS | 1.0 |
| SY-8 | Eject the drive: macOS `diskutil`, Linux `udisksctl` then `eject`, Windows Shell COM | VS | 1.0 |
| SY-9 | Live log, plus a per-file result | VS, HE | 1.0 |
| SY-10 | Confirmation before writing that lists flagged albums (DRM, small, untracked) | IT | 1.0 |
| SY-11 | **Never create `hardfi`** (the JB7 must make it). Check the target drive before writing: it must be FAT32 and already hold `hardfi`; otherwise stop and walk the user through letting the JB7 make a small backup first | owner | 1.0 |
| SY-13 | Detect whether an existing `hardfi` was made by the JB7 or by an OS (raw FAT directory entry check; R1) | new | Later |
| SY-12 | Only WAV and MP3 are written to a JB7. Anything else (FLAC, ALAC, AAC, AIFF, OGG, WMA) is converted on the way (EN-10), by default to MP3 320k, or to WAV for a lossless device copy. DRM-protected files can't be converted: they're listed and skipped | owner | 1.0 |
| SY-14 | Device profiles (playable formats, layout and naming rules, `hardfi` rules): JB7 now | new | 1.0 |
| SY-15 | **B2, B3 and BB1 profiles** (MP3 and FLAC playable natively; their own disk layout, see §2.8) | owner | Later (Phase 8) |

### 2.4 Encoding (EN)

| ID | Requirement | From | Tier |
|---|---|---|---|
| EN-1 | Source filter: lossless (WAV/FLAC/ALAC), AAC, or all | HE | 1.0 |
| EN-2 | Targets: FLAC, AAC (`+faststart`), MP3 (LAME), WAV; AAC/MP3 at 128–320k. On a **JB7 drive** only WAV and MP3 are offered (in practice WAV → MP3 to save space). FLAC and AAC are for the **master library** on the computer (e.g. WAV → FLAC to save space losslessly) and, later, B2/B3 | HE, owner | 1.0 |
| EN-3 | Convert in place, or to a separate output dir keeping relative paths | HE | 1.0 |
| EN-4 | Skip a file if its output already exists | HE | 1.0 |
| EN-5 | Optionally delete originals after a successful convert and prune empty dirs (in-place mode only) | HE | 1.0 |
| EN-6 | Keep tags (`-map_metadata 0`) and cover art (G-4) | new | 1.0 |
| EN-7 | WAV output matches the source bit depth instead of always 16-bit (G-5) | new | 1.0 |
| EN-8 | Encode to a staging dir, then paced-copy (SY-1) when the target is a JB7 drive | new | 1.0 |
| EN-9 | Cancelling kills ffmpeg and removes the partial output | new | 1.0 |
| EN-10 | Optional conversion during "Add music" (e.g. ALAC → MP3 256k on the way to the JB7) | new | 1.0 |

### 2.5 `id` files (ID)

| ID | Requirement | From | Tier |
|---|---|---|---|
| ID-1 | Format: line 1 `Artist / Album` or `Various Artists / Album`; line 2 year; line 3 genre; then one track per line (`Track Artist / Title` for VA tracks); trailing newline | VS | 1.0 |
| ID-2 | Skip an album that already has an `id` file | VS | 1.0 |
| ID-3 | Source **embedded tags** (default; offline) | new (G-3) | 1.0 |
| ID-4 | Source **MusicBrainz**: search → exactly 1 exact-title match is used automatically → 2+ matches open a release picker (title, year, format, track count) → 0 matches open a manual artist search and release browser → if declined, offer fallback metadata → if declined again, skip | VS | 1.0 |
| ID-5 | Genre: the most-voted release-group tag (falling back to release tags), ignoring non-genre and non-ASCII tags | VS | 1.0 |
| ID-6 | Fallback metadata: year 1970, genre Unknown, titles from filenames | VS | 1.0 |
| ID-7 | MusicBrainz etiquette: 1 req/s, a User-Agent naming the app, version and repo URL, backoff on 503 | new | 1.0 |

### 2.6 Distribution, UX and quality (NF)

| ID | Requirement | Tier |
|---|---|---|
| NF-1 | One download per OS (macOS universal, Windows x64, Linux x64 and arm64), no installs needed | 1.0 |
| NF-2 | ffmpeg/ffprobe bundled; lookup order: configured path → bundled → `PATH` | 1.0 |
| NF-3 | Beginner-first GUI: home screen with **Add music** and **Shrink music**; options for experts under **Advanced** | 1.0 |
| NF-4 | CLI with the same engine: `scan`, `add`, `shrink`, `idfile`, `eject`; `--json` output | 1.0 |
| NF-5 | ≥90% test coverage, enforced in CI on every push and PR | 1.0 |
| NF-6 | User docs (beginner + reference) and developer docs, kept in step with the code | 1.0 |
| NF-7 | Settings remembered between runs (last folders, pause, format) in the OS config dir | 1.0 |
| NF-8 | Homebrew tap; winget or Scoop | Later |
| NF-9 | Signed and notarised macOS build (see Q3) | Later |

### 2.8 B2, B3 and BB1 (later phase, Phase 8)

The owner wants the tool to support Brennan's later players too: the **B2**, the
**B3** and the portable **BB1** (which runs B2 code). All three play **FLAC as well
as MP3** and use a **different disk layout** from the JB7. The owner has a BB1 to
test on.

What we know so far (Brennan support page, 2026-12-22; still to verify):

- Drives are FAT32 (one section of the page also allows FAT16), with a 2 TB limit.
  Don't mix JB7 and B2-style backups on one drive.
- **Import** reads folders up to seven deep. "The last two are used as the artist
  and album name": the parent folder becomes the album and the folder above it the
  artist. With no parent folders, the artist becomes e.g. "USB C".
- Import is **incremental by name**, so renaming after a backup makes duplicates.
- The B2's own **export** folder is `b2Export`. Its backup and restore layout is
  to be read from a real BB1 stick, as Q8 does for the JB7.
- B2/B3 can restore JB7-style backups: B2 *USB Functions > JB7 Functions >
  Restore USB C*; B3 *USB Functions > Restore JB7 Backup from USB A*.

Design consequences now, so Phase 8 doesn't need rework (D17):

- Everything device-specific lives in the device profile (D16): playable formats,
  folder layout, naming rules (three spaces, `_`), the `hardfi` rule, pacing,
  `id` files.
- The CLI and GUI pick a target device; there's only "JB7" until Phase 8.
- The paced copy, encoding and library code stay device-neutral.

Phase 8 requirement IDs get the prefix **B2-** when that phase is planned in detail.

### 2.7 Gaps found in the old tools (fixed by the requirements above)

- **G-1**: itunes-to-jb7 does a plain `copy2`, so the JB7's timestamp ordering breaks
  when it writes straight to the drive. → SY-2.
- **G-2**: Layout docs disagree. HE describes nested `hardfi/Artist/Album/`, while VS
  and IT describe flat `hardfi/Artist   Album/`. → Q1.
- **G-3**: Only VS makes `id` files, although iTunes files carry good tags. → ID-3.
- **G-4**: ffmpeg is run without `-map_metadata`, and cover art is not kept. → EN-6.
- **G-5**: WAV output is always `pcm_s16le`, which truncates 24-bit sources. → EN-7.
- **G-6**: Three different codec detectors. → one ffprobe-based prober (D3).

## 3. Technology

### 3.1 Options considered

| Option | For the end user | Builds | GUI tests | Verdict |
|---|---|---|---|---|
| Python + PyInstaller (keep Tk) | 30–60 MB, slow start, often flagged by antivirus; Tk theming issues | Native runner per OS | Mocked Tk, as today | Least work, but the weakest experience |
| **Go + Fyne** | Small native binary, fast start | Native runner per OS (CGO), GH Actions matrix | **Headless `fyne/test` driver**, plus screenshots from tests | **Recommended** |
| Go + Wails | Linux users must have `webkit2gtk` installed | Native runner per OS | Separate JS test stack | Two languages and two coverage gates |
| Rust + Tauri | Same webkit dependency on Linux | Native runner per OS | JS stack plus Rust | Most effort; performance we don't need |
| Electron | 100+ MB | Easy | Good | Too heavy for a copy utility |

### 3.2 Why Go + Fyne (D2)

- One self-contained executable per OS. Nothing for users to install.
- One language for the engine, GUI, CLI and tests. `go test -cover` gives coverage
  with no extra tooling.
- Fyne's test driver runs widgets headlessly, so **the GUI counts towards the 90%**.
  It can also render windows to PNG, which gives **docs screenshots generated from
  demo data** (as microcloud-ui's `make screenshots` does).
- File walking, subprocesses, HTTP and cancellation (`context`) are Go's strengths.
- Trade-off: Fyne looks like Fyne rather than native. It is consistent across all
  three OSes, which Tk is not. Fyne's own file dialogs aren't native. Beginners
  expect Finder/Explorer pickers, so Phase 0 evaluates a native-dialog library
  (`ncruces/zenity`: Win32 on Windows, AppleScript on macOS, zenity/kdialog/portal
  on Linux), keeping Fyne's dialog as the fallback.
- Rust + egui was also considered (D2) and set aside in favour of Go's
  readability for the owner and contributors.

### 3.3 ffmpeg and ffprobe (D3, D4)

- **ffprobe replaces mutagen** for codec, bitrate, sample rate, bit depth, tags and
  DRM. It sits behind an interface, and tests use a fake.
- **Licensing.** We run ffmpeg as a separate program and never link it into our
  binary, so our code stays MIT. Distributing ffmpeg's binaries brings that
  licence's obligations *for ffmpeg only*:
  - ship its licence text and a notice;
  - make the **exact corresponding source** available;
  - for the LGPL, don't restrict users from replacing it. Our "configured ffmpeg
    path" setting already allows that.
  An LGPL build (ffmpeg's own codecs plus LAME for MP3, which is LGPL) keeps those
  obligations light. A GPL build would also be fine as a separate program, but has
  stronger source obligations and buys us nothing for audio. **Never** enable
  "nonfree" parts (e.g. `libfdk_aac`): they make the build unredistributable.
  MP3 patents have expired. ffmpeg's native AAC encoder is the usual choice for
  free software. (A summary of the licences, not legal advice.)
- **Our own minimal build (D4):** compile an **audio-only, LGPL-only** ffmpeg and
  ffprobe in our own GitHub Actions from a pinned, checksummed source tarball:
  `--disable-everything` plus the demuxers, decoders, encoders and muxers we need
  (WAV, AIFF, FLAC, ALAC, AAC, MP3 via LAME, MP4/M4A, Ogg/Vorbis, WMA decode).
  Benefits:
  - small (likely 5–15 MB, versus 60–80 MB for a full third-party build);
  - no trust in third-party binaries;
  - LGPL-only by construction, checked in CI by `ffmpeg -L`/`-buildconf`;
  - the exact source tarball and build script attached to every release, which
    meets the source obligation;
  - cached in CI, so it's rebuilt only when the pinned version changes.
  The fallback, if the cross-OS build proves too fiddly in Phase 0, is pinned LGPL
  third-party builds, with their source links recorded.

## 4. Architecture

```
cmd/jb7/            main: no args → GUI; subcommand → CLI
internal/
  layout/           JB7 naming rules (LY-*)
  probe/            ffprobe wrapper: interface, real implementation, fake
  library/          scan → Artist → Album → Track model; flags (SC-*)
  ffmpeg/           find bundled/system binaries; version check
  encode/           plan and run conversions; staging; delete originals (EN-*)
  sync/             paced, ordered copy; conflict policy; cancel (SY-1..6)
  device/           metadata cleanup, dot_clean, eject; per OS (SY-7, SY-8)
  idfile/           build and write id files from tags or MB metadata (ID-1..3, 5, 6)
  musicbrainz/      rate-limited HTTP client (ID-4, ID-7)
  pipeline/         select → rename → encode → paced copy → id files → cleanup
  settings/         remembered preferences (NF-7)
  ui/               Fyne GUI; talks only to pipeline and library
  cli/              CLI; talks only to pipeline and library
docs/               user docs        docs/dev/   developer docs
scripts/            build, release and git-hook helpers
```

Rules:

- Engine packages never import `ui/` or `cli/`. Progress and questions (conflicts,
  release picks) go through small interfaces (`Reporter`, `Asker`). The GUI answers
  with dialogs, and the CLI with prompts or flags.
- Everything external sits behind an interface: exec (ffmpeg, diskutil, udisksctl,
  powershell), clock and sleep, HTTP. Filesystem tests use real temp dirs.
- `context.Context` carries cancellation everywhere.

### 4.1 GUI flows

1. **Add music to my JB7**: pick a source → its kind (Apple Music/iTunes ·
   VinylStudio export · any folder; guessed automatically, can be changed) → scan →
   library tree with warnings → pick albums → options (convert? suffix? `id` files
   from tags, MusicBrainz or none) → pick the JB7 drive → paced copy with live log →
   clean up → **Eject**.
2. **Shrink music**: pick the JB7 drive *or* the master library folder → summary
   → source filter, target format (only WAV/MP3 offered for a JB7 drive; FLAC
   recommended for a master library), bitrate and albums → convert in place or to
   a new folder → optionally delete originals.

**Advanced** holds the pause length, ffmpeg path, conflict defaults and metadata
cleanup. A beginner never needs to open it.

### 4.2 CLI

```
jb7                                        # the GUI
jb7 scan   <dir> [--json]
jb7 add    <source> <jb7-drive> [--kind itunes|vinylstudio|folder] [--album "Artist/Album" ...]
           [--to mp3 --bitrate 256k] [--suffix "[DL]"] [--id-files tags|musicbrainz|none]
           [--pause 0.5] [--on-conflict skip|overwrite|ask] [--eject]
jb7 shrink <dir> --from lossless|aac|all --to flac|aac|mp3|wav [--bitrate 256k]
           [--out <dir>] [--delete-originals]
jb7 idfile <album-dir>... [--source tags|musicbrainz]
jb7 eject  <drive>
```

## 5. Testing (NF-5)

- Unit tests for every engine package, table-driven, **porting the edge cases from
  the old tools' ~4,000 lines of Python tests**.
- Golden files for `id` output and directory layouts.
- MusicBrainz: recorded JSON fixtures behind `httptest.Server`; no live network in CI.
- ffmpeg integration on ubuntu, macos and windows runners, using tiny generated
  tones (`ffmpeg -f lavfi -i sine`). Tests check codec, bitrate, bit depth, tags and art.
- GUI tests with `fyne.io/fyne/v2/test`.
- Paced copy: a fake clock for logic and cancellation, plus one real-clock test
  that creation (birth) times strictly increase.
- **Gate: total statement coverage ≥90%**, measured on all packages. Only the
  one-line `main.go` is excluded. CI fails below the gate.
- `gofmt`, `go vet`, `golangci-lint`, `govulncheck`; the race detector in CI.
- What CI can't check (a real JB7, real drives, eject, a fresh Windows machine)
  goes in `docs/dev/LIVE-TESTS.md` for the owner, with expected results.

## 6. CI/CD and releases

| Workflow | Trigger | Does |
|---|---|---|
| `ci.yml` | **every push, any branch, and every PR** | lint → unit tests (race) → coverage gate → integration matrix ubuntu/macos/windows |
| `release.yml` | tag `vX.Y.Z` | CI first; native builds (macOS universal `.app` in `.zip`/`.dmg`, Windows x64 `.zip`, Linux x64 and arm64 `.tar.gz` plus AppImage), bundled ffmpeg, `SHA256SUMS`, GitHub Release with notes from commit subjects |
| `release.yml` (edge) | push to `main` after CI passes | the same builds as a pre-release `edge`, so the owner can try the tip on Mac and Linux |
| `docs.yml` | push to `main` touching `docs/` | publish docs to GitHub Pages |

- Third-party actions are pinned to commit SHAs. Dependabot runs for actions and
  Go modules.
- Repository rulesets: no force-push or deletion of `main`; `v*` tags can't be moved
  or deleted (the owner can bypass).
- Version scheme as in microcloud-ui: `Release X.Y.Z` commit + tag, then
  `Back to development: X.Y.(Z+1)-dev`. **Stable releases are the owner's call.**
- Signing: unsigned by default, with documented first-launch steps for macOS and
  Windows. Signing jobs run only when secrets are present. → Q3.

## 7. Documentation (NF-6)

```
README.md                 sells it and points onward: features, screenshot, download, 3-step start
docs/README.md            index: user guides, then "For contributors"
docs/GETTING-STARTED.md   download, first launch on each OS (Gatekeeper/SmartScreen), first run, eject
docs/ADD-MUSIC.md         from Apple Music/iTunes, from VinylStudio (export template), from any folder
docs/SHRINK-MUSIC.md      re-encoding a drive; which format to pick ("Not sure? MP3 256k")
docs/ID-FILES.md          what they are, tags vs MusicBrainz, fixing a wrong match
docs/CLI.md               every command and flag, exit codes, scripting examples
docs/HOW-THE-JB7-WORKS.md hardfi layout, naming, why paced copying, id format, codecs
docs/SETTINGS.md          every option, config file location per OS, ffmpeg path
docs/TROUBLESHOOTING.md   the usual failures, DRM, drive won't eject, wrong order on the JB7
docs/GLOSSARY.md          hardfi, id file, ALAC, lossless, bitrate, DRM, ...
docs/dev/DEVELOPMENT.md   build from source, tests, coverage, screenshots, hooks
docs/dev/REVIEW.md        the two-agent code review and the docs review
docs/dev/LIVE-TESTS.md    checks only the owner can run (real JB7 and drives)
docs/dev/RELEASING.md     releases, edge, ffmpeg updates, repository protection
```

The style rules are in `CLAUDE.md`. They follow microcloud-ui's: task-first,
second person, "Before you start", a default for the unsure, an **Advanced**
heading, no decision IDs in user docs, a glossary, and a footer back to the index.

## 8. Way of working (adopted from microcloud-ui)

- Tests in the same commit as the change; `make lint test` before every commit.
- **Two-agent code review** before every code commit (`docs/dev/REVIEW.md`). The
  session checks every finding itself, fixes the confirmed ones with a test, and
  says in the commit message what the review changed.
- **Docs review** by two agents: a technical user who knows audio files and the
  command line but not the JB7, and a newcomer who just bought a JB7. Their
  findings go to the owner as a proposal, and nothing is applied before a +1.
- Commit on `main` when a piece of work is done and green. Push only when asked.
  Releases only when the owner says so.
- Plain, concise reports: what changed, what was verified, what's left, and what
  wasn't tested.

## 9. Phases

| # | Phase | Delivers | Done when |
|---|---|---|---|
| 0 | Bootstrap | public repo, rulesets, Go module, Fyne hello-world, `make lint test`, hooks, CI with the coverage gate, release and edge workflows building all OSes, docs skeleton, REVIEW/LIVE-TESTS/RELEASING | green CI on 3 OSes; the owner runs an edge build on Mac and Linux |
| 1 | Core | `layout`, `probe`, `library`, `ffmpeg` | LY-*, SC-* tested |
| 2 | Writing to the JB7 | `sync`, `device` | SY-1..9 tested; **live test on a real JB7** by the owner |
| 3 | Encoding | `encode` with staging | EN-* tested on 3 OSes |
| 4 | id files | `idfile`, `musicbrainz` | ID-* tested; golden files |
| 5 | Pipeline + CLI | `pipeline`, `cli`, `settings` | all three old workflows runnable from the CLI |
| 6 | GUI | Fyne screens and dialogs, generated screenshots | GUI tests; the docs review's newcomer walkthrough passes |
| 7 | 1.0 | bundled ffmpeg, full docs, Pages site, signing if chosen | LIVE-TESTS signed off; the owner cuts 1.0 |
| 8 | B2 / B3 / BB1 (after 1.0) | research the layout from a real BB1 stick; B2/B3/BB1 device profiles; FLAC device copies; docs | live test on the owner's BB1 |

Each phase ships its docs. A phase isn't done until its user docs are written.

## 10. Open questions for the owner

Answered 2026-12-22:

- Q1 (layout): `Artist   Album` with three spaces is the JB7's own format;
  the filesystem is inflexible. → LY-1, §2.0.
- Q3 (signing): unsigned for now; Apple Developer ID if interest warrants it. → D11.
- Q4 (names): repo `jb7-toolkit`, app "JB7 Toolkit", binary `jb7`, MIT. → D12.
- Q5 (files): `plan.md` + `CLAUDE.md` as proposed. → D13.
- Q6 (old repos): archive them with a pointer, well after 1.0 and testing.

- Q2 (ffmpeg): our own audio-only LGPL build, bundled. → D4 accepted.
- Q7 (formats): the JB7 plays **only WAV and MP3**. FLAC is for a lossless master
  library on the computer, and for B2/B3 support later. → §2.0, SY-12, D16.
- Q9 (`id`/`idn`): the `id` format (ID-1) came from a forum post and the owner
  tested it on the JB7. `idn` is written by the JB7 itself (e.g. CD rips), so we
  don't write it. Neither appears in the old code beyond ID-1.
- Q10 (`_`): the JB7 doesn't support `_` (owner, from memory). → LY-2.

Open:

- **Q8. The real tree.** When the test JB7 is powered up, the owner will back up to
  a USB stick and let the session list it (names only, no audio) and, with
  permission, read its raw FAT directory entries (read-only, R1). That settles
  `hardfi/` vs `hardfi/music/` and what the JB7 writes. **This blocks Phase 2's
  live test, not Phases 0–1.**
- **Q11 (Phase 8).** A backup or export stick from the owner's BB1, listed the same
  way, to learn the B2-family layout.

## 11. Risks

| Risk | Mitigation |
|---|---|
| Fyne CGO builds are fiddly on some runners | Phase 0 proves the whole release matrix before any feature work |
| FAT32 timestamps have 2 s resolution for modify time; creation time is 10 ms | Verify on the real device in Phase 2 (LIVE-TESTS); adjust the default pause if needed |
| Third-party ffmpeg builds (trust, licence) | Pinned versions and SHA-256; LGPL builds; notices; the user can override the path |
| The owner doesn't use Windows | CI integration on `windows-latest`; a Windows beta tester before 1.0 |
| MusicBrainz policy and rate limits | ID-7 |
| A user's `hardfi` was made by an OS and the JB7 silently refuses it | SY-11 docs and checks; R1 research for detection |

## 12. Design decisions

| # | Decision | Rationale | Status |
|---|---|---|---|
| D1 | One app with two flows (Add music, Shrink music) plus a CLI, replacing the three tools | They share the library scan, naming, ffmpeg and device writes; one download and one manual for users | Proposed 2026-12-22 |
| D2 | Go + Fyne, a single binary | §3.2. Rust + egui was weighed on 2026-12-22: it has native file dialogs (`rfd`) and pure-Rust audio crates (`lofty`, `symphonia`). Go was kept because it is easier for the owner and the community to read and change, and builds faster. The native-dialog gap is closed with a Go native-dialog library (e.g. `ncruces/zenity`), evaluated in Phase 0 | Accepted 2026-12-22 (owner: "happy with Go") |
| D3 | ffprobe for all media inspection, replacing mutagen | One dependency we ship anyway; uniform across formats (G-6) | Proposed 2026-12-22 |
| D4 | Bundle our own audio-only, LGPL-only ffmpeg/ffprobe, built in CI from pinned source, with the source shipped in each release; lookup order configured → bundled → `PATH` | Beginners install nothing; small; no third-party binaries; licence obligations met by construction (§3.3) | Accepted 2026-12-22 |
| D5 | Every JB7 write goes through the paced copy, with encodes staged first | Fixes G-1; no half-written files on the device | Proposed 2026-12-22 |
| D6 | `id` files from embedded tags by default; MusicBrainz optional | Offline, fast; iTunes tags are good (G-3) | Proposed 2026-12-22 |
| D7 | ≥90% total coverage gate in CI, GUI included; only `main.go` excluded; exclusions need a D row | Owner's standard | Proposed 2026-12-22 |
| D8 | Way of working as microcloud-ui (§8): two-agent code review, docs review with an owner +1, commit on `main` when green, push and release only when asked | Owner's established practice | Proposed 2026-12-22 |
| D9 | Docs in `docs/` (users) and `docs/dev/` (contributors), published to GitHub Pages; docs ship with the feature | NF-6 | Proposed 2026-12-22 |
| D10 | Release channels: tagged releases cut by the owner, plus an `edge` pre-release from every green `main` | The owner can try each step on real hardware | Proposed 2026-12-22 |
| D11 | Unsigned builds; document the first-launch steps for macOS and Windows; signing jobs only run if secrets appear later | Owner: sign up for Apple Developer if interest warrants it | Accepted 2026-12-22 |
| D12 | Repo `moon127/jb7-toolkit` (public), app "JB7 Toolkit", binary `jb7`, MIT licence | Owner agreed | Accepted 2026-12-22 |
| D13 | `plan.md` (requirements, phases, decisions, Status) and `CLAUDE.md` (rules) at the repo root, rather than microcloud-ui's `agents.md` split | Owner agreed | Accepted 2026-12-22 |
| D14 | The device facts in §2.0 drive the design: FAT32-safe names (LY-8), drive checks (SY-11), warnings for unplayable formats (SY-12). A real JB7 backup tree is the layout fixture | Research 2026-12-22; the JB7's filesystem is inflexible (owner) | Proposed 2026-12-22 |
| D15 | The app never creates `hardfi`; it writes only into one the JB7 made, and otherwise stops with instructions | Owner: an OS-made `hardfi` is refused by the JB7 (FAT32 8.3 peculiarity) | Accepted 2026-12-22 |
| D16 | Master library (computer, lossless ideal) vs device copy (JB7: WAV/MP3 only). Device rules live in a `device` profile (formats, layout, naming, `hardfi`), JB7 first; B2/B3 later | Owner: the JB7 plays only WAV/MP3; B2/B3 support planned | Accepted 2026-12-22 |
| D17 | B2, B3 and BB1 support is Phase 8, after 1.0. From Phase 1 the engine is device-neutral and device rules sit only in profiles, so Phase 8 adds profiles rather than reworking the engine | Owner wants all three supported; they play FLAC and MP3 with a different layout; the owner has a BB1 (B2 code) to test on | Accepted 2026-12-22 |

## 13. Status

### Where things stand (2026-12-22)

- The source repos and microcloud-ui have been reviewed. This plan and `CLAUDE.md`
  are drafted. Q1–Q7, Q9 and Q10 are answered. JB7 research is in §2.0.
  B2/B3/BB1 support is recorded as Phase 8 (§2.8, D17).
- **Plan signed off (2026-12-22).** Go 1.27.5 and golangci-lint 2.16.0 are installed
  on the owner's Mac. The public repo `moon127/jb7-toolkit` was created with this
  plan as its first commit.
- **Now: Phase 0 (bootstrap).**
- Waiting on the owner: Q8, a JB7-made USB stick, when the test JB7 is powered up.
  Repo settings (rulesets) and publishing workflows need the owner's OK before
  they're switched on.
