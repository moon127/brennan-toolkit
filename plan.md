# Brennan Toolkit: plan, requirements and design log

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

### 1.1 Background: why the three tools exist (owner, 2026-12-22)

- **jb7-hardfi-encode** came first and was the main tool. It lets the computer do
  the conversion work, because the JB7 and B2 are slow at jobs like MP3 encoding.
  (The JB7 also has only **USB 1.1**, about 1 MB/s at best, so anything copied
  through the JB7 itself is slow too.)
- **vinylstudio-to-jb7** handles the owner's LP collection, recorded with a USB ADC
  in VinylStudio. The records are too precious to play everywhere, so the
  recordings go onto the JB7 instead.
- **itunes-to-jb7** extracts a large, old iTunes library. Tracks bought before
  Apple went DRM-free, and never re-downloaded, are still FairPlay-protected and
  can't be converted.

The unified app serves the same three uses: converting on the computer, getting
vinyl recordings onto the device, and getting an iTunes library onto the device.

**DRM (D18).** The app will **not** remove or work around DRM. Circumventing copy
protection is unlawful in the UK and US whatever the purpose, so this doesn't
depend on whether the app is signed. Instead it helps the user the lawful way:
protected tracks are detected (SC-5), listed per album, and skipped. The docs
explain how to get DRM-free copies, chiefly by re-downloading purchases from
Apple's purchase history, since Apple's catalogue has been DRM-free since 2009
(SC-9).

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

**Why an OS-made `hardfi` fails (R1, investigated 2026-12-22).** We read a
read-only image of the JB7 stick's raw directory entries and compared it with a
scratch FAT32 image on which macOS created the same folders.

FAT32 stores each name as an 8.3 "short name" (SFN). When the name doesn't fit,
there are also long-filename (LFN) entries before it. A lowercase name like
`hardfi` *can* be stored without an LFN: the OS writes the SFN `HARDFI` and sets a
"lowercase" flag (`NTRes` 0x08). macOS does this (seen), and Windows does the
same. **Linux differs** (corrected after the docs review): its default
`shortname=mixed` mode "stores a long name when the short name is not all upper
case", so a Linux-made `hardfi` probably *does* get an LFN. That may explain why
some users succeed. To verify (L-4).

| Name | Written by the JB7 | Written by macOS |
|---|---|---|
| `hardfi` | LFN `hardfi` + SFN `HARDFGHJ` | SFN `HARDFI`, lowercase flag, **no LFN** |
| `music` | LFN `music` + SFN `MUSICHAY` | SFN `MUSIC`, lowercase flag, **no LFN** |
| `playlists` | LFN + SFN `PLAYLHAW` | LFN + SFN `PLAYLI~3` |
| `Artist   Album` | LFN + SFN `VARIOITE` | LFN + SFN `VARIOU~2` |
| `id` | LFN `id` + SFN `ID   IYC` | SFN `ID`, lowercase flag, **no LFN** |

**Conclusion.** The JB7 always writes an LFN entry, even for short lowercase names.
It evidently looks names up through LFN entries only and ignores the lowercase flag.
An OS-made `hardfi` or `music` has no LFN, so the JB7 can't find it. Long names, such
as album dirs and track files, always get an LFN from any OS, which is why they
work. (The JB7's own SFNs are the first 5 characters, with space → `_`, plus a rising
3-letter counter: `GHJ`, `HAW`, `HAY`, `ITE`, `IYC`, … The JB7 evidently doesn't
care what the SFN is.)

Side findings from the macOS image:

- macOS wrote an AppleDouble `._name` file **beside every folder and file it
  created**, even for a plain `mkdir`. These take directory slots between the
  tracks. Deleting them afterwards leaves gaps that later writes can reuse, so they
  must not be created during a copy, or must be removed before any further write
  (SY-7, SY-17).
- Open: does the JB7 read an `id` file written by an OS (SFN only, no LFN)? The owner
  recalls the old tool's `id` files working (L-3).

Consequences:

- **1.0 behaviour (SY-11):** the app **never creates `hardfi` or `music`**. If they're
  missing, it stops and explains how to let the JB7 make a small backup first. (The
  old VS tool's `makedirs` would have created them: a latent bug, now fixed by
  design.) A cheap, unprivileged **heuristic** detects an OS-made `hardfi`: the JB7
  writes no file-system dates (it has a battery-backed clock, but its own
  hand-written firmware doesn't use it for files), so its dirs carry zero FAT modify dates (shown as 1970-01-01), while
  an OS-made one carries a real date. A mismatch gets a warning.
- **Later (R1, SY-13):** an exact check (raw read: does `hardfi` have an LFN?), and
  possibly a **"prepare this drive for the JB7"** action that writes JB7-style
  entries (LFN + SFN) for `hardfi/music/playlists` itself. That would remove the
  need to own a working JB7 just to make a stick. It writes raw disk sectors, needs
  admin rights and carries risk, so it needs its own D row and the owner's say-so.
  On Linux, the default mount mode already writes an LFN for lowercase names, so a
  `hardfi` made on Linux may be accepted as is. That would be a no-code route for
  Linux users (L-4).

### 2.0.1 A real JB7 backup stick (read 2026-12-22, read-only)

The owner made a partial backup from the test JB7 onto an 8 GB stick. What's on it:

```
/  (FAT32, MBR partition type DOS_FAT_32, 4 KB clusters)
├── MYDB                                   1.1 GB text database (see below)
└── hardfi/                                dates 1970-01-01: the JB7 writes no FS dates
    ├── playlists/                         empty
    └── music/
        └── Various   Ladykillers - 23 Tracks To Die For/
            ├── id
            ├── Garbage   Stupid Girl.wav
            ├── Sleeper   What Do I Do Now.wav
            └── … (10 of the album's 23 tracks: the backup was partial)
```

Findings:

1. **The layout is `hardfi/music/Artist   Album/`.** The `music` level is real, and
   there's a sibling `hardfi/playlists/` (Q8 answered). The old VS tool's `hardfi/`
   output only worked because its source already contained `music/`.
2. **The JB7's own track names have no track numbers.** On a VA album they're
   `Track Artist   Title.wav`, with the **same three-space separator**. No
   single-artist album was on the stick (its naming is presumably `Title.wav`, to
   confirm). The old tools' `NN Title.ext` names also work (owner).
3. **The JB7 seems to play in directory-entry order, not creation-time order.**
   All ten files share one creation time (2004-11-29 16:05:56), yet the raw
   directory order (`ls -f`) matches the track order in `id` exactly. On FAT, new
   entries are appended in the order files are created, so **sequential copying
   gives the right order on its own**. The pause may not be needed, and that is to
   be tested live (L-2). Consequence: deleting a file leaves a gap that the next new
   entry may reuse. Changing an album in place can therefore scramble its order, so
   an updated album is rewritten as a whole (SY-16).
4. **The `id` file**, as the JB7 writes it:
   - line endings are **`CR CR LF`** (`0d 0d 0a`) on every line, including the last;
   - line 1 is `Various / Album` (VA is spelled `Various`, not `Various Artists`);
   - lines 2 and 3 (year, genre) can be **empty**;
   - each track line is `Track Artist / Title`; plain `/` and ASCII `?` appear.
   It lists all 23 tracks even though only 10 files were backed up. The old VS tool
   writes `LF` endings and `Various Artists`, and the owner reports those work too.
   We'll match the JB7's own bytes (D19).
5. **WAV files are CD format**: PCM 16-bit, 44.1 kHz, stereo, with a minimal 44-byte
   header (`RIFF`/`fmt `/`data`, no `LIST` chunk). Device WAVs are written exactly
   like that (EN-7 revised).
6. **`MYDB` is Brennan's CD database (CDDB)**: about 2.9 million records, each a tab
   plus an 8-hex-digit disc ID, then the same lines as an `id` file (`Artist /
   Album`, year, genre, tracks), all with `CR CR LF` endings. The JB7 uses it to name
   CDs it rips. It **wasn't written by the backup**: it was already on the stick
   (owner). Brennan publishes it as a download and updates it **twice a year** (owner).
   Per forum posts (2021–22, unverified):
   - the JB7 loads an update from a burned CD-R via *CD Functions → Update CDDB*,
     which takes 10–15 minutes and can't be recovered if it freezes;
   - a B2 loads it from USB (*USB Functions → Load Database*) or downloads it
     itself from the *Maintenance* menu.

   It's a possible **offline metadata source** for `id` files, looked up by artist
   and album (ID-8). Brennan owns it, so the app would read a copy the user
   downloaded, never ship one.
7. **macOS writes to the stick as soon as it's mounted**: `.fseventsd/`, plus
   `.Spotlight-V100/`, which the user can't even read. The cleanup (SY-7) removes
   these, along with `.Trashes` and `._*`, unless macOS refuses while the drive
   is mounted: then they're left quietly (D52).

**The ground truth is a real JB7-made backup drive** (Q8). A listing of its tree,
with names only and no audio, becomes the layout fixture for the tests. Track and
album names are commercial CD titles, and the owner OKs the fixture before it's
committed.

**Master library vs device copy (owner, 2026-12-22).** The computer holds the
*master* library, ideally lossless (FLAC, or uncompressed WAV). The JB7 gets a
*device copy* in a format it can play: WAV or MP3. Every flow follows from that
split. Brennan's later **B2, B3 and BB1** play FLAC natively, and the owner plans to
support them (Phase 8, §2.8). Device rules therefore live in a **device profile**
(D16): a JB7 profile now, with B2/B3/BB1 profiles added later without reworking the
engine.

### 2.0.2 From the JB7 manual

The owner adds (2026-12-22): the JB7 runs on a small audio-processing chip, not a
general-purpose computer. Martin Brennan hand-coded its whole "OS", file system
included, in machine code, so its FAT behaviour is its own: assume nothing from
other devices, and test on a real unit.

Brennan's JB7 manual (https://cdn.shopify.com/s/files/1/0453/3144/7976/files/BrennanManual.pdf)
gives the menus (main menu → **USB Functions**):

- **Backup Music** backs up the *whole* library to a FAT32 USB drive. It's
  incremental, runs in the background, and can be interrupted and restarted. It's
  also how a second JB7 is loaded.
- **Restore Music** "recovers music from a backup USB hard drive". The owner
  believes it adds to what's on the JB7 rather than replacing it (L-6).
- **Play USB** plays from the USB drive. The remote's USB and HDD+USB buttons make
  the drive a separate source, or an extension of the internal disk. Whether this
  reads `hardfi/music` with `id` names, or any MP3s, is unknown (L-7).
- **Track/Album/Playlist to USB** and **CD to USB** (MP3) write to the **USB
  Directory** target: Automatic, Root, MP3, Mobile/audio, Music or a custom path.
- **Export Names / Import Names** write and read a `jb7 catalogue` text file of
  album and track names on the drive (possible future use).
- The JB7 compresses ripped CDs to MP3 in standby (Settings → Compression: none,
  128k, 192k or 320k). Uncompressed albums show a `p`.
- **S/W Upgrade** loads `JB1.hex` from a USB stick.

### 2.1 JB7 layout and naming (LY)

| ID | Requirement | From | Tier |
|---|---|---|---|
| LY-1 | Device layout: `hardfi/music/Artist   Album/<track>.ext`, with **three spaces** between artist and album; `hardfi/playlists/` beside it (§2.0.1) | VS, IT, owner, JB7 stick | 1.0 |
| LY-10 | Track names: JB7 style by default, with no number (`Title.ext`; VA `Track Artist   Title.ext`, three spaces), since play order comes from copy order (§2.0.1 #3). Optional `NN Title.ext` (the old tools' style, also works) | JB7 stick, owner | 1.0 |
| LY-8 | FAT32-safe names: drop `" * / : < > ? \ |`, control and invisible format characters (as the JB7 does: "What Do I Do Now?" → `What Do I Do Now.wav`), normalise to NFC, read non-UTF-8 tags as Windows-1252, no leading dots or spaces, no trailing dots or spaces, no Windows reserved names, names ≤255 UTF-16 units (shortening the title, then the artist, never " CD<n>" or the suffix, which is capped at 64 units; room is kept for a " (2)" mark), and names unique in their folder ignoring case (`Name (2)`). Still to do: paths within limits; files over 4 GB refused (D26) | new | 1.0 |
| LY-9 | Track filename = what the JB7 displays, with titles taken from tags where the filename is poor (e.g. iTunes `1-01 title.m4a`). The form is LY-10's (`Title.ext` by default; `NN Title.ext` optional) | new | 1.0 |
| LY-2 | Album dir name: `Artist   Album`; `_` replaced with `-` in **every** dir and file name written to the JB7 (the JB7 doesn't support `_`) | IT, owner | 1.0 |
| LY-3 | Multi-disc: file `D-NN Title.ext` → dir `Artist   Album CD<D>`, file `NN Title.ext` | IT | 1.0 |
| LY-4 | Optional dir suffix (off by default; `[DL]` the usual text, D38): `Artist   Album [DL]` | IT | 1.0 |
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
| SC-5 | DRM detection: `.m4p`, or a protected codec tag (`drms`, `drma`, `enca`) on any audio stream. An `.m4a`/`.mp4` that ffprobe can't read is "possibly protected (or damaged)", listed apart; an empty file or one with no audio isn't (D27) | IT | 1.0 |
| SC-6 | Per-album flags: small album (< N tracks, default 4), play order unknown (a track with no number in its tags or file name), contains DRM | IT | 1.0 |
| SC-7 | Summary: codec × count × bitrate range × compressible, and file type × DRM status | HE, IT | 1.0 |
| SC-8 | Select by artist (all albums) or by album; select all or none | IT, HE | 1.0 |
| SC-9 | DRM-protected tracks: an exportable list (artist, album, track) and a docs page on getting DRM-free copies lawfully (re-download from Apple's purchase history). No DRM removal (D18) | owner | 1.0 |

### 2.3 Writing to the JB7 (SY)

| ID | Requirement | From | Tier |
|---|---|---|---|
| SY-1 | **Ordered copy**: one file at a time, in track order, into a fresh album dir, so directory entries are created in play order (§2.0.1 #3). A configurable pause (default 0.5 s, as the old tool) stays until the live test L-2 shows whether it's needed | VS, JB7 stick | 1.0 |
| SY-16 | Updating an album already on the device rewrites the whole album dir in order (delete, then recreate), because a replaced file may land in a reused directory slot and play out of order | JB7 stick | 1.0 |
| SY-2 | **Every** write to a JB7 drive goes through SY-1, including iTunes imports (the old IT tool did a plain copy, see G-1) | new | 1.0 |
| SY-3 | Smart source: a files-only source → `dest/<source-name>/`; a source with subdirectories → mirror them | VS | 1.0 |
| SY-4 | Write into `dest/hardfi/` when the target is a JB7 drive | VS | 1.0 |
| SY-5 | Conflicts: an album dir already on the drive → skip (default) / replace whole / stop. CLI: `--existing`. (The old per-file choices are dropped: albums are only written whole, D31) | VS | 1.0 |
| SY-6 | Cancel at any time, including during the pause | VS | 1.0 |
| SY-7 | Clean up `.DS_Store`, `._*`, `.localized`, `Thumbs.db`, `.fseventsd/`, `.Spotlight-V100/` and `.Trashes/`; run `dot_clean` on macOS | VS, JB7 stick | 1.0 |
| SY-8 | Eject the drive: macOS `diskutil`, Linux `udisksctl` then `eject`, Windows Shell COM | VS | 1.0 |
| SY-9 | Live log, plus a per-file result | VS, HE | 1.0 |
| SY-10 | Confirmation before writing that lists flagged albums (DRM, small, untracked) | IT | 1.0 |
| SY-11 | **Never create `hardfi`** (the JB7 must make it). Check the target drive before writing: it must be FAT32 and already hold `hardfi`; otherwise stop and walk the user through letting the JB7 make a small backup first | owner | 1.0 |
| SY-13 | Exact check that `hardfi`/`music` were made by the JB7 (raw read: an LFN entry is present), and possibly a "prepare drive for the JB7" action that writes JB7-style entries (R1) | new | Later |
| SY-17 | No AppleDouble `._*` files or other stray entries are created inside album dirs during a copy (write data only; strip xattrs), so directory slots stay in track order | macOS image test | 1.0 |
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
| EN-7 | WAV for the **JB7**: exactly CD format (PCM 16-bit, 44.1 kHz, stereo, minimal 44-byte header, no `LIST` chunk), resampled and dithered if the source differs. WAV for the **master library**: keeps the source bit depth and rate (fixes G-5) | JB7 stick | 1.0 |
| EN-8 | Encode to a staging dir, then paced-copy (SY-1) when the target is a JB7 drive | new | 1.0 |
| EN-9 | Cancelling kills ffmpeg and removes the partial output | new | 1.0 |
| EN-10 | Optional conversion during "Add music" (e.g. ALAC → MP3 320k on the way to the JB7) | new | 1.0 |

### 2.5 `id` files (ID)

| ID | Requirement | From | Tier |
|---|---|---|---|
| ID-1 | Format, matching the JB7's own bytes (§2.0.1 #4): line 1 `Artist / Album` or `Various / Album`; line 2 year (may be empty); line 3 genre (may be empty); then one line per track (`Track Artist / Title` on VA albums); every line ends `CR CR LF`, including the last | VS, JB7 stick | 1.0 |
| ID-2 | Skip an album that already has an `id` file | VS | 1.0 |
| ID-3 | Source **embedded tags** (default; offline) | new (G-3) | 1.0 |
| ID-4 | Source **MusicBrainz**: search → exactly 1 exact-title match is used automatically → 2+ matches open a release picker (title, year, format, track count) → 0 matches open a manual artist search and release browser → if declined, offer fallback metadata → if declined again, skip | VS | 1.0 |
| ID-5 | Genre: the most-voted release-group tag (falling back to release tags), ignoring non-genre and non-ASCII tags | VS | 1.0 |
| ID-6 | Fallback metadata: year 1970, genre Unknown, titles from filenames | VS | 1.0 |
| ID-7 | MusicBrainz etiquette: 1 req/s, a User-Agent naming the app, version and repo URL, backoff on 503 | new | 1.0 |
| ID-8 | Source **Brennan's CD database** (`MYDB`, which the user downloads from Brennan, updated twice a year): offline lookup by artist and album, giving year, genre and tracks in the JB7's own spelling. The app reads the user's copy; we never ship it | JB7 stick, owner | Later (research) |

### 2.6 Distribution, UX and quality (NF)

| ID | Requirement | Tier |
|---|---|---|
| NF-1 | One download per OS (macOS universal, Windows x64, Linux x64 and arm64), no installs needed | 1.0 |
| NF-2 | ffmpeg/ffprobe bundled; lookup order: configured path → bundled → `PATH` | 1.0 |
| NF-3 | Beginner-first GUI: home screen with **Add music** and **Shrink music**; options for experts under **Advanced** | 1.0 |
| NF-4 | CLI with the same engine: `scan`, `add`, `shrink`, `idfile`, `eject`; `--json` output | 1.0 |
| NF-5 | ≥90% test coverage, enforced in CI on every push and PR | 1.0 |
| NF-6 | User docs (beginner + reference) and developer docs, kept in step with the code | 1.0 |
| NF-7 | Settings remembered between runs (last folders, pause, format) in the OS config dir, in the app (the CLI does what its options say; D39) | 1.0 |
| NF-8 | Homebrew tap; winget or Scoop | Later |
| NF-9 | Signed and notarised macOS build (see Q3) | Later |

### 2.8 B2, B3, B3+ and BB1 (B2, Phase 8; planned 2026-12-24)

The owner wants Brennan's later players supported: the **B2**, the **B3**, the
**B3+** (a B3 with a built-in USB DAC) and the portable **BB1**. They all run
essentially the same software (owner, 2026-12-24), so for now **one profile fits
all four**: "Brennan B2, B3, B3+ or BB1" (`b2`), split later only if one is found to
differ. They play FLAC natively and need no `id` files and no paced copy, so their
device copies can be lossless without the JB7's four-times-larger WAVs.

**What we know**, with where it comes from (✔ = Brennan's own pages, which agree
with the owner; ? = still to confirm on the owner's BB1):

- ✔ **Import** reads folders up to seven deep, and "the last two are used as the
  artist and album name" (with no parent folders the artist becomes, say, "USB
  C"). An optional top folder (`Music`) may hold only artist folders; an artist
  folder only album folders; an album folder tracks, a `.jpg` picture, and the
  `toc`/disc-ID files of a rip. Import is **incremental by name**: only what the
  player hasn't got is copied, so a renamed album comes in a second time, and a
  changed track under the same name isn't copied at all.
- ✔ **Track order comes from the names**: "Numbering the Tracks keeps them in the
  correct playing order – otherwise … alphabetical". The pattern is
  `NN Title.ext` (`01 Here Comes The Sun.flac`): two digits, a space, the title.
  This matches the owner's understanding (`01 <track name>`), and supersedes the
  unconfirmed `01 - Track Name` noted on 2026-12-23. No `id` file.
- ✔ **Names**: artist, album and track names, each with spaces and extension,
  "should not exceed 175 characters".
- ✔ **Formats played**: WAV, FLAC (what they rip to), MP3, and M4A "including AAC
  and ALAC". **Not** played: AIFF, WMA, Ogg Vorbis, Opus. (This corrects the
  2026-12-23 note that Apple Lossless isn't played.) ? Hi-res FLAC (24-bit, 96
  kHz and up), and WAV other than CD format.
- ✔ **Drives**: FAT32 (one page also allows FAT16; not NTFS), at most 2 TB, and
  **MBR, not GPT**. Don't mix JB7-style and B2-style backups on one drive.
- ✔ **Their own backups**: *Export to C* makes `b2Export/` holding `music/`
  (Artist/Album/tracks) and `playlist/`, read back with *Import USB C*.
  *Backup to C* makes a JB7-style `hardfi/` instead (read back with *Restore USB
  C*; "not a Brennan backup" means Restore was used on an Import-style drive).
  A B2 or B3 can also restore a JB7's own backup (B2: *USB Functions → JB7
  Functions → Restore USB C*; B3: *USB Functions → Restore JB7 Backup from USB
  A*), so drives `brennan add` makes today should already work. ? Whether the BB1
  has the JB7 restore too.
- ✔ **Tags**: none of Brennan's pages says they're read: the names come from the
  folders and files. So a compilation's track artists must be in the track
  names. ? Whether the player reads any tag at all (year, genre, art), and how it
  shows a compilation.
- ? **Cover art**: "a .jpg file, when available"; the name it looks for isn't
  given (`cover.jpg`, `folder.jpg`?), nor whether it uses art embedded in tracks.
- ? **Network (NAS) mode**: the player can be mounted on the computer over Wi-Fi.
  Not documented: the protocol (SMB?), the share's name and top folder (probably
  at `b2Export` or `music` level), whether files written there appear without an
  import or a *Scan Disk*, and what an interrupted copy leaves.
- ? **Playlists**: exported to `playlist/`, format unknown. Out of scope at first.

**The test plan without a CD drive.** The owner's BB1 has no music on it, and
there's no USB CD drive to rip with, so its own rips can't be exported. But
importing music *we* write and then exporting it gives a real BB1-made
`b2Export`, which is the ground truth for everything we write (Q11). What stays
unknown is only what a rip adds (its own names for CD tracks from Brennan's
database, and the `toc`/disc-ID files); we don't write those, so nothing waits on
them. The live tests (LIVE-TESTS, section "On the BB1") go in this order: import a
stick we made; export it back and read the export; restore a JB7 drive from
`brennan add`; then NAS mode.

| ID | Requirement | Source | Prio |
|---|---|---|---|
| B2-1 | A second device profile, `b2`, "Brennan B2, B3, B3+ or BB1", chosen in the CLI (`--device b2`, default `jb7`) and in the app (asked once, remembered in the settings, changeable). Everything device-specific stays in the profile (D16, D17) | owner | 1 |
| B2-2 | **Layout**: `b2Export/music/<Artist>/<Album>/NN Title.ext`, so a drive reads back with *Import USB C* like the player's own export. Two folder levels, no three-space join. A compilation's artist folder is `Various Artists` (Q-B2-3) | ✔, owner | 1 |
| B2-3 | **Track names** `NN Title.ext`, numbered in play order from 01 (three digits for an album of 100 or more). A compilation's tracks are `NN Artist - Title.ext`, as no tags are read (Q-B2-3). Multi-disc albums: Q-B2-4 | ✔ | 1 |
| B2-4 | **Names**: each name at most 175 characters with its extension, shortened as LY-5 does; characters FAT can't hold left out (`\ / : * ? " < > \|`), as for the JB7, and no trailing dots or spaces. `_` and accents are kept (no JB7 rules) unless the BB1 test says otherwise | ✔ | 1 |
| B2-5 | **Formats**: FLAC, MP3, WAV and M4A (AAC and ALAC) are copied as they are (a lossless master stays lossless and isn't converted). AIFF, WavPack, APE and other lossless sources become FLAC (lossless, bit for bit); Ogg, Opus and WMA become MP3 (or AAC: Q-B2-2). Hi-res FLAC as it is unless the BB1 can't play it | ✔ | 1 |
| B2-6 | **Cover art**: the album's picture written beside the tracks as `cover.jpg` (from a folder picture, or the tracks' own), JPEG, at most what the player shows well (Q-B2-5; D67: at most 500 x 500, made to fit) | ✔ ? | 2 |
| B2-7 | **Writing**: no `id` files, no pause, no ordered one-at-a-time copy needed, but still one album at a time into a fresh folder, each file written whole and checked (no half-written files), as for the JB7 | ✔ | 1 |
| B2-8 | **The drive**: FAT32 (or FAT16), MBR, at most 2 TB, checked before writing (D68: size and scheme warned about), with plain advice (and how to make one: the player can format a stick itself). The `b2Export/music` folders are made if missing (unlike the JB7's `hardfi`, D15; Q-B2-1). A drive holding a JB7 backup (`hardfi`) isn't given a `b2Export` too, and the other way round, without saying so | ✔ | 1 |
| B2-9 | **Incremental by name**: the same tags give the same names every time, so adding again copies nothing new on the player. Changing an album that's already on the player: the docs say to delete it on the player first (the player won't take a changed file with an old name) | ✔ | 1 |
| B2-10 | **NAS mode**: the player itself as a target, mounted over the network: albums written into its share at the right level, with the same names and checks. After the USB target works, and only once L-B5 shows how it behaves. Built (D75): `--device b2-share`; L-B6 to run | owner | 2 |
| B2-11 | **Docs**: "Put music on your B2, B3 or BB1" (task-first, as for the JB7), the device picker, NAS mode, and glossary terms; the JB7 pages keep working unchanged. Shown in the app and docs as **unconfirmed** until the BB1 live tests pass | NF | 1 |
| B2-12 | Later, not in Phase 8: playlists; reading a `b2Export` as a source to move albums between players (the scan already reads any folder); a separate profile for any one of the four that's found to differ | owner | 3 |

**What changes in the code.** The profile gains: two-level `AlbumPath`; a track
name rule (always numbered; compilations `Artist - Title`); a name limit (175);
`MakeMusicDir` (true for `b2`); `ArtFile` (`cover.jpg`); `Paced` (false); the
formats and conversions above (`Lossless: "flac"`); and the drive rules (FAT, MBR,
2 TB, no mixing). The writer reads these instead of assuming the JB7. `add`,
`eject` and the cleanup are otherwise unchanged; `shrink` and `fix` don't depend
on the device. The `hardfi` rule (D15), `id` files and the paced copy stay
JB7-only and must not regress (the JB7 tests run as before).

**Phase 8 steps.**

1. **Skeleton** (no hardware needed): the `b2` profile and its rules, the device
   picker, the writer and drive checks, tests on a FAT32 disk image as for the
   JB7, and the docs marked unconfirmed. Edge builds only.
2. **BB1, USB** (the owner): L-B1 to L-B4. Fix what they show; make the
   `b2Export` fixture from the real export (names only, owner OKs it).
3. **BB1, NAS** (the owner): L-B5, then B2-10 built to match.
4. Docs reviewed (two personas), the unconfirmed marks taken off what was
   tested, and a release when the owner agrees.

### 2.9 Fix my music (FX, proposed 2026-12-23)

The owner's idea (2026-12-23): old libraries merged over the years, and records
ripped with VinylStudio, are full of tag mistakes (an album marked "Part of a
compilation" when it's one artist's, an artist spelt two ways, missing years and
art). Add, Shrink and the JB7 all follow the tags as they are (D54), so the place
to fix them is the master library, once. A third home-screen button, **Fix my
music**, would find likely mistakes, propose corrections, and write the ones you
accept. It grows two things the app already has: the library check (read-only,
"Check your library") and the MusicBrainz lookup (now used only for `id` files).

| ID | Requirement | Source | Prio |
|---|---|---|---|
| FX-1 | Read a library (any kind the scan reads) and list likely tag problems per album, each with why it's suspect: see FX-2. Reading changes nothing | owner | 1 |
| FX-2 | Checks that need no network: a "compilation" whose tracks are all one artist; no album artist where tracks differ; the album title or album artist differing between tracks of one album; the same artist spelt differently across the library (case, "The", "&"/"and", accents, extra spaces); track numbers missing, repeated or with gaps; disc numbers missing or inconsistent; no year; no cover art; titles only in the file names (common in rips) | owner | 1 |
| FX-3 | Look an album up by its tags, track count and lengths, and propose its tags from the best match, with how sure the match is: MusicBrainz (no account; cover art from the Cover Art Archive) and Discogs (strong on vinyl pressings; on only once you've entered your Discogs personal access token in the settings, kept there and never shown or logged) | owner | 1 |
| FX-4 | Show each album's current tags beside the proposed ones, field by field; you accept or reject per album, per field, or a whole kind of fix at once ("all one-artist compilations"). Nothing is written without that | owner | 1 |
| FX-5 | Write only tags (and art), never the audio: each file is rewritten to a new copy beside it, and replaces the original only when its decoded audio is checked to be bit-for-bit the same and its new tags read back as wanted (as Shrink checks its copies, D33). A failure leaves the original as it was | safety | 1 |
| FX-6 | Every change is logged (file, field, old and new value) in the app's own folder, and the app can undo a run from its log, whole or album by album. Before changing anything it offers to back up the files it will change to a folder you choose | safety | 1 |
| FX-7 | Refuses, or warns hard about, folders another program manages (the Music app's or iTunes's own folder, as Shrink does; others per Q-FX7), where changing files behind its back leaves it showing the old details | safety | 1 |
| FX-8 | Formats whose tags can be written: FLAC (Vorbis comments, and pictures) first and most tested, as the master format for rips (below); MP3 (ID3v2), M4A (iTunes tags) and AIFF (ID3) too. WAV tags (`LIST INFO`, `id3 `) later, only if still needed: WAV rips go to FLAC with Shrink first | owner | 1 |
| FX-9 | CLI: `brennan fix FOLDER` with a dry run and the same review in text; GUI: the third home-screen button | NF | 1 |

Safety rules, the same as for deleting originals: nothing changes without an
explicit yes; nothing is half-written (a new copy, checked, then swapped); the
audio is never re-encoded; every change can be undone. Tests use generated
fixtures only, and the first live run is on a copy of a library.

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
  (`ncruces/zenity`: Win32 on Windows, the app's own NSOpenPanel on macOS (D70), zenity/kdialog/portal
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
  - rebuilt in CI whenever `ffmpeg/` changes (about 10 minutes); no build cache yet.
  The fallback, if the cross-OS build proves too fiddly in Phase 0, is pinned LGPL
  third-party builds, with their source links recorded.

## 4. Architecture

```
cmd/brennan/        main: no args → GUI; subcommand → CLI
internal/
  layout/           device-neutral naming: clean tag text, fit FAT32 limits, unique
                    names, parse track numbers and "Artist   Album" dirs (LY-*)
  device/           device profiles: the JB7's music dir, formats and naming (D16)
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
brennan                                    # the GUI
brennan scan   <dir> [--json] [--albums] [--drm-list FILE] [--kind ...] [--min-tracks N]
brennan add    <dir>... --to <drive> [--dry-run] [--yes] [--existing skip|replace|stop]
               [--pause 0.5s] [--numbered] [--kind ...]                     (built, D31)
               [--as auto|mp3|wav] [--bitrate 320k]                          (built, D32)
               [--id-files tags|musicbrainz|none]                            (built, D34)
               [--eject]                                                     (built, D35)
               [--suffix "[DL]"]                                             (built, D38)
brennan shrink <dir> [--as flac|aac|mp3] [--from lossless|aac|all] [--bitrate 256k]
               [--out <dir>] [--delete-originals] [--dry-run] [--yes]        (built, D33)
brennan idfile <album-dir>... [--source tags|musicbrainz] [--dry-run]        (built, D34)
brennan eject  <drive>                                                       (built, D35)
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
docs/SHRINK-MUSIC.md      re-encoding a drive; which format to pick ("Not sure? MP3 320k")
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
- Commit on `main` when a piece of work is done and green, and push it: CI and an
  edge build follow automatically (D22). Releases only when agreed with the owner.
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
| 8 | B2, B3, B3+ and BB1 (§2.8, planned 2026-12-24; after Fix my music) | the `b2` profile, device picker, writer and drive checks, FLAC device copies, docs (step 1, no hardware); then the BB1 live tests over USB, then NAS mode | B2-* tested on a FAT32 image on 3 OSes; LIVE-TESTS L-B1 to L-B5 pass on the owner's BB1 |
| 9 | Fix my music (§2.9; the owner wants it next: where it goes against 1.0 is Q-FX1) | `fix` package: checks, lookup, tag writing with its checks, undo log; `brennan fix`; the third home-screen button; docs | FX-* tested on generated fixtures on 3 OSes; the owner's live run on a copy of a library |

Each phase ships its docs. A phase isn't done until its user docs are written.

## 10. Open questions for the owner

**Phase 8 (B2, B3, B3+ and BB1), asked 2026-12-24.** Answered the same day
(owner): Q-B2-1 to Q-B2-6 as proposed; Q-B2-7: release Fix my music as **0.2.0**
first, then Phase 8 starts as 0.3.0-dev. The questions as asked:

- **Q-B2-1 (folders).** Write `b2Export/music/Artist/Album` (read back with
  *Import USB C*, like the player's own export), or plain `Music/Artist/Album`
  (Brennan's import guide)? And may the toolkit make those folders, where the JB7
  rule (D15) is never to? Proposed: `b2Export/music`, made if missing.
- **Q-B2-2 (formats).** Copy FLAC, MP3, WAV and M4A (AAC and ALAC) as they are,
  and convert only what the player can't play (lossless → FLAC, lossy → MP3)?
  Or offer "save space" too (FLAC → MP3 or AAC, for a small BB1 stick)?
  Proposed: as they are by default; "save space" as an option, MP3 320k as
  for the JB7.
- **Q-B2-3 (compilations).** Artist folder `Various Artists`, and track names
  `01 Artist - Title`? (As no tags are read, the track artist must be in the
  name.) Proposed: yes, checked on the BB1 in L-B1. **Answered (L-B2,
  2026-12-24): the BB1's own backup names them so.**
- **Q-B2-4 (multi-disc).** One folder per disc (`Album (Disc 2)`, numbered from
  01 each), or one folder with the discs in a row (`01`…`23`)? Proposed: one
  folder per disc, as the JB7 does. **Answered (L-B5, 2026-12-24): the BB1 names
  albums by folder, so one title over two discs shows as two albums, `… (Disc 1)`
  and `(Disc 2)`.**
- **Q-B2-5 (art).** `cover.jpg` beside the tracks, as the old export shows? Any
  size limit you know of? Proposed: `cover.jpg`, as it comes, checked in L-B1.
  **Answered (L-B1, 2026-12-24): shown full size on the BB1** (made to fit 500
  x 500, D67).
- **Q-B2-6 (names).** Keep `_`, accents and other characters (the JB7 rules
  are JB7-only), unless the BB1 shows trouble? Proposed: yes.
- **Q-B2-7 (when, and 1.0).** Phase 8 after Fix my music, as you said; before or
  after a 1.0 release? Proposed: step 1 (the skeleton) now, released as
  "unconfirmed" in edge builds; the BB1 tests when you're back with it.

Answered 2026-12-22:

- Q1 (layout): `Artist   Album` with three spaces is the JB7's own format;
  the filesystem is inflexible. → LY-1, §2.0.
- Q3 (signing): unsigned for now; Apple Developer ID if interest warrants it. → D11.
- Q4 (names): first `jb7-toolkit` (D12), then renamed to `brennan-toolkit` because B2/B3/BB1 support is planned (D21).
- Q5 (files): `plan.md` + `CLAUDE.md` as proposed. → D13.
- Q6 (old repos): archive them with a pointer, well after 1.0 and testing.

- Q2 (ffmpeg): our own audio-only LGPL build, bundled. → D4 accepted.
- Q7 (formats): the JB7 plays **only WAV and MP3**. FLAC is for a lossless master
  library on the computer, and for B2/B3 support later. → §2.0, SY-12, D16.
- Q9 (`id`/`idn`): the `id` format (ID-1) came from a forum post and the owner
  tested it on the JB7. `idn` is written by the JB7 itself (e.g. CD rips), so we
  don't write it. Neither appears in the old code beyond ID-1.
- Q10 (`_`): the JB7 doesn't support `_` (owner, from memory). → LY-2.

- Q8 (the real tree): a JB7 backup stick was read on 2026-12-22. → §2.0.1.
- Q12 (`MYDB`): it was already on the stick, not written by the backup. It's
  Brennan's downloadable CD database, updated twice a year. → §2.0.1 #6, ID-8.

Open:

- R1 (raw entries): investigated 2026-12-22 from a read-only image. The JB7 always
  writes LFN entries, and OS-made `hardfi`/`music` have none. → §2.0 "Why an OS-made
  `hardfi` fails".
- **Live tests for the owner, when the JB7 is next on** (they go into
  `docs/dev/LIVE-TESTS.md` in Phase 0):
  - L-2: copy an album sequentially with no pause, and check the play order;
  - L-3: does the JB7 read an `id` file written by an OS (no LFN)?
  - L-4: is a `hardfi` made on Linux with the default mount accepted?
- **Q13.** A single-artist album backed up by the JB7, to confirm its track naming.
- **Q11 (Phase 8).** A backup or export stick from the owner's BB1, listed the same
  way, to learn the B2-family layout. (2026-12-24: the BB1 has no music and there's
  no CD drive, so this comes from L-B2: import what we write, export it back.)

Fix my music (§2.9, Phase 9). Answered 2026-12-23 (owner): the suggestions below
are agreed, with these changes. **Q-FX3:** Discogs as well as MusicBrainz, enabled
by a token in the settings. **Q-FX6:** an undo log, and undo from it in the app,
and an offer to back up before changes. **Q-FX7:** once WAV tracks are exported
from VinylStudio, the owner doesn't change them there (only a few LPs done so far,
an ongoing project), and may move to VinylFlow (vinylflow.app), so the app fixes
the exported files. **Q-FX4** changes as a result: the rips are WAV, so WAV tags
are written (FX-8). Then (owner, same day): WAV was chosen only because the JB7 plays it, and isn't
a master format to keep; rips will be **FLAC masters** from now on. VinylStudio
exports FLAC (and WAV, MP3, Ogg, AIFF; AAC, CAF and Apple Lossless on a Mac), and
VinylFlow FLAC, MP3 or AIFF, so FLAC suits either. The rip-to-JB7 path becomes:
export FLAC tracks → **Fix my music** (tags, art) → **Add** (Best sound puts them
on as CD-quality WAV). The few LPs already ripped as WAV go to FLAC with Shrink
(lossless, checked; **Copy the rest as it is** for a whole new folder), and Fix my
music then tags them from their folder names (`Artist   Album`, as the old
`vinylstudio-to-jb7` read them) and a lookup. So **Q-FX4** is: WAV tags later, if
at all. Still to see: a sample FLAC export from VinylStudio (or VinylFlow), listed
with ffprobe, to learn which tags it fills in.
The questions as first asked:

- **Q-FX1 (when).** Before 1.0, as part of it, or as the first thing after it?
  Proposed: first after 1.0, so 1.0 isn't held up, unless you want 1.0 to have it.
- **Q-FX2 (checks).** Which of FX-2's checks matter most to you, and what's
  missing? Proposed first: one-artist compilations, artist spellings, album
  artist, track and disc numbers, art.
- **Q-FX3 (where corrections come from).** MusicBrainz only (no account needed,
  as now), or Discogs too? Discogs is strong on vinyl pressings but needs a
  personal access token from your Discogs account. Proposed: MusicBrainz first;
  Discogs later if MusicBrainz misses your records.
- **Q-FX4 (WAV).** WAV has no standard tags (some programs add `LIST` or `id3 `
  chunks). Leave WAVs alone, or write an `id3 ` chunk? Proposed: leave them, and
  say so.
- **Q-FX5 (how tags are written).** With our ffmpeg (copy the audio stream, new
  tags; slower, as each file is rewritten, but nothing new to trust), or a Go tag
  library (in place and fast, but a new dependency writing into your files).
  Proposed: ffmpeg, with the audio checked bit for bit before the swap.
  **Answered, then changed** (D58): ffmpeg was tried first and lost tags on real
  files, so the owner chose our own writer (2026-12-24), which changes only the
  tag data and copies the rest unchanged.
- **Q-FX6 (undo and backups).** Where should the undo log live: beside the music
  (`.brennan-fix-log`) or in the app's own folder? And keep the original files in
  a backup folder too, or rely on the log? Proposed: the log in the app's folder,
  plus an optional backup folder.
- **Q-FX7 (other programs).** Do you re-export from VinylStudio, which would undo
  fixes made to its exported files? If so, should the app write a list of
  corrections to make in VinylStudio instead, for those albums? Any other program
  whose folders should be refused (Plex, Roon, foobar2000 keep their own
  databases but reread tags)?
- (Owner, 2026-12-23: VinylStudio already names exports `Artist   Album/…`; the
  B2 family uses `Artist/Album/…`. Device layouts come from the profile and the
  tags, so master folders needn't match any player; suggested master layout
  `Artist/Album/01 Title.flac`. Renaming per Q-FX8 is a likely later option, to
  tidy JB7-style master folders once tags are fixed.)
- **Q-FX8 (renaming).** Once tags are fixed, rename files and folders to match
  them (`Artist/Album/01 Title.flac`), or leave names alone? Proposed: names left
  alone at first; renaming as a later option.
- **Q-FX9 (scope of a run).** A whole library at once, or album by album as you
  go? Proposed: the whole library is checked, and you review it album by album,
  writing as you go, so a long session can stop and resume.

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
| D7 | ≥90% total coverage gate in CI, GUI included; only `main.go` excluded; exclusions need a D row. *Amended 2026-12-22:* the gate runs on Linux and macOS, so Windows-only files (`//go:build windows`) aren't measured. Keep them to a few lines with no branches, and have a test that runs them on the Windows CI job (the first is `internal/ffmpeg/hide_windows.go`, run by `TestExecRuns`) | Owner's standard | Proposed 2026-12-22 |
| D8 | Way of working as microcloud-ui (§8): two-agent code review, docs review with an owner +1, commit on `main` when green, push and release only when asked | Owner's established practice | Proposed 2026-12-22 |
| D9 | Docs in `docs/` (users) and `docs/dev/` (contributors), published to GitHub Pages; docs ship with the feature | NF-6 | Proposed 2026-12-22 |
| D10 | Release channels: tagged releases cut by the owner, plus an `edge` pre-release from every green `main` | The owner can try each step on real hardware | Proposed 2026-12-22 |
| D11 | Unsigned builds; document the first-launch steps for macOS and Windows; signing jobs only run if secrets appear later | Owner: sign up for Apple Developer if interest warrants it | Accepted 2026-12-22 |
| D12 | Repo `moon127/jb7-toolkit` (public), app "JB7 Toolkit", binary `jb7`, MIT licence | Owner agreed | Superseded by D21 |
| D13 | `plan.md` (requirements, phases, decisions, Status) and `CLAUDE.md` (rules) at the repo root, rather than microcloud-ui's `agents.md` split | Owner agreed | Accepted 2026-12-22 |
| D14 | The device facts in §2.0 drive the design: FAT32-safe names (LY-8), drive checks (SY-11), warnings for unplayable formats (SY-12). A real JB7 backup tree is the layout fixture | Research 2026-12-22; the JB7's filesystem is inflexible (owner) | Proposed 2026-12-22 |
| D15 | The app never creates `hardfi`; it writes only into one the JB7 made, and otherwise stops with instructions | Owner: an OS-made `hardfi` is refused by the JB7 (FAT32 8.3 peculiarity) | Accepted 2026-12-22 |
| D16 | Master library (computer, lossless ideal) vs device copy (JB7: WAV/MP3 only). Device rules live in a `device` profile (formats, layout, naming, `hardfi`), JB7 first; B2/B3 later | Owner: the JB7 plays only WAV/MP3; B2/B3 support planned | Accepted 2026-12-22 |
| D17 | B2, B3 and BB1 support is Phase 8, after 1.0. From Phase 1 the engine is device-neutral and device rules sit only in profiles, so Phase 8 adds profiles rather than reworking the engine | Owner wants all three supported; they play FLAC and MP3 with a different layout; the owner has a BB1 (B2 code) to test on | Accepted 2026-12-22 |
| D18 | No DRM removal or circumvention, now or later. Protected tracks are detected, listed (exportable) and skipped, and the docs explain the lawful route to DRM-free copies | Circumvention is unlawful in the UK and US whatever the purpose; the owner raised it 2026-12-22 | Accepted 2026-12-22 |
| D19 | Device output copies the JB7's own conventions from the real stick (§2.0.1): `hardfi/music/`, JB7-style track names, ordered copy with album rewrites, `id` files with `CR CR LF` and `Various`, CD-format WAV. The old tools' variants that also work stay as options | Ground truth beats the old tools' assumptions; matching the device's own bytes is the safest choice for an inflexible firmware | Accepted 2026-12-22 |
| D20 | Windows ships **two programs** from the same code, in one download: `Brennan Toolkit.exe`, the app (linked `-H windowsgui`, so a double-click opens no console window; built with `cli.AppOnly=true`, so it always opens the app and treats arguments, e.g. from drag and drop, as reserved for later), and `brennan.exe`, the command line (an ordinary console program; double-clicked from Explorer, it says to open the app instead and waits for Return, so no stray console window that would kill the app if closed). macOS and Linux keep one `brennan` program that does both. Rejected: one GUI-linked `.exe` that attaches to the parent console (built, then dropped after code review: Command Prompt and PowerShell don't wait for GUI programs, so the prompt returns mid-copy, scripts lose the exit code, keyboard input is shared with the shell, and errors from a drag-and-drop run vanish); a `brennan.com` console launcher (odd for beginners, flagged by some antivirus); one console program that hides its window (a console flashes on every launch) | Safe CLI behaviour for device writes, and an obvious double-click target for beginners. Godot ships the same pair | Accepted 2026-12-22 (owner chose option A) |
| D21 | Rename to **Brennan Toolkit**: repo `moon127/brennan-toolkit`, app "Brennan Toolkit" ("Toolkit for Brennan players"), command `brennan`, MIT. The brand is used descriptively, with an "Unofficial: not made by, endorsed by or affiliated with Brennan" disclaimer in the README, the docs, the app and the CLI help, and no Brennan logo | The app will serve the B2/B3/BB1 too (D17), so a JB7-only name would mislead. The brand in the repo name helps people find it, and the disclaimer avoids implying it's official. Renamed before any release, while it was cheap | Accepted 2026-12-22 (owner chose option A) |
| D22 | Push to `main` whenever work is done and green. CI runs on every push, and every green `main` becomes an edge build automatically. Tagged releases are cut only when the owner and session agree | Owner, 2026-12-22: "auto push to edge and CI and we agree when to push releases like I did for microcloud" | Accepted 2026-12-22 |
| D23 | Edge builds: `edge.yml` runs on every push to `main`. It calls `ci.yml` without the macOS test job, then builds with `make dist` (`scripts/package.sh`) on Linux x64 and arm64 (on Ubuntu 22.04, glibc 2.35, so Debian 12 and Raspberry Pi OS Bookworm can run them; 24.04 builds needed 2.38) and Windows x64, and in a **separate macOS job** that runs the tests first and builds a universal `.app`. `scripts/publish-edge.sh` replaces the files on one rolling `edge` pre-release, then updates the notes and moves the `edge` tag (creating either if missing). The macOS download is published by its own job, so a macOS job stuck in GitHub's queue holds nothing else up. Nothing is published if `main` has moved on. Downloads: `brennan-linux-<arch>.tar.gz`, `brennan-windows-x64.zip` (both programs, D20, checked by `pe-subsystem.py`), `brennan-macos-universal.zip` (ad-hoc-signed `Brennan Toolkit.app`, **macOS 13 or later**: Go 1.27's minimum, set explicitly so cgo code doesn't target the build machine's macOS, and checked with `vtool`), each with `LICENSE`, `THIRD_PARTY_LICENSES.txt` (every licence file in every module for all three systems, subfolders included for Fyne's fonts and GLFW's C code, plus Go's own) and a `.sha256` per file. `ci.yml` no longer runs separately for `main` | GitHub repeatedly had no macOS arm64 runner (jobs cancelled after 15 minutes, or queued for hours), which must not block the other systems; one build path (`make dist`) for edge and, later, releases Amended 2026-12-23: the macOS job is best effort (GitHub often cancels it for lack of machines, and the other builds still publish), so a tag needs an edge run whose `build-macos` succeeded (RELEASING step 1); and on a Mac, `make test` runs the script tests with `/bin/bash` 3.2, which GitHub's Mac machines use, after 0.1.0's first tag reached the release with a 3.2-only script bug its edge macOS job never ran | Accepted 2026-12-22 (owner +1) |
| D24 | The ffmpeg build (realises D4): ffmpeg 9.1 and LAME 3.100, pinned by SHA-256 in `ffmpeg/build.sh`, with ffmpeg's release signature checked in CI against a committed key with a pinned fingerprint. `--disable-everything --disable-autodetect --disable-network`, then only the demuxers, decoders, encoders, muxers, parsers and filters listed in the script (plus the lavfi `sine` source, so tests can use our own build). Linux built natively on Ubuntu 22.04 (x64, arm64), Windows cross-compiled on Linux with mingw-w64 and linked statically, macOS universal (macOS 13) via `lipo`. `ffmpeg/smoke-test.sh` checks the licence and configuration and round-trips every format, on each system including Windows. The workflow keeps the binaries and an `ffmpeg-source` artifact; bundling into edge and release builds followed (D30) | Built locally on macOS (both architectures, about 3.7 MB each, all smoke tests pass on both slices; Homebrew's GPL build fails the licence checks as it should). One build script for all systems keeps the source offer simple. *Amended after review, same day:* zlib 1.4 (pinned, static) added with the JPEG, PNG and BMP decoders, because the MP3 and M4A writers can't copy cover art they can't size; more PCM decoders (8-bit, 64-bit float, A-law, µ-law); `ffmpeg/testdata/` fixtures read and art-copied in the smoke test; `ffmpeg/check-linkage.sh` fails a build that needs a non-system library or glibc above 2.35; the signature check accepts only the pinned key | Accepted 2026-12-22 |
| D25 | Releases: a tag `vX.Y.Z` (or `vX.Y.Z-rc.N`, a pre-release) on `main` runs `release.yml`: the full CI including macOS, builds of all four downloads with `make dist` (the Linux build must report the tag's version), then `scripts/publish-release.sh` makes a **draft** GitHub release with a `.sha256` per file and notes from the commit subjects since the last stable release. A `gate` job checks the tag before any build. It refuses tags not on `main`, malformed tags, a tag moved while the builds ran, already-published releases, and carrying on when GitHub can't say whether the release exists; the build gets the tag's version explicitly and must report exactly it, on glibc 2.35 at most | Stable releases are the owner's call (D22): a draft adds a second gate, since publishing is a separate, deliberate step by the owner, and a mistaken tag can't publish anything. Unlike edge, a release waits for every system (no rolling partial uploads), so the macOS build is in the main matrix | Accepted 2026-12-22 (workflow built; no release cut) |
| D26 | Names on the device are built from parts. Each tag value is cleaned on its own (`layout.Clean`: Windows-1252 for non-UTF-8, NFC, illegal, control and format characters dropped, whitespace collapsed), then the device's replacements, then a stand-in ("Unknown Artist", "Unknown Album", "Unknown Track") if nothing is left. The parts are shortened to fit (title first, but keeping half the room), joined with the separator, and finished (`layout.Finish`). Every name is then claimed in its folder (`layout.Taken`, ignoring case), so repeated titles become `Intro (2).mp3`. Profiles are built fresh by `device.JB7()` and looked up by ID | Code review found that cleaning the joined name let "AC / DC" become "AC  DC", which reads back as a separator; that shortening the joined name cut " CD2" so discs merged; that empty tags lost the separator; and that repeated titles, common with JB7-style names (no number), would overwrite each other. A mutable package-level profile could be changed for every caller | Accepted 2026-12-22 |
| D27 | The library scan (`internal/library`, with `internal/probe`). Every folder holding audio is an album, or one disc of one: "CD1" and "Disc 2" folders join their parent, and loose files at the top take the chosen folder's name. Names come from the folders or the tags, by source kind (§4.1, `Options.Kind`, later a `--kind` flag): Auto reads "Artist   Album" directly under the root and anywhere in a JB7's `hardfi/music`; Artist/Album at depth 2, unless every track's tags agree on another artist (so `Downloads/Bandcamp/Album` isn't by "Bandcamp"); and the tags elsewhere, with folder names as the fallback. VinylStudio forced on a name without the separator falls back to the tags. A "[DL]"-style suffix is kept in `Album.Suffix` (LY-4); a JB7 "Album CD2" sets `Album.Disc`. An artist folder named Various, Various Artists, VA or Compilations, or mostly-compilation tags, makes a compilation, shown as "Various Artists". A track's number comes from its tags, else up to three leading digits of its file name; its title and artist from its tags, else its file name without the number (and, in a JB7 "Artist   Title" name, split at the spaces). Play order: disc (none counts as 1), numbered before unnumbered, number, then natural name order, except that in a JB7 backup unnumbered tracks keep the folder's own entry order, the order the JB7 plays (so they aren't "order unknown"). `Album.Parts()` splits by disc, one device folder each. A `hardfi` folder is scanned into when it's chosen itself or nothing else beside it could hold music. Hidden entries (and on Windows, files marked hidden), Windows system folders are skipped; folders that can't be opened and broken links are listed. If ffprobe is missing or not allowed to run, the scan stops with an error. ffprobe is asked for raw tag bytes (`string_validation=ignore`), read as Windows-1252 where they aren't UTF-8. Every file is probed up front. Left for later: reading a JB7 album's `id` file for its order (the entry order only survives on the JB7's own FAT drive, not in a copy on another disk), and a probe cache keyed on path, size and time | Two code reviews and two verification passes. Their main findings: a missing ffprobe made every iTunes file "protected"; JB7-style names (no numbers) flagged every album; folder names beat tags where they're wrong; ffprobe's default replaced Latin-1 bytes before we could read them; disc folders became albums; a JB7 backup inside a library hid the rest of it, while one scanned from its `hardfi` folder was named "music"; untagged JB7 compilation tracks lost their artist; the play order wasn't a consistent ordering. "Possibly protected" is apart from "protected" because, with ffprobe, real FairPlay files are readable and show their tag, so an unreadable file is more often damaged | Agreed 2026-12-22 (owner, with the SC-5 wording) |
| D28 | (macOS: the app's own `NSOpenPanel` since D70.) Native file and folder pickers with `github.com/ncruces/zenity` (MIT, no cgo, adds no linked libraries): the system's own dialogs on Windows, `osascript` on macOS, `zenity`/`qarma`/`matedialog` on Linux, falling back to Fyne's dialog when none is installed | Fyne's own dialogs are drawn inside the window and are awkward for picking folders, which is the main thing users do (a library, a JB7 drive). Evaluated 2026-12-22: v0.10.15 builds for all three systems with cgo off | Agreed 2026-12-22 (owner; wired up with the GUI, Phase 6) |
| D29 | `brennan scan FOLDER` (NF-4) reports what's in a library and changes nothing. Plain output: a summary line, a formats table (friendly codec names, bitrate range), a file-types table with whether the JB7 plays each, the albums that need a look (SC-6) and a DRM sentence; `--albums` lists every album with its JB7 folder name(s), from the device profile. `--json` gives the whole result (summary, albums, tracks, skipped folders) with snake_case keys, empty arrays rather than null, and seconds and bits per second as numbers; documented in `docs/CLI.md` and kept stable, adding keys but not renaming them. `--drm-list FILE` writes the SC-9 CSV and refuses a music-file name. `--kind` (shared with `add` later), `--min-tracks`, `--ffmpeg`. Progress is drawn on stderr only when it's a terminal. The CLI prints its own errors as "Error: …"; exit codes: 0 done (flags don't count as failure), 1 error, 130 stopped with Ctrl-C. Ctrl-C is caught only for commands, not the GUI, and only once. `ffprobe -version` runs before the scan. The JSON carries `"schema": 1` | Code review: `--drm-list` could overwrite any non-music file (now a new `.csv` or our own earlier list, written by rename); an ffprobe that starts but can't work made every file "possibly protected"; Ctrl-C stopped quitting the GUI; a Ctrl-C at the very end could report fine tracks as damaged. Left for later: tables measure characters, so wide (CJK) names misalign; the folder column shows names before clashes get " (2)"; JB7 "Album CD1/CD2" folders count as two albums; usage errors exit 1, not 2; no BOM in the CSV for Excel on Windows. Why: one scan behind the GUI's library screen and the command line. A scan reports, so problems in the library aren't errors; scripts get JSON rather than parsing the tables. The JB7 folder column shows what a user will see on the device before anything is written | Proposed 2026-12-22 |
| D30 | Every download carries our ffmpeg and ffprobe beside `brennan` (in `Contents/MacOS` on macOS, signed before the app), with an `ffmpeg-licenses` folder; `ffmpeg-VERSION-HASH-source.tar` (the three tarballs and `build.sh`; HASH from `build.sh`, so a changed pin gives a new name and an older edge download keeps its sources) is attached to every edge build and release, and nothing is published without it (and it alone never counts as a build). The edge and release workflows get the binaries through a shared composite action that restores them from the Actions cache (keyed on target and `ffmpeg/build.sh`) or builds them, then smoke-tests and linkage-checks them either way; Linux and Windows in their own jobs on Linux, macOS inside its own build job. `package.sh` refuses to package without ffmpeg, runs each bundled program, checks the version and (macOS) both architectures | Realises D4's "nothing else to install". The ffmpeg workflow's artifacts last only 30 days, and a cross-workflow download would tie edge builds to its last run; the cache is refilled by every edge build and is readable from release tags. Building macOS ffmpeg in the macOS job keeps D23's rule that a missing macOS runner holds up nothing else. Code review: the source file alone could move the edge tag; one failed ffmpeg leg blocked every Linux and Windows download (each leg now needs only its own); releases now build ffmpeg fresh, since any job on `main` can write the cache; the macOS edge job gets 60 minutes for a cache miss; the Windows linkage check gets its tools on a cache hit too; the cache key includes the build action; the signature is cached with the source, so an ffmpeg.org outage can't stop a publish | Proposed 2026-12-22 |
| D31 | Writing to the JB7 (Phase 2): `internal/drive` (device-neutral) checks a drive and writes albums; `internal/transfer` plans which albums go and their names; `brennan add` drives them. A drive must be FAT and already hold the profile's music folder, found from the drive, its `hardfi` or `hardfi/music`; nothing is created above an album folder. Folders that carry a real date get a warning (the JB7 writes none). An album is written into a new folder: the `id` file first (as the JB7 orders its own), then each track, one at a time in play order, fsynced, then the `._` file macOS makes for it deleted before the next file is created. Error or cancel removes the unfinished album. An album on the drive is skipped by default, or replaced whole (SY-16), or stops the run; SY-5's per-file choices are dropped, since albums are only ever written whole. For now only albums whose tracks are all MP3 or CD-format WAV go; the rest are listed with reasons. A source on the drive, or holding its music folder, is refused. Names: the JB7 profile gains `ASCIIOnly` (accents folded: "Björk" → "Bjork") and `LongNamesOnly` (a track name an OS would store as an 8.3 name only, such as `intro.mp3`, gets its play-order number). The `id` file is made from tags (ID-1, ID-3), or a single-disc source's own is kept. The pause stays at 0.5 s until L-2 | Tested on a FAT32 image written by macOS: the kernel tags every new file with `com.apple.provenance`, and the msdos driver then writes `._name` at creation; removing the attribute doesn't remove the file. Deleting each one straight away keeps the tracks contiguous in play order, as each next file reuses the freed slot. The same image showed macOS writing no long name for `intro.mp3`, `ABBA.mp3`, `1979.mp3` or `id` (§2.0), and the JB7 finds names only through long names. 1.5 million lines of the JB7's own CD database hold no non-ASCII byte ("Bjork", "Motorhead", "Sigur Ros"), so plain ASCII is what its firmware is known to display. The JB7's own album folder lists `id` before the tracks. Code review (two agents) changed: albums are written into a `Brennan Toolkit unfinished album` folder, checked to hold exactly the files written (a late `._` file is removed), then renamed into place, so a replaced album's old copy is deleted only once the new one is whole, and a cancel or failure leaves the drive as it was; "already on the drive" means the same album (the `id` files' first lines, or half the track names), not just the same name, so a different album with the name gets " (2)" instead of being skipped or replaced; `--existing stop` refuses before writing; copy-protected and unreadable tracks are left out and the album goes (SY-12; the scan docs already said so); names with no ASCII letters, and files over 4 GB, are refused; a source's own `id` file is kept only when plain ASCII with a line per track; the same album given twice goes once; only `hardfi` is checked for a date (Linux dates `music` when albums are added); a drive named `HARDFI`, a path inside an album, and FUSE/9p mounts get their own handling; Ctrl-C at the question stops; `--pause 0.5` is seconds. Flags: `--to DRIVE`, so converting will be `--as mp3` | Proposed 2026-12-22 |
| D32 | Converting on the way (Phase 3 start, EN-2, EN-6 to EN-10, SY-12): `internal/encode` runs ffmpeg; `transfer` decides per track; `brennan add` converts each album into a new temporary folder on the computer (EN-8), one track per processor at a time, then writes it as before (D31). `--as auto` (default) copies MP3s and CD-format WAVs and converts the rest to MP3; `--as mp3` converts CD WAVs too (to save space); `--as wav` converts the rest to CD WAV (lossless sources stay lossless; lossy ones gain no second lossy generation). MP3s are always copied: re-encoding one only loses quality. `--bitrate` 128k–320k, the LAME CBR rates, default 320k (SY-12). MP3s: 44.1 kHz stereo, ID3v2.3, the source's tags and first picture (converted again without it if ffmpeg can't copy it). CD WAV (EN-7): `pcm_s16le` 44.1 kHz stereo, triangular dither, no tags, a plain 44-byte header. Mono goes to both channels at its own level, more channels are mixed down. Each result is probed before it counts (codec, rate, channels, length within 1 s + 0.5%, the WAV header); a failure or cancel removes it, and nothing of that album is written. Paths go to ffmpeg as `file:`. Sizes are estimates until converted; the 4 GB check uses them. The master-library conversion (EN-1, EN-3 to EN-5, `brennan shrink`) comes next | Settled by experiment on our own ffmpeg build (9.1) and Homebrew's: a 16-bit 44.1 kHz FLAC comes out bit for bit; ffmpeg's default puts mono 3 dB down in each channel, so `rmvol=√2` lifts it back (peak 4096 in, 4096 out, and a full-scale source doesn't clip); ALAC, AAC, Opus, Vorbis, WMA, WavPack, CAF and AIFF convert; tags with accents and JPEG/PNG art carry into MP3. Checked end to end on the FAT32 image: converted albums' raw entries in play order with long names, no `._` entries, no temporary folders left. CI's Linux tests now install ffmpeg and must run the real conversions. Code review (two agents) changed: Ogg/Opus tags (kept on the audio stream) now reach the MP3; the cover is the attached picture (probe records which video stream), not the first video stream; a raw AAC or MP3 stream's length, which ffprobe only guesses (2061 s for a 120 s file), is neither checked against nor used for the estimate; a codec our ffmpeg can't decode (ADPCM, AC-3) is left out with a reason instead of failing at write time; an `.mp3` is copied only if it holds MP3; an album that fails to convert is passed over and the run goes on, listing it at the end (exit 1), where it used to stop everything; before writing, the ffmpeg is tried on generated silence with the real arguments (an ffmpeg older than 5.1 or without LAME is caught before anything is written, with advice); the temporary folder's space is checked per album (Fedora and Arch put /tmp in RAM), with TMPDIR advice; each converted album's real size is checked against the drive space left; the estimate counts large cover art, and multiplies the source's size when the length is unknown; staging is removed by a deferred call that warns on failure, and folders over a day old are removed; Ctrl-C reaching ffmpeg before the context is reported as a stop, not a failure; `--bitrate` with `--as wav` is refused. Owner, 2026-12-23: CD-format WAVs with extra chunks (`LIST`) or an extensible header are rewritten with the plain 44-byte header (bit for bit the same audio, through the CD WAV conversion and its check), and shown as converted; `.opus`, `.ape` and `.wv` are now scanned (our ffmpeg decodes them; the docs review found them missing). Review of the rewrap: "plain" also needs the RIFF and data sizes to add up and nothing after the audio (tags appended at the end, streamed WAVs); a two-channel source is passed to ffmpeg as `-ch_layout stereo` (a WAV marked, say, FL+FC or SL+SR was refused by aresample, which would have dropped an album that used to be copied); each header is read once a plan; APE and WavPack get their names in scan. Accepted: a streamed WAV with a chunk after its audio gets that chunk's bytes as a few ms of noise (ffmpeg reads to the end); a hybrid WavPack without its `.wvc` is reported lossless. Left open: ffmpeg exits 0 after concealing decode errors in a damaged file, and the length check only catches large gaps; an `.mp4` whose video outlasts its audio is checked against the longer length | Proposed 2026-12-23 |
| D33 | Shrinking the master library (EN-1 to EN-6): `brennan shrink FOLDER [--as flac|aac|mp3] [--from lossless|aac|all] [--bitrate] [--out DIR] [--delete-originals]`. The `internal/shrink` package plans and runs; `internal/encode` gains FLAC and AAC. `--as` (not `--to`, which in `add` is the drive) defaults to FLAC, because it loses nothing. `--from` defaults to lossless. MP3s are never converted again; tracks already in the target codec are skipped; FLAC never comes from AAC, which would be bigger and no better. FLAC refuses float and 32-bit sources (it would change them) and keeps rate, channels and bit depth; AAC keeps channels and rate up to 48 kHz (above: 44.1 kHz for the CD family, else 48); all keep tags and art. Each copy is made as a hidden `.NAME.brennan-partial` beside its destination, then verified (as D32, and a FLAC is decoded with its source to 24-bit PCM and compared by SHA-256), and only then renamed, so a killed run leaves nothing that looks finished and a rerun skips only real copies (EN-4). Originals are deleted only with `--delete-originals` and only after the check (CLAUDE.md); with it, existing FLAC copies are verified and their originals deleted, but existing AAC/MP3 copies aren't (an MP3 beside a WAV may be the owner's own, at any rate). Apple Lossless to AAC (both `.m4a`) needs `--delete-originals` (the copy is renamed over the original) or `--out`. `--out` keeps the relative folders, holds only the converted tracks, and refuses `--delete-originals` (EN-5: in place only). FOLDER and `--out` are refused on a JB7 drive (a JB7 drive is changed only by writing albums whole, SY-1): to shrink a drive's albums, `add --as mp3 --existing replace` from the computer. In the Music app's or iTunes's own folder a warning says to use `--out`. EN-2's WAV target for the library is left out: it makes files bigger, so it isn't shrinking. EN-5's pruning of empty folders isn't needed: in place, a copy is always in its original's folder | The old tool overwrote nothing but kept partial outputs, then skipped them on a rerun as already done; converted ALAC to AAC in place as "output exists", so never; and deleted originals unverified. Settled by experiment with our ffmpeg: a 24-bit 96 kHz WAV and an ALAC come out bit for bit as FLAC (the 24-bit decode hashes match; a 1 Hz different tone doesn't); the `ipod` muxer takes AAC with JPEG art; FLAC takes art. Our build has no `pcm_s32le` encoder, so 24-bit is the widest exact comparison, and FLAC sources over 24 bits are refused anyway. Code review (two agents) changed: a JB7 drive whose top folder holds anything else was scanned as a library and would have been shrunk in place, and an `--out` linking into a drive was accepted: links are now followed and any scanned album in a `hardfi` folder refuses the run; music videos (an `.mp4` with a real video stream) were converted and deleted: probe now records video and audio-stream counts, and files with video or more than one audio stream are left out; ffmpeg skips undecodable data and exits 0, so a damaged ALAC passed the bit-for-bit check (both decodes skipped the same packets) and was deleted: shrink's encoder is strict (`-xerror` on encode and decode, verified on a corrupted ALAC), and a decode with no audio fails; an existing FLAC without its original's tags passed, and art that couldn't be copied was silently dropped: the strict check also needs the original's title, artist, album artist, album, genre, year, track, disc and cover art (all carry into FLAC, AAC and MP3, tested), and strict mode never falls back to no art; a WavPack with a `.wvc` correction file (decoded only as its lossy core) is left out; unreadable files are listed, not silently skipped; copy names that differ only by Unicode normalisation (one name on APFS) are one copy, and each partial file has a random name (leftovers are cleared before a run), so two jobs can never share one; the ffmpeg check also runs a stereo `-ch_layout` case, which ffmpeg before 5.1 rejects; the Music-app warning looks at every album, not only FOLDER, and knows Windows's Apple Music folder; a failed check of an existing copy says so and what to do; a failed replace says the original is kept. Accepted: a 2-channel WAV's unusual channel mask becomes plain stereo in FLAC (the audio is unchanged); WAV `bext`/`cue` chunks aren't carried | Proposed 2026-12-23 |
| D34 | `id` files and MusicBrainz (Phase 4, ID-1 to ID-7): `internal/musicbrainz` is a small client of our own (no library): JSON web service, at most one request a second across goroutines, `User-Agent: BrennanToolkit/VERSION ( repo URL )`, 30 s timeout, 8 MB answers; 502/503/429 retried 4 times after 2, 4, 8, 16 s or longer if `Retry-After` asks (over a minute: busy at once; MusicBrainz sends `Retry-After: 1` when busy as a whole, which a second later it still is). Search is a Lucene phrase query on release title and artist; artist search and an album-and-EP browse (paged, up to 300) back the manual path. Genre (ID-5): release group's curated genres, then the release's, then the group's tags, then the release's; most votes, ties alphabetical, non-genres and non-ASCII skipped, first letter capitalised. Year: the release group's first release date, else the release's. `internal/idfile` works out each part's `device.Info`: `Tags` (ID-3, also used by `transfer`), `Fallback` (ID-6: tags, with 1970 and Unknown filling blanks) and `FromRelease`. A release is used without asking only when its title and artist (Various Artists for a compilation) match and it has the whole album's tracks (disc by disc; tracks left out of `add` still count), and it's the only one or all are editions of one release group with the same discs (then the earliest). Tracks are matched by their place in the whole album, so a left-out track doesn't shift titles; a disc with another track count, or several discs' tracks in one folder numbered again from 1, keeps the album's own track lines. A MusicBrainz name the device can't show (`Profile.Shows`) gives way to the tag's. Placeholder names (`Unknown Artist`, `Unknown Album`) are never searched or matched without asking. Questions go through an `Asker` (the CLI's prompt now, the GUI's dialog later): pick a release (Enter suggests the first only when it fits), else search an artist and pick from their albums, else (in `idfile`) use the fallback. `brennan idfile FOLDER... [--source tags\|musicbrainz] [--dry-run]` writes `id` into album folders on the computer (never over one: `O_EXCL`; ID-2: an existing one is kept; a folder of several discs is left to `add`; JB7 drives refused); with no terminal, an album without a clear match is skipped; MusicBrainz unreachable or busy stops the run. `add --id-files tags\|musicbrainz\|none` (default tags): lookups after the yes and before writing; `--yes` asks nothing; no match, nothing chosen, or MusicBrainz down give the tags (down: the rest without asking again); `none` writes no `id`. An album's own `id` file with one line per track is now kept, cut to the tracks being written, when tracks are left out. Matching an album already on the drive (`drive.Holds`) now also accepts half its track names when the `id` first lines differ, since one album's `id` may come from tags one time and MusicBrainz the next. Code review (two agents) changed: that drive match (both reviewers: re-adding made "(2)" copies); the artist check, whole-album track matching and per-disc counts (a wrong release used without asking, or titles shifted by a left-out DRM track); no auto-pick of the first choice when nothing fits; stop asking an unreachable MusicBrainz (each album cost 30 s), errors without the request URL; `--yes` means no questions; non-ASCII MusicBrainz names; placeholder names; the long `Retry-After` and browse paging; `idfile`'s own JB7 message; a hint at the yes/no question; and the art estimate (FLAC reports no stream bit rate, so the file's rate, cover included, gave 64 KB: probe now records `StreamBitRate`, and 1 MB is assumed without it). Docs review (proposals A–M and four code items, owner's +1 2026-12-23) added: `idfile --ask` (show the list even for a clear match, to redo a wrong automatic one; needs a terminal); a year or genre MusicBrainz lacks comes from the tags; `idfile` says why an existing `id` file won't be used by `add` (`transfer.Unfit`: not UTF-8, over 1 MB, or the wrong number of lines; or a folder of several discs); and a kept `id` file is always written again through `Profile.InfoLine`, as made lines are (plain ASCII for the JB7, single spaces, stand-ins for empty album and track lines, the profile's line ends), so one edited by hand can't break `CR CR LF` (before, a file that fitted was copied byte for byte), and non-ASCII text in it is spelled plain rather than refused. Its code review (two agents) changed: that cleaning and spelling (a hand edit with curly quotes, an accent or a byte-order mark was refused, with a message blaming the track count); the reasons in `idfile`'s message; with `--ask`, the release that would have been used comes first and is suggested; the several-discs case of an existing `id`; the success line says when the year or genre came from the tags; and `InfoLine` collapses spacing before spelling ASCII (a line separator or byte-order mark became `?`, in made `id` files too). | Our own small client keeps dependencies down and is tested against trimmed real answers; MusicBrainz is free, open and needs no account, and nothing is sent unless asked; asking only when a match isn't clear keeps a large library quick without wrong matches | Proposed 2026-12-23 |
| D35 | Tidying and ejecting a drive (SY-7, SY-8): `drive.Clean` removes junk files (`.DS_Store`, `.localized`, `Thumbs.db` in any case, and `._*` only when it starts with the AppleDouble header `00 05 16 07`) from the drive's top, every folder of the music path and everything under the music folder, plus `.fseventsd` and `.Spotlight-V100` at the top and `.Trashes` only when it holds nothing but junk (otherwise the count of its other files is reported: the user's deleted music may be there; Linux's `.Trash-UID` isn't touched). Regular files only; links aren't followed; folders outside the music path aren't searched; a file already gone (macOS removes `._x` with `x`) isn't a failure; failures are reported, never fatal (the JB7 ignores them all). No `dot_clean`: it merges `._` files into extended attributes, which FAT can't hold, so on a JB7 drive deleting them is what it would do anyway; and a removed entry leaves a gap the JB7 skips, so play order is unchanged. Not done: `.fseventsd/no_log` and `.metadata_never_index` to stop macOS writing them at all (it may write `.fseventsd` again on eject; harmless, and it would add our own entries to the drive). `drive.Ejector` ejects through the OS, with an injectable runner: macOS `diskutil eject ROOT`; Linux `findmnt` for the device, `udisksctl unmount`, then `udisksctl power-off` (its failure ignored: unmounted is safe); Windows Shell COM `InvokeVerb('Eject')` through PowerShell on the drive letter, then waits up to 15 s for the drive to go, since the verb reports nothing (the old tool's approach, which couldn't tell failure). Only a drive `drive.Open` accepted is ejected, and `Open` now requires the top folder and the music folder on one volume (`volumeID`: mount point on macOS, device number on Linux, drive letter on Windows), so tidying and ejecting can't reach another disk through a linked music folder. macOS ejects the music folder's mount point (the drive may be a folder on a bigger stick). CLI: `add` tidies after `write` (even after an error: the albums written are complete; failures are listed, at most 5), `add --eject` ejects when the run had no error or only albums that couldn't be converted (`notConverted`: the drive is complete without them), or when there was nothing to add; after any other error it says it didn't eject, and `brennan eject DRIVE` tidies and ejects; `write` now returns how many albums it wrote, so "eject, then Restore Music" shows whenever any were. Checked on macOS on a FAT32 disk image: tidied, ejected, and read back with only the music left. Code review (two agents) changed: the same-volume check and macOS mount point (both: a drive given as a folder failed to eject; a linked music folder let tidying reach the computer's disk); the AppleDouble header check; junk in the Trash no longer counts (Finder's `.DS_Store` kept it forever); ejecting after convert-only failures, and saying when it didn't eject; the Restore Music hint after a failed eject; Trash advice that can be followed when ejecting; the cap on listed failures; PowerShell waiting for the drive (the verb may stop when it exits); one-line, unrepeated eject errors; and docs (what's tidied when, README, the JB7 and drive pages). Docs review (two personas; proposals A–K got the owner's +1, 2026-12-23) changed the Trash advice (Delete Immediately; Empty Trash also empties the Mac's own Trash; Windows and Linux), a default way to eject, the failure entries, and the eject and lock details; it also found two bugs, fixed: Windows waited up to 30 s (Go's 15 s after PowerShell's 15 s; Go now checks for 3 s), and a `._` file in the drive's Trash counted as junk by its name alone (now the AppleDouble header too, so a user's file keeps the Trash). | The old VinylStudio tool cleaned and ejected; the JB7 ignores the junk, but a clean drive and a safe eject save a newcomer from damaged copies; the system's own eject commands need no extra libraries | Proposed 2026-12-23 |
| D36 | One run at a time per drive: `Drive.Lock` takes an OS file lock (`flock` on macOS and Linux, `LockFileEx` on Windows, non-blocking) on a file in the user cache folder (`Brennan Toolkit/locks/<hash of the volume ID>.lock`), keyed by `volumeID` so two paths into one drive share it. `add` (not on a dry run) holds it from opening the drive to the end, including its questions, so the plan the user approves can't change before it's written; `eject` while tidying and ejecting; a second one fails at once with `ErrBusy`, naming the drive. Any other lock error (no locks on an NFS home, a lock folder another user owns) is a warning and the run goes on: the lock is a guard, not what keeps albums whole. Unlocking is explicit (`UnlockFileEx`, `LOCK_UN`) before closing, as Windows frees a closed handle's locks only "eventually". Windows' `volumeID` is now the volume root (`GetVolumePathName`), not the drive letter, so a volume mounted on a folder has its own. Free space is read again once locked. Same user only (`UserCacheDir`); two folders on one disk share a lock. A test runs a second process (the test binary) on every CI system; checked by hand across processes on macOS. Code review (two agents) changed: a lock that can't be made no longer stops `add` or `eject`; the drive named when busy; explicit unlock; the Windows volume root; free space re-read; a real two-paths test (the old one compared one path), the two-process test, and tests that every lock is freed (after ejecting) and a dry run takes none; docs saying the lock covers the whole run, questions included. | Two adds to one drive would share the unfinished-album folder and both fail; the lock lives on the computer because only the JB7 should make entries on its drive, and an OS lock is freed when the process ends, so a crash leaves nothing stuck. It doesn't cover two computers (one drive can't be plugged into both) | Proposed 2026-12-23 |
| D37 | Convert the next album while one is written: `write` starts converting album N+1 (when it has tracks to convert) once album N has converted successfully, then writes album N (after a failed conversion, the next album converts in its turn). Only one conversion runs at a time (each already uses every processor), and only one album ahead, so the temporary folder holds at most two albums. A background conversion's messages are held and shown when its album's turn comes, so the output reads one album after another. When the run ends early (a drive error, not enough space, Ctrl-C), the conversion running ahead is cancelled and its folder removed. The temporary-folder space check is still per album, made as each conversion starts, so it sees the album being written: a conversion started ahead that fails for any reason but cancelling is tried once more in its turn, after the album before is written and its folder removed (so a temporary folder with room for one album still works, as before; a track that can't be converted is tried twice). A panic in the background conversion is that album's failure, not a crash partway through writing another. Checked with tests that fail without the overlap, the retry and the cleanup (each confirmed by turning the feature off), and on macOS on a FAT32 disk image with our ffmpeg (two albums of FLAC tones converted to MP3, written in order, ejected). Code review (two agents) changed: the retry (both reviewers: an album that fitted alone was dropped when two didn't fit), the overlap test (it passed without the overlap), a test for removing a finished ahead conversion's folder, the panic recovery, and docs on when converting ahead happens and the space it needs. | Converting is CPU-bound and writing to a USB stick is I/O-bound, so overlapping them shortens a large run, often by close to the shorter of the two; one album ahead keeps the temporary space and the output simple | Proposed 2026-12-23 |
| D38 | Phase 5 begins: `add --suffix TEXT` (LY-4, the old iTunes tool's "Dir suffix", default off; its usual text `[DL]` is the docs' example). `transfer.Options.Suffix` applies to albums without a suffix of their own (VinylStudio and JB7 folder names keep theirs), on the folder name only, after ` CD<n>`, as the old tool did; the device profile cleans it and keeps at most 64 units. A suffix with nothing showable is refused. The `id` file is unchanged. Unlike the old tool, text without square brackets is put in them (`DL` → `[DL]`), since the library reads back only `[...]` suffixes: `CD3` would otherwise be read as disc 3, and `DL` as part of the title. `drive.Find` now also matches a folder whose name differs from the album's only by a `[...]` suffix on one side (still confirmed by `Holds`, and before or after a ` (n)`; an album's own `(1999)` is kept), so leaving `--suffix` out on a later run doesn't add a second copy; two different suffixes (`[CD]` and `[DL]`) stay two copies; `--existing replace` keeps the existing folder's name. Code review (two agents) changed: the brackets, that matching (both reviewers: a re-run without the flag added duplicates), the help and error wording, the docs (the VinylStudio exception, an example name, the LY-4 row), and tests of the planner's order, priority and numbering | Parity with the old iTunes tool, whose users marked downloads; the folder name is what tells albums apart on the drive, while the JB7 shows the `id` file's names | Proposed 2026-12-23 |
| D39 | Remembered settings (NF-7): `internal/settings` keeps the app's choices per task, as JSON in `Brennan Toolkit/settings.json` in the system's config folder (`os.UserConfigDir`): **Add** (last library and drive, kind, `--as`, bitrate, `--id-files`, `--existing`, `--suffix`, numbered, eject, pause in ms), **Shrink** (last folder, `--as`, `--from`, bitrate, `--out`) and the **ffmpeg** chosen in Advanced (the CLI has `--ffmpeg` for that, so NF-2 holds for both). Per task, so a shrink to FLAC never leaves an invalid choice for the next add. A remembered 0 or false is a choice, kept apart from "not chosen" (pointers). **Never remembered**: delete originals, `--yes`, dry run: each run starts with them off. Only the GUI uses it: the CLI always does what its options say, so scripts are repeatable. A remembered drive is only a starting point: the GUI checks it again (drive letters move; two sticks can share a name) and never writes without the user confirming. Load: no file is no settings; each setting is read on its own and one of the wrong type, or a value the app can't use (checked against the same lists as the CLI: kinds, `encode.Bitrates`, the modes; pause 0–60 s), is dropped and its default used; unknown fields are ignored; a damaged file gives the defaults and an error the app can mention, and the next save replaces it. Save: a temporary file in the same folder, fsynced, renamed over the old one (retried for half a second on Windows, where a reader of the file blocks the rename); temporary files over an hour old, left by a crash, are removed; two copies of the app saving at once: the last save wins. A `Store{Dir}` is passed in, so no test touches the real file. Wired up with the GUI (Phase 6); docs then. Code review (two agents) changed: per-task settings (one `As` mixed up add's and shrink's), the ffmpeg path, pointers for 0 and false, checking loaded values, setting-by-setting loading, fsync, the Windows retry, stale temporary files, milliseconds for the pause, `Store` in place of a global, and this row | The file isn't meant to be edited by hand, but if it is, a bad value costs only itself; keeping the CLI free of hidden state avoids "it worked yesterday" surprises in scripts; our own file rather than Fyne's Preferences, so it works and is tested without the GUI, holds typed values, and has a known place | Proposed 2026-12-23 |
| D40 | The shared pipeline (Phase 5): `internal/pipeline` runs add from an opened drive to the end, for the CLI and the GUI alike. `pipeline.Open(path, profile, lock, warn)` opens the drive (with the plain-language drive errors) and locks it (not for a dry run) into a `Session`; `Session.Add(ctx, albums, AddOptions, UI)` takes already-scanned albums (the GUI scans and lets the user pick first; the CLI scans its folders) and does the rest: plan, the space and ffmpeg checks, confirm, MusicBrainz, the ordered write with converting ahead, tidy and eject; `Session.Eject` is `brennan eject`. Choices come typed (`drive.Existing`, `transfer.Options`, `IDFiles`), so parsing and checking text stays with the CLI's flags and the GUI's widgets. A `UI` struct of functions is the Reporter/Asker of §4: `Say` (lines of the report; nil shows nothing), `Confirm` (nil goes ahead: `--yes`), an `idfile.Asker` (nil asks nothing) and `Terms`, the front end's names for its choices in messages (zero is the CLI's `--existing`/`with --ffmpeg`; the GUI names its own fields), so no flag syntax reaches a GUI user. Its functions may be called from another goroutine, one at a time, and questions must return when the task's context is done. Outside effects are `pipeline.Env` (open, lock, free space, staging, converter, ffmpeg check, eject, clock), replaced in tests. The CLI's add tests still run the whole command and now exercise the pipeline through it; new pipeline tests drive it GUI-style (a dialog saying no, failing, or yes). Shrink, scan and idfile keep their engines in their own packages (`shrink`, `library`, `idfile`) and their text in the CLI; the GUI calls those packages directly, as their CLI commands are thin Code review (two agents) found the move kept behaviour, and changed: nil `Say`, `warn` and MusicBrainz finder are safe; `Close` is safe twice or on nil; free space is read again before each task on a session; an unknown `IDFiles` is refused ("" is tags); the per-album space error is `ErrNotEnoughSpace` too; `Terms`; `FolderSuffix` moved to the pipeline for the GUI; lost doc comments restored. Left for the GUI step: progress events beyond text (`UI.Progress`, for a progress bar), and `Env` as a per-session value rather than a global if GUI tests ever run in parallel (none do: tests restore it) | One engine for both front ends means the JB7 rules (one file at a time, fresh folder, never create `hardfi`) are enforced in one place; typed options keep the GUI free of the CLI's flag syntax | Proposed 2026-12-23 |
| D41 | Phase 6 begins: the GUI's **Add music** screen (§4.1 flow 1). One window: the home screen's button opens a screen of four cards, read left to right and down: **Your music** (Choose… with the system's own folder dialog through zenity, D28; picking a folder scans it at once, with a progress bar; "Its folders are" for the library kind, "Work it out for me" first), **Albums** (a list of every album, all ticked but protected ones, with notes such as "protected: can't be added" and "track order unknown"; Select all/none and a count), **Options** (what tracks become, MP3 quality, album details, albums already there, folder name ending; **Advanced**: pause, numbered names, ffmpeg) and **Your JB7 drive** (Choose…, checked at once, off the app's goroutine, with `pipeline.Open` without locking, so a drive the JB7 didn't prepare is refused before anything else; its free space). "Eject the drive when done" sits by the Add button, on by default (a difference from the CLI, for beginners: the pipeline still ejects only a complete drive). Every choice's first option is the recommended one, and says so. **Add to my JB7** checks the choices (pause, suffix through `pipeline.FolderSuffix`), saves them (D39), and switches to a run screen: the pipeline's report as it comes (`Say`), Stop (cancels the context: the album being written is finished or removed, as in the CLI), then Done. The go-ahead question is asked below the report (Yes/No), so the plan can be scrolled through first; MusicBrainz's questions are dialogues: Pick (a radio list with "None of these"), Name and Confirm, each of which returns when Stop is pressed. Messages name the app's own choices (`Terms`: "Albums already there", "under Advanced > ffmpeg"). UI work from the task's goroutine goes through `onMain` (fyne.Do); tests replace it with a loop they run, as Fyne's test driver runs `fyne.Do` on the calling goroutine and would race with the test. `make screenshots` draws the screens for the docs from a test (headless). Shrink stays "coming soon" until the next step Code review (two agents) changed: an album with only some copy-protected tracks is ticked and added without them, as on the CLI (only an all-protected one can't be ticked); an ffmpeg chosen after the scan is found again before adding; closing the window mid-task asks, stops the task and waits for it (so no half album is left); a remembered music folder is read again on opening; folders a scan couldn't open are listed; the go-ahead question moved from a dialogue to below the report; a stopped question's dialogue is taken away; only the newest scan owns the screen (the list is cleared and Add disabled while it reads), and Back stops a scan; the drive check runs off the app's goroutine and joins its warnings; a "NaN" pause is refused; the status says "Nothing was written." after No, "Stopped. Eject the drive…" after Stop, and "Finished, but some albums couldn't be added" for albums that couldn't be converted (`pipeline.ErrNotConverted`); the Stop text no longer says the album may be finished; `onMain` is an atomic pointer, so late goroutines can't race a test's cleanup. Docs review (two personas): proposals A–P sent to the owner, waiting for a +1; only facts the code changed were corrected meanwhile | The CLI's add already has every behaviour and test; the screen only gathers the same choices, so the JB7 rules stay in one place (D40). All four parts on one screen, rather than a wizard, lets a returning user change one thing and go | Proposed 2026-12-23 |
| D42 | Shrink runs on the pipeline too (Phase 6, for the GUI's Shrink screen): `pipeline.Shrink(ctx, albums, shrink.Options, ShrinkRun{DryRun, FFmpeg, Prober}, UI)` checks, shows the plan, checks space and ffmpeg, asks (`UI.Confirm`; nil goes ahead), and converts. `CheckShrink` holds every check the CLI and the app share: full paths, no FLAC from AAC, no deleting with a separate folder for copies, copies not inside the folder (or holding it), and neither on a JB7 drive. `ShrinkBitrate` is the usual AAC/MP3 rate (256k/320k). A run that finished with failed tracks or undeleted originals is `ErrNotShrunk`, so the app can say "finished, but". `Terms` gained Out, Again, Delete, ReAdd and Deleting, so no CLI flag reaches the app's report; `shrink.SameName` lets the left-out reason name the right choices. The scan report's table and codec names moved with it (`pipeline.NewTable`, `CodecName`). Dry run stays CLI-only wording. | The app must keep the same safety rules as `brennan shrink` (originals deleted only after a checked copy), and one engine means one set of tests. Code review (two agents) changed: the "partly done" error became its own sentinel (it was documented but not wrapped); CLI words (`--out`, `--delete-originals`) no longer reach the app via the left-out reason; the FLAC-from-AAC check, full paths and the AAC default moved from the CLI into the pipeline; with no folder for copies, the JB7 check no longer looks at the working folder (an old bug: `cd` onto a JB7 drive refused any shrink); a stop now says how many originals were deleted; an unused term was dropped. |
| D43 | The GUI's **Shrink music** screen (§4.1 flow 2), on `pipeline.Shrink` (D42). Three cards: **Your music** (the folder), **Copies** (Tracks become: FLAC, recommended / AAC / MP3; Convert: lossless ones, recommended / AAC ones / both; Quality, for AAC and MP3 only, defaulting to `pipeline.ShrinkBitrate`), and **Where** (Put the copies: beside the originals, or a chosen folder; "Delete each original once its copy is checked", offered only beside the originals, unticked after every run and **never remembered**, so deleting is always a fresh choice; Advanced > ffmpeg, the same setting as the Add screen's). Shrink scans the folder inside the run (Kind auto, as the CLI), lists folders it couldn't open, then shows the plan and asks below it. The run screen (D41) takes per-task notes (`runNotes`) for its stopping, stopped, closing, declined and "finished, but" texts; `ErrNotShrunk` gets "Finished, but some tracks couldn't be done". The app's `Terms` name its own choices in every shrink message. The home screen's Shrink description no longer mentions JB7 drives, which shrink refuses. No dry run in the app: the plan is shown before the question, which does the same. | The CLI's shrink, with its safety rules, in a screen a beginner can follow; deleting originals can't be carried over from a previous run by accident. Code review (two agents) changed: the Shrink screen got its own Advanced > ffmpeg (the Add screen's was saved only when an add started, so a shrink-only user couldn't set it); the delete box unticks after each run, not only on opening; switching AAC to MP3 resets the quality to MP3's default (256k stayed), and a FLAC run keeps the remembered AAC/MP3 quality; a folder that has gone is said before the run; unreadable folders and ffmpeg/ffprobe failures read plainly and say where to change ffmpeg; the go-ahead question warns that deleting originals behind AAC or MP3 copies loses sound for good (CLI too); the "copies inside the folder" error reads well with the app's terms; "Stopped." no longer claims copies were made; "folder as brennan" became "Brennan Toolkit". Kept as it was: a damaged settings file is overwritten with what could be read (as on the Add screen; the user was shown the error on opening). Docs reviews (two personas) on the shrink guide: proposals to the owner; meanwhile only facts were corrected (deleting on a second run works for FLAC copies only). |
| D44 | Progress bars (deferred in D40): `pipeline.UI.Progress(done, total)` counts tracks, nil showing nothing. Add counts every file of the albums to write (an album passed over or skipped still moves the count on, so it ends at the total unless stopped); shrink counts its jobs as they finish (in any order, as several run at once). The run screen shows a bar under the status, "Tracks: 12 of 340", once a task first reports; the Shrink task shows the folder's scan in it as "Reading the folder: 812 of 4123 files", then hides it until the go-ahead. A total of 0 hides the bar. The CLI's report stays text only. Each screen labels its own bar (no phase in the API: add for any device counts tracks the same way). | A beginner can see a long run is moving, and roughly how far it has to go. Code review (two agents) changed: a failed add no longer fills the bar (only a finished run reaches the total), and an album removed on a stop or error takes its tracks back off the count; stopped shrink jobs aren't counted; the scan has its own label and unit (files), and is hidden before the question, so No or "Nothing to convert" don't leave a full bar; the bar's text says "Tracks", since skipped and failed ones count too, and the guides say add's bar waits while an album converts. |
| D45 | Phase 6's acceptance: the newcomer walkthrough (§9) of the app and its docs, read from the docs, screenshots and code (not yet on a real JB7). Verdict: **passes**, once two things were fixed: deleting originals now says, in the go-ahead question itself (the plan above may have scrolled away), that deleted originals don't go to the Trash and a backup is needed, and repeats the Music app warning for the Music app's own folder (CLI too); and the docs index sends newcomers through the terminal-only "Check your library" (a docs proposal, for the owner). Also fixed in code: a second, delete-only shrink asks "Check 31 copies already made…" rather than "Convert 0 tracks…"; albums too big for the drive get "untick some albums" advice in the app; ffmpeg's folder has a Choose… button on both screens; error dialogues join the terminal's line breaks (all of them, through `showError`); a folder chosen but not read says to click "Look at the music"; a remembered drive is checked again on opening, quietly: its free space, or "Not plugged in" / "Can't use this drive now" beside it, never a dialogue the user didn't ask for. The shrink guide's quoted question was updated to match. Left for later, in Status: keeping the computer awake during a long run (untested what a sleep does), and a "Get Brennan Toolkit" page before the first release. Code review (two agents) changed: the check on opening became quiet (no dialogue for a stick that now has the remembered name, nor for its warnings), runs its stat off the app's goroutine, and drops its result once the screen has gone; error dialogues keep runs of spaces (JB7 folder names have three); the ffmpeg picker reads its start folder on the app's goroutine; the "doesn't fit" advice also reads right when the drive filled up partway (albums already added stay and are skipped next time); the Music app sentence says "looks like", as the plan does, since it's a guess from the path. Left for later: showing the chosen albums' size beside the count. | §9: Phase 6 is done when GUI tests pass and the newcomer walkthrough passes. |
| D46 | **Superseded by D70.** On macOS the folder dialog's helper (zenity runs `osascript`) is made a normal app before the dialog shows, by giving zenity an icon (macOS's own folder icon, until the app has one): zenity switches osascript's activation policy to regular only then. The owner found (edge build, 2026-12-23) the dialog's sidebar ignored clicks; a hand-written `chooseFolder` script run as a normal app worked on their Mac (this build not yet tried there). While the dialog is open, a folder icon named "osascript" shows in the Dock and Cmd-Tab, and goes when it closes. Later the same day, rebooting the owner's network KVM cleared all the focus trouble (likely a held Cmd key), so the sidebar fault may have been the KVM too; the change is kept as harmless, and it gives the dialog a Dock icon to get back to it. It doesn't explain the focus lock-up seen during a scan (no dialog was open then), which stays open in Status. Other systems are unchanged. Code review (two agents) changed: the D46 wording (it claimed the lock-up and a failed test it hadn't shown), and the test now covers the dialog's whole option list. | A beginner must be able to pick a folder in the system's own dialog (D28). |
| D47 | Risk noted, Go + Fyne kept (D2): on macOS, Fyne draws through GLFW (`go-gl/glfw` v3.4, v0.1.0-pre.2), which uses APIs Apple has deprecated, with the warnings silenced in its build (`-Wno-deprecated-declarations`, `GL_SILENCE_DEPRECATION`). Every window focus calls `[NSApp activateIgnoringOtherApps:YES]` (`cocoa_window.m`; GLFW's own comment calls it a hack), deprecated in macOS 14 in favour of cooperative activation; and drawing is OpenGL, deprecated since macOS 10.14 and run on Metal. Not shown to cause anything: the focus lock-up in Status went away when the owner's KVM was rebooted. If the lock-up comes back after a reboot: look for a Fyne or GLFW fix and upgrade, else report it upstream with a small example; patch GLFW ourselves only as a last resort. | D2 weighed Fyne's look and its dialogs but not this. Changing toolkit would rewrite the tested GUI for a problem not yet shown to be Fyne's, and the deprecated code is in GLFW, which Fyne can upgrade without our code changing. Owner, 2026-12-23: "Record it." |
| D48 | The old iTunes tool's job of keeping JB7-playable copies of AAC music on the computer is covered two ways, and no third feature is needed: Add converts on the way to the drive (AAC and FLAC to MP3 or WAV), leaving the library as it is; Shrink "As MP3" from AAC, into another folder, makes a JB7-playable copy of a library if one is ever wanted. | Owner, 2026-12-23, after live Shrink tests on an old iTunes library: "the UI means we use it in different ways. I think I'm fine with that." |
| D49 | Shrink can make a complete new library: with the copies in a folder of their own, **Copy the rest as it is** (`--copy-the-rest`) also copies, unchanged, every track not converted (AAC, MP3, FLAC already, and lossless tracks FLAC can't keep exactly) and the album folders' other files (cover pictures, booklets; not hidden files, `Thumbs.db` or `desktop.ini`). Each copy is made under a hidden name, read back and compared with the original by SHA-256 (the original read only once, which matters on a NAS), given the original's date, and only then named. Copy-protected tracks and unreadable non-MP3 tracks are still left out and listed. Code review (two agents) changed: the other files of every folder holding the album's tracks are copied (disc folders were missed), with folders inside them that hold no music (such as Scans), linked files followed and hidden files skipped as a scan does (`library.Hidden`, so Windows-hidden files too), and the folder shrunk giving only its own loose files; a folder that can't be read is listed; each copy is synced to disk before it's named; a file already in Out under the same name but a different size is listed, not taken as done; every copy-protected track is listed; the report never says "0 tracks converted" for a run of copies; the box is remembered only when it applied, with a shorter label. Refused without a separate folder, so the old library is never changed and nothing is deleted. Names are kept as they are; renaming from tags would be a separate choice, to be proposed after checking what the old iTunes tool did. Also fixed: after a FLAC run into a separate folder, the report no longer says to run again with deleting, which a separate folder doesn't allow. | Owner, 2026-12-23: getting an old iTunes library into a new master folder, lossless tracks converted losslessly and lossy ones kept as they are, avoiding a second loss; "I like your suggestion" (a tick box shown only with a separate folder, unticked by default). Replaces the old iTunes tool's job of making a new master folder. |
| D50 | The run screen keeps up with long runs. Found live (owner, 2026-12-23): after a 2,832-track Shrink the app stayed at 170% CPU for many minutes after the work was done, with beach balls and slow to come to the front, because every report line set the whole growing report on a word-wrapped label (and every track queued a bar update). Now report and bar updates are coalesced (the latest wins; at most one waiting), the report is drawn at most every 200 ms, the window shows its last 200 lines ("(N earlier lines not shown: Save report keeps them all)"), and stays where it is if scrolled up. **Save report…** writes the whole report to a new, dated text file in a chosen folder, at any time. Because early lines can scroll out of the window, a run's failures are listed again at its end (Shrink: "What went wrong:", Add: each album with its reason), at most 50 then "and N more", in the CLI too; and Add's question repeats the drive's warnings, as Shrink's repeats its own. The Add screen's folder-reading bar is coalesced the same way. Code review (two agents) changed: 200 lines rather than 1,000 and the 200 ms limit (1,000 wrapped lines measured about 130 ms to lay out, which would still have kept the app busy), the failures repeated at the end, the warnings in Add's question, Save report, the scroll position, and the Add screen's bar. Amended 2026-12-23 (owner, live: the report didn't follow the end, and scrolling it beach-balled): Fyne's ScrollToBottom stops at the content's old size, so the report is resized first; following is set only by the user's own scrolling (a resize, the bar or a question appearing doesn't stop it), with an exact end test (a Mac wheel notch is 10 points); while scrolled up the report isn't laid out at all, and catches up on scrolling back to the end or when the task ends (drawn then without moving the reader) | Owner, live test 2026-12-23. |
| D51 | The app has its own icon (owner chose concept A, with C's bolder arrow, 2026-12-23): a music note and arrow dropping into a made-up box player, on teal. To stay clear of Brennan's objection it uses none of their name, lettering, colours or product shapes, and the README already says the app isn't made by or affiliated with Brennan. The drawing is `assets/icon.svg`; `scripts/icons.sh` (`make icons`, macOS only, nothing to install) makes the committed PNGs. Quick Look draws onto a solid background, so it draws twice, on black and on white, and `cmd/iconalpha` (`internal/icon`) recovers the transparency from the pair: the rounded corners and the soft shadow. `assets/icon.png` (1024 px, macOS layout: the tile in the 824 px square, with a shadow) becomes the Mac app's `.icns` at packaging (`iconutil`, `CFBundleIconFile`); `internal/ui/icon.png` (256 px, the tile alone, filling the square, no shadow) is built into the app and set with `SetIcon`, which shows it on windows and the taskbar on Windows and on Linux under X11. On macOS the Dock icon comes from the bundle's `.icns` (GLFW can't set a window icon there; running a bare binary shows the generic one), and on Wayland Linux desktops it needs a desktop entry. The Windows programs carry the icon too, for File Explorer and shortcuts (owner agreed the tool, 2026-12-23): packaging runs go-winres to make a `.syso` from the 256 px PNG (it holds 16, 32, 48, 64 and 256 px), with the product name, the version (numbers only) and a description per program ("Brennan Toolkit", "Brennan Toolkit (command line)", so Task Manager tells them apart). go-winres is pinned at `v0.3.3` in its own module, `tools/winres` (a `tool` line and `go.sum`): nothing to install, it runs offline once fetched, and none of it is in the app's module or built into the app, so it needs no licence entry (the `.syso` holds only our icon and the strings). No manifest: GLFW sets per-monitor DPI awareness itself and zenity needs none, so nothing else about how Windows runs the app changes. The `.syso` is made per build and not committed. go-winres only warns about an icon it can't find, so the script checks the path itself; packaging checks that both shipped programs have an icon group (`pe-subsystem.py --icon`), since the app is linked by gcc, and the script tests build a small Windows program with it and check its icon and version. Not yet: a Linux desktop entry. Code review (two agents) changed: the transparency (the first render had white corners), the full-bleed window icon, this row's claims, a script test for the `.icns`, the developer docs, and a seam in the note; and for the Windows icon: checking the shipped programs, the version, a description per program, pinning the tool in its own module so it runs offline, and more tests of the icon check. | Owner, 2026-12-23. |
| D52 | Tidying a drive leaves, without a message, a system folder at its top that the computer won't remove (permission refused): seen live (owner, 2026-12-23) as "couldn't remove .Spotlight-V100: operation not permitted" and the same for `.Trashes`, which macOS guards while the drive is mounted. The JB7 reads only its music folder, so they're harmless, and listing them made a good run look like a failure. Other failures with those folders, and any junk that can't go inside `hardfi/music`, are still listed. `drive.Cleaned.Protected` keeps what was left. | Owner's live Add test, 2026-12-23. |
| D53 | Add's **Tracks become** gets a lossless choice, and its choices are named by what you get (owner, 2026-12-23: "WAV is the lossless format the JB7 supports"; and most people, the owner too, will still want MP3 because the JB7 loads a USB drive slowly). App: **MP3 where needed (recommended)** (`--as auto`, the default, as before), **Best sound: lossless as WAV** (new `--as best`), **Smallest: everything MP3** (`--as mp3`), short enough not to be cut off, with a hint line under the choice that says what it costs ("about 4× the space, and slower to load"). The loading time is inferred from the size until the owner times a restore. `best` copies what the player plays, converts lossless sources it can't play (FLAC, Apple Lossless, AIFF, high-resolution WAV, WavPack, APE: `probe.Info.Lossless`) to the player's lossless format, and lossy ones (AAC, Ogg, Opus, WMA) to MP3, where WAV would cost about five times the space for nothing. The app no longer offers **All CD-quality WAV** (`--as wav`, which makes AAC into WAV); the command line keeps it, and a saved `wav` opens as Best sound. For later players (D17): `device.Profile.Lossless` names the profile's lossless format (`cdwav` for the JB7), so a player that plays FLAC copies FLAC as it is and uses the same three choices; with none, lossless becomes MP3. Lossy sources are converted at the chosen bit rate (default 320k), not their own: a lossy-to-lossy conversion loses most at a matching rate, so the higher rate keeps the MP3 closest to the source, at the cost of a file larger than the original (said in the guide; a warning in the plan is still to do). The MP3 quality can now always be chosen in the app, since every choice may make MP3s. For a player that plays FLAC, `.flac` holding FLAC counts as played, so it is copied. Still to do: a loading-time estimate in the plan, once the owner has timed a JB7 restore. Code review (two agents) changed: shorter labels with the hint line (the long one was cut off), a Shrink message that still named the old "All MP3" choice (and a test that quoted choices exist), "How the JB7 works" no longer says AAC can become WAV in the app, "full CD quality" rather than "lossless" (hi-res comes down to CD), FLAC copied for a FLAC player, a test that every profile's lossless format is one the app makes, and tests of `--as best` and its saved setting. | Owner, 2026-12-23. |
| D54 | Compilations follow the tags, as they are: an album tagged as a compilation goes in as "Various", even when every track is by one artist. Seen live: an old iTunes library had Madonna's *True Blue* marked "Part of a compilation" with no album artist, so it went in as `Various   True Blue`. The owner's call (2026-12-23): that's a fault in the source's tags, to be fixed there, not guessed at on the way to the player. | Owner, 2026-12-23. |
| D55 | No `id` files from macOS or Windows. Live test L-3 (owner, 2026-12-23): an album `add` wrote from a Mac played with "HDD 2/14" on its first track; going back showed "1/14 WAV", skipped at once. The JB7's own rip (Ladykillers) starts at 1/23. As §2.0 predicted, macOS stores `id` as a short entry alone (no LFN), and the LongNamesOnly JB7 doesn't recognise it as its `id` file. `drive.ShortNamesGetLongEntries` (true on Linux only, whose vfat `shortname=mixed` gives it an LFN; L-4 to confirm) sets `Drive.ShortNamesLong`; `pipeline.IDFilesReadable` is false for a LongNamesOnly profile without it, and then `add` writes no `id` file, doesn't ask MusicBrainz, and says so once; the app hides Album details. Names still show, from MP3 tags and our folder and file names; WAV albums lose year and genre. Making `id` files readable from every OS means writing the FAT directory entries ourselves (SY-13), after 1.0. Code review (two agents) added: the `id` text is still made, as `drive.Album.Match`, so an album already on the drive is found by its `id` first line though nothing is written (else a re-add with other track names went in as "(2)"); on Linux, `/proc/self/mountinfo` is read, and `msdos` or `vfat` with `shortname=winnt` count as giving no long name; an album skipped that holds an old `id` file is marked, with how to fix it; `brennan idfile` says `add` won't copy its files; the dry run no longer promises a MusicBrainz lookup; the notice comes after the `--existing stop` check; the screenshots show the Mac view | Owner chose this (option 1 now, SY-13 later), 2026-12-23 | Accepted 2026-12-23 |
| D56 | Fix my music starts read-only (Phase 9, FX-1, FX-2, FX-9 in part): a `fix` package whose `Check` is a pure function from a scanned `library.Library` to problems per album, each a stable `Kind` (for `--only`, JSON, and later "fix a whole kind at once", FX-4) and a sentence saying why; `brennan fix FOLDER` lists them and changes nothing. Tuned on a 650-album test library (read-only): artists are told apart by a key (lower case, no accents, no leading "The", "&"/"+" as "and", letters and digits only), so one artist spelt two ways in an album is a spelling problem, not "several artists"; the usual spelling is the one on most tracks; gaps in track numbers are reported only when fewer are missing than there are tracks, as more is a partial album; an album with no tags at all gets that one problem only. Cover art counts only pictures inside the files (the Music app keeps its own), so the docs say most libraries show many; the GUI button, lookups (FX-3) and writing (FX-5, FX-6) come next. Review (two code agents, two docs personas) changed: track numbers are grouped by disc from the tag, else the disc folder or `1-01` name, and disc folders without disc tags are a disc-numbers problem (not repeated tracks); "compilation" is what the scan decided (`Album.Compilation`, so a "Various" folder or album artist counts), except tracks all by "Various"; an album artist spelt differently from the track artist is an in-album spelling problem, and a compilation's track artists are checked against the library; some tracks blank where others have an album title or album artist is reported; tracks with numbered file names but no number tags say so rather than "a guess"; unreadable tracks are counted at the end and in JSON (`unreadable_tracks`); `--only` doesn't claim "nothing looks wrong"; `--kind` given a problem kind points to `--only`; names of only punctuation keep their own key and "The The" keeps its "The"; a wild track number can't make millions of strings; the report groups once instead of rescanning; grammar of several sentences | owner, 2026-12-23 |
| D57 | Install guide and download links (after 0.1.0 was published, owner 2026-12-24): `docs/INSTALL.md` says which download is whose, how to open the unsigned builds the first time (macOS: Privacy & Security → Open Anyway, or Control-click → Open on 13 and 14; Windows: SmartScreen's More info → Run anyway), and how to set up the `brennan` command: a symlink (`/usr/local/bin` on a Mac, `~/.local/bin` on Linux), never a copy, since the bundled ffmpeg is found beside the resolved executable. On Linux it notes that even the commands need `libGL.so.1` and `libwayland-client.so.0` (Fyne links them), so a desktop-less system may need `libgl1 libwayland-client0`. The README and docs index point at `releases/latest` instead of "nothing to download yet"; the guides' "Before you start" link to it. Fix my music's guide now says the JB7 shows neither cover art nor the year (owner), so those kinds can wait. Docs review (two personas) corrected: Windows' Extract All nests the folder; PowerShell won't run `brennan` from the current folder (so the guides say Command Prompt); `~/.local/bin` joins `PATH` only at login; the binary's real glibc floor symbol is 2.34; a stale "drag the program" line. Its other proposals went to the owner and were applied with their +1 (2026-12-24): glossary terms, an Uninstall section with the settings folders, a PowerShell checksum line, the Windows `Path` steps, arm64 names, no Linux menu entry yet. The owner also said the JB7 neither shows nor searches the year or genre, so the guides say the `id` file stores them unshown | The README promised "one download, nothing else to install", and the first release had no page saying how to get past Gatekeeper or SmartScreen; dragging the binary into Terminal, the old advice, doesn't work for the one inside the Mac app | Owner, 2026-12-24 |
| D58 | Fix my music writes tags (FX-4, FX-5, FX-6, FX-8 in part), engine only. **`tagwrite` is our own tag writer**, in Go, no new library (owner, 2026-12-24: "Our own exact writer", reversing Q-FX5's ffmpeg): it changes only the tag data and copies every other byte as it was. FLAC: the metadata blocks are parsed; only the Vorbis comments and the front-cover `PICTURE` blocks change; every other block (stream details, seek table, cue sheet, application, other pictures with their types and descriptions) and every other comment, repeats included, is kept byte for byte, in order; the padding is kept or reused so the size usually stays the same. MP3: ID3v2.2, 2.3 and 2.4 tags are parsed into frames, stay the version they were, and only the frames for the changed fields are replaced (`TIT2`, `TPE1`, `TPE2`, `TALB`, `TCON`, `TYER`/`TDRC`, `TRCK`, `TPOS`, `TCMP`, front-cover `APIC`, or their 2.2 forms, and `TXXX` frames named for those fields, such as `TXXX:TCMP`). Every other frame is kept verbatim: `POPM`, `UFID`, `PRIV`, sort names, iTunes comments. ID3v1 and the Xing header are in the copied part. Refused, with a reason: unsynchronised, compressed or extended-header tags; compressed or encrypted frames; a field with several different values (only one can be set); a `.mp3` that's another kind of file (an MP4, say: `probe.Info.Format`); a file whose sound doesn't start where its tags end; links, read-only files, and names too long for the hidden copy. Each change is made as a new copy beside the file under a hidden name, then checked: the sound byte for byte the same (hashed as copied and read back), the decoded sound the same (`encode.AudioHash`, when given), the same codec, rate, channels, bits and length, the wanted tags read back by ffprobe and every other tag kept (`probe.Info.Raw`, all tags in lower case), and cover art as asked. Only then, if the original's size and time haven't changed, is it renamed over the original (retried for a moment on Windows, where another program may have it open). Each change returns an **exact undo**: the items it removed (with their places), the tag data's size, and hashes of the tag data before and after. Undo goes ahead only if the tags are still exactly as the change left them (`ErrChangedSince`), puts every item back in its place, and must reproduce the old tag data byte for byte. A file already back as it was needs nothing. Why not ffmpeg: on copies of the owner's files it merged repeated FLAC fields ("Alice;Bob") and dropped the seek table; on MP3 it wrote `TCMP` as `TXXX`, dropped `POPM`, `PCNT` and `UFID`, turned `TSOP` and `TSO2` into `TXXX`, kept only the first of several 2.4 values, and added a Xing header that changes the decoded sound; on M4A it dropped Apple's own tags. ffprobe sees few of these, so a check alone couldn't catch them. Tried on 25 copied files from the owner's library (FLAC; MP3 with ID3v2.2, which is 27% of their MP3s, and 2.4): every change checked, and every undo gave back the original file byte for byte. M4A and AIFF wait (M4A: later, the owner to decide; AIFF: no `aiff` muxer needed now, but a writer of its own); WAV is refused (convert to FLAC). `fix.Applier` applies changes file by file into a run folder under the settings folder (`Fix log/<time>/log.json`, format version 1; a newer one isn't read). Each file's entry, with its undo, is written and flushed to disk **before** the file is replaced (status `pending`), so a run that stops part way can always be undone. Removed pictures are kept as files beside the log. With a backup folder, each original is first copied there under its place in the folder checked (a checked copy; an earlier backup is kept and logged as older; a file outside that folder isn't changed). The file must not change between being read and being written. `Undo` puts a run back, whole or by album, and tries again files that couldn't be put back before; `Logs` names run folders it can't read. `fix.Propose` turns problems into proposed changes from the library alone: a one-artist compilation becomes "an album by" that artist (usual spelling); no album artist becomes the main artist if on most tracks, else a compilation; disagreements take the most common value; spellings the usual one, named ("Beatles → The Beatles"); track and disc numbers and titles from names; cover from a folder picture (cover, folder or front first); an untagged album from its folder and file names. `Accepted` turns chosen proposals (per field) into file changes. probe now reads ID3v2.2's `TPA` as the disc number. **What the two-agent review changed:** (1) a file's tags must rebuild byte for byte from what was parsed before anything is changed, or the file is refused: this catches data after the last frame, iTunes' 2.4 tags with 2.3-style frame sizes (which had silently lost frames), padding in an unusual place or not zero, and bytes after the FLAC comments; (2) Write runs the undo on the new tags in memory first and refuses if it wouldn't give back the old ones exactly, and checks the new tag data reads back whole (the sound right after it); (3) FLAC padding too big for one block (big pictures removed) now shrinks the file instead of wrapping its length; (4) the ID3 revision byte is kept; non-UTF-8 FLAC comments are put back as bytes; the same field twice in one edit is refused; (5) all removals are done before any adds (so undo's places stay valid), new ID3 frames go before the pictures, and a FLAC field keeps the file's own name for it (`ALBUM ARTIST`); (6) "two values" means two different meanings (the year's first four digits, the number before "/"); (7) the new copy gets the original's exact mode whatever the umask; files with more than one hard link are refused; name length counts UTF-16 units on macOS and Windows; the original is closed before the rename (Windows); (8) file-system errors are said in plain words, never naming the hidden copy; (9) Check also refuses tags that appear only in the new file; (10) backups go into a folder of the run's own (`<backup>/<run time>/…`), so a backup from another run is never taken for this file's, and a path in another case is refused; `within` follows links; (11) the log is `log.json` written once plus `files.jsonl`, a line per entry flushed to disk (a cut-short last line is a change not made), so saving no longer grows with the run; (12) a file that failed after its undo was saved is still offered for undo; kept pictures are stored once, named by their hash; (13) the folder picture skips the back, disc, booklet, inlay and tray, and anything over 4 MB. **Still open:** an MP3's ID3v1 tag isn't updated (players that read only v1 show the old tags; an MP3 with only v1 is refused, as the check sees the v1 fields hidden); macOS extended attributes (Finder tags and comments), owner, ACLs and the creation date aren't kept on the new copy (to be documented); a hidden copy left by a crash isn't swept, and isn't marked hidden on Windows; changing the year of a full date ("1969-09-26") writes just the year; the decode check doubles the reading time (kept, as the owner chose). | Safety rules of §2.9: nothing half-written, sound never re-encoded, every change exactly undoable. Checks on real files, not assumptions, decided the design | Accepted 2026-12-24 (owner: "continue developing fix my music to completion"; "Our own exact writer") |
| D59 | `brennan fix --apply`, `--runs`, `--undo`, and the lookup clients (FX-3, FX-4, FX-6, FX-7). **Apply**: before reading anything, refuses a folder on a JB7 drive (changing a file there moves it in the album's play order, as the new copy takes a new directory entry) and the Music app's own folder (Q-FX7: it keeps its own copy of the tags), links followed; a `--backup` folder is made absolute, refused on a JB7 drive or inside or holding the music folder (`fix.CheckBackup`), and made at once, so a missing drive is said before any question. After the list, proposals whose files `tagwrite.Supported` refuses are dropped, with a count per reason (M4A, WAV, a FLAC that's really an M4A). Each proposal is shown with what it changes and asked `[y/N/a/s]` (Return is no; an unknown answer is asked again; `s` and end of input stop asking); then a last `[y/N]` before anything changes. `--yes` skips the questions and is needed without a terminal. Two chosen proposals setting one tag differently are counted and said (the later wins, `fix.Overridden`). Exit `1` if any file couldn't be changed. A run that changed and backed up nothing leaves no log. **Runs**: listed newest first, to the second, each with `--undo "<its folder name>"`, a stable handle (numbers move as runs are added); counts use `LogFile.Undoable`. **Undo**: by folder name (any case), number, or `latest` (the newest run with something to put back); says which run, and asks `[y/N]` unless `--yes` (needed without a terminal); refused on a JB7 drive; exit `1` if files are left (run again to retry). Plain messages for flag mistakes in place of cobra's (`--undo` takes no folder; `--apply` and `--json` together). **Lookups** (in the CLI from D60): MusicBrainz gains track lengths and front covers (Cover Art Archive, 500 px); a Discogs client (personal token in the settings' `fix.discogsToken`, letters and digits only, trimmed; sent only to `api.discogs.com` in a header, never over a redirect from https to http; 1 request a second, retries on 429/502/503); covers at most 4 MB, JPEG or PNG. `fix.Fit` judges a release: sure only if the title and artist agree, the tracks per disc match, and every track length both know (at least half) is within 3 s; `fix.FromRelease` gives a track whose length is clearly another's (another pressing's running order) the album's tags but not that place's title, artist or number. Settings gain `fix.folder` and `fix.backup` for the app. **What the two-agent review changed**: the JB7 refusals (apply, backup, undo); the backup checked and made before asking; exit `1` on failures; no empty runs, and `latest` skipping runs already put back; a last confirmation, re-asking unknown answers, `s` for stop in place of `q`uit; unsupported files not asked about, and the report's `--apply` hint replaced for the Music app's folder; `--runs` and undo counting failed-after-saving files; undo confirmation and stable run names; plain flag messages; links followed for the Music app check; overridden tags said; the sure-match and per-track rules above; the Discogs redirect and token rules; 4 MB covers; trimmed tokens. **Docs review** (two personas): the facts were corrected (read-only and linked files are left, not failed; JSON proposals include unchangeable files; new copies get new dates; hard links found only on macOS and Linux); the proposals were applied with the owner's +1 (2026-12-24): the backup optional, a new empty folder and a Windows example; Music app users told to skip; a `Proposed:` line in the sample; read each change before saying yes; undo's success, the `--runs` sample, the number as a handle, a moved folder, restoring from the backup; reassurance on errors and dates; a warning on `--yes`; option combinations; Ctrl-C; glossary order and Fix log, ID3, Vorbis comments; `$XDG_CONFIG_HOME`. **Still open**: the app saves settings after `Load` even when that failed, which would drop the Discogs token; to fix with the app's Fix my music screen. | §2.9's safety rules, and the JB7's (§2.0.1): changes only where they're undoable, never on the device | Accepted 2026-12-24 (owner: "continue developing fix my music to completion") |
| D60 | `brennan fix --lookup[=musicbrainz|discogs]` (FX-3, FX-4). The service is made before anything is read (a missing or malformed Discogs token is said at once). The token comes from `BRENNAN_DISCOGS_TOKEN`, else the settings, and must be letters and digits (Command Prompt keeps quotes). Albums with problems are looked up one by one (with `--apply`, only those with a file that can be changed, after the JB7 and Music app refusals); `Unknown Album` isn't; a count every 10 albums, and an estimate up front (up to 7 requests an album at 1 a second). `fix.Lookup` stops at the first sure release and passes over releases the service can't find. Only sure matches give proposals (D59's rule); the rest get a note in the report and in JSON (`lookups`, `lookup_stopped`). Unreachable or busy ends the lookups, once, in the client's plain words; a refused token is an error naming where it came from; another error is that album's alone. `--only` limits a lookup's proposals to its kinds' fields (`fix.Limit`); the album's own folder picture wins over a looked-up cover (`fix.PreferOwnCovers`), and two covers chosen count in `Overridden`. "Change what differs" (`Proposal.Replaces`) is left out under `--yes`, and said, so set tags are never changed to a release's unseen. Covers are fetched only with `--apply`, kept in `Fix covers` in the settings folder, written synced, and fetched again if a cached one isn't a picture. `--lookup` alone is MusicBrainz (pflag's NoOptDefVal), so another source needs `=`; `--lookup discogs FOLDER` and `--lookup=` get plain messages; any case is accepted. **What the two-agent review changed**: all of the above but the flag form and the sure-only rule. **Still open**: `Fix covers` isn't pruned; Ctrl-C during lookups drops what was found (exit 130, nothing written). | FX-3's lookups without risking good tags: unseen changes only fill in, and `--only` means only | Accepted 2026-12-24 (owner: "continue developing fix my music to completion") |
| D61 | The app's **Fix my music** screen (FX-4, FX-6, FX-9): the third home button. One screen chooses the folder, whether to look albums up (off by default; MusicBrainz, or Discogs with a token pasted into a password box and kept in the settings, where `brennan fix` also finds it), and a backup folder (none by default; remembered). **Check my music** runs on the run screen and prints the same report as `brennan fix` (both now call the pipeline: `CheckFix`, `RefuseFix`, `FixWritable`, `LookUp`, `FixReport`, `ApplyFixes`, `UndoFixes`, moved out of `cli`); a JB7 or Music app folder is listed but no fixes are offered. **Review**: every fix that can be made, grouped by kind; **nothing is ticked at first** (FX-4: nothing is written without a yes); a kind's box ticks all of that kind; each fix lists its fields, each with its own box, so a field can be left out (per album, per field, per kind). **Make the changes…** says how many files, any tag set twice, and where the backup goes, then asks once more. Failures make "Finished, but some files couldn't be changed" (`ErrNotFixed`). **Put back a run…** lists the runs with something left to put back, newest first, and puts back the chosen one whole. Settings are no longer saved over a settings file that couldn't be read (`settings.ErrDamaged`: only a damaged one is replaced), which would have lost the Discogs token. Not offered in the app (yet): `--only`, undo album by album. **Review** (two agents) changed: a stale review can't overwrite tags changed since the check (`FileChange.Was`: a field that's neither its proposed old value nor the new one leaves the file, "its tags have changed since they were checked"; the CLI gains this too); putting back refuses a run whose folder is now on a JB7 (in `UndoFixes`, for both); the token is saved only when Discogs is chosen, so a box left empty by a failed read doesn't wipe it; a clean library isn't told to fix its tags; each part's changes are a wrapped label beside its box, so the review fits the window; the runs list scrolls, and shortens long folder names, and says if a run's record can't be read; the backup folder is checked at **Make the changes…**, keeping the ticks; no settings folder is said before checking; ticking a kind counts once; **Review the fixes** on the Fix screen goes back to the review; the retry hint differs between CLI and app (`FixRun.RetryHint`); a looked-up cover is named by its source; a stopped check doesn't offer the review. **Docs review** (two personas, twice: the command-line part, then the app part): facts corrected directly; the proposals applied with the owner's +1 (2026-12-24): the backup's default and where to put it, first-timer defaults (one album, which kinds first), what to do on the JB7 after fixing and after putting back (in the app section), what the app remembers (the token as plain text in the settings file), lookups (what's sent, two fixes per album, time, MusicBrainz first), the Discogs token step by step, lookup errors in If something goes wrong, glossary rows (Settings folder, Environment variable), `$XDG_CONFIG_HOME/Brennan Toolkit` exactly, all of `fix`'s exit-1 cases; and a refused folder with no proposals now says why. |
| D62 | Three of Fix my music's loose ends. **Stopping during lookups** (Ctrl-C, or Stop in the app) still changes nothing, but `LookUp` returns what it found with the error: the report is printed (JSON too) with the rest `Not looked up` and "Lookups stopped: you stopped them, so N albums weren't looked up", then the command exits 130 (no questions, no changes) and the app shows "Stopped. Nothing was changed" (its check has its own notes, not the fix run's). **Looked-up covers** (`Fix covers`) are removed by `fix.PruneCovers` at the start of lookups that fetch covers, once 30 days (`CoverAge`) past their last fetch or reuse (a reuse touches the file); only our own names (`musicbrainz-*`, `discogs-*`, JPEG/PNG, regular files) are removed. **`ffmpeg/smoke-test.sh`**: `art()` checks the width is a number before comparing, and the EXIT trap fails a run that didn't reach its end (the bash 3.2 gotcha); a script test fakes an ffprobe that answers `N/A`. **What the two-agent review changed:** a stop while a cover is fetched now also says the lookups were stopped and marks the rest (the album found keeps its proposal, without the cover); the app's stopped check says just "Stopped. Nothing was changed." (it may have listed nothing yet). Not tested: the smoke test's EXIT-trap sentinel (nothing in the script can now raise an expansion error after the trap; an `08` width only fails its check). |
| D63 | `tagwrite` writes **M4A** (AAC and Apple Lossless; `.m4a`, `.mp4`, `.m4b`) and **AIFF** (`.aif`, `.aiff`, `.aifc`) tags, with the same rules as FLAC and MP3 (D58): only the tag data changes, every other byte is copied and checked, and each change has an exact undo. The writer now works from a **layout**: where a file keeps its tag data (start to end) and the pieces a new copy is made of (new bytes, or ranges of the original, each copied range hashed and read back). **AIFF**: the tag is an ID3v2 tag in an `ID3 ` (or `id3 `) chunk, wherever it is; a file with none gets one at the end, and loses it again on undo; the `FORM` size follows. Refused: not `FORM`/`AIFF`/`AIFC`, a `FORM` size that isn't the file's, chunks that don't fill the file exactly (cut short, data after), two ID3 chunks, an empty one, data after the tag in its chunk, a pad byte that isn't 0. Other chunks (`NAME`, `AUTH`, `ANNO`) are left as they are: ffprobe, and the Music app, read the ID3 tag over them. **M4A**: iTunes items in `moov/udta/meta/ilst` (`©nam`, `©ART`, `aART`, `©alb`, `©gen`/`gnre`, `©day`, `trkn`, `disk`, `cpil`, `covr`, and free-form `----` items named for a field, such as `ALBUM ARTIST`); every other item and atom kept byte for byte. A `free` atom right after `ilst` is its padding: kept when the tags fit, else 2 KB is added. When the moov changes size, the atoms holding `ilst` change size and every `stco`/`co64` chunk offset past the moov moves by the same amount (a moov before the sound, as with `+faststart`); one pushed past 4 GB is refused. A file with no tags gets them: the missing `ilst`, `meta` (with iTunes' `mdir` handler) or `udta` is made, and on undo taken away again (`NoBlock` marks it, and `Size` says how many were missing). Refused: no moov, two, fragmented (`moof`, `mvex`), atoms that don't fill the file, two `ilst` (or, with none, two places one could go), a damaged item or table, a field stored in an unexpected type (UTF-16 text, say), and an `.m4a` holding other sound (MP3). All M4A pictures are covers (they have no picture types). `Supported` accepts these, and says why others can't be changed. Tested on files made by ffmpeg (moov last and first, AAC and ALAC, covers bigger than the padding, with the decode check) and on hand-made layouts; and on 12 copied M4A files from the owner's library: 11 changed (album artist, year, cover), checked and put back byte for byte, 1 refused as fragmented. No AIFF from the library was tried (none in the sample), only made ones. A `meta` straight under `moov` is refused (a second set would be made). The Music app's own folder stays refused (Q-FX7); the guide also says files it plays from elsewhere are best changed in it (or re-read with Get Info). `gnre` genres are named from ffmpeg's own 191 (read back through ffprobe). **What the two-agent review changed:** an M4A with no tags at all was refused at write time in jargon ("no ilst atom"): its tags are now made (above); the genre table was only the first 80, and an unknown number was shown one less; the Music app caveat covers every kind of file; CLI.md and the guide describe the M4A and AIFF details (what changes, what's refused, M4A pictures all being covers); a test for a moov with its tables after the tags. **Docs review** (two personas): facts corrected (an M4A tag is always written under its standard iTunes name; files the Music app plays from your own folders are changed, so that's a warning, not a refusal; old covers are cleared at the next lookup; no claim about which tag players read first); proposals applied with the owner's +1 (2026-12-24): the Music app's own folder said early, the Music app paragraph split by where the files are, the AIFF `NAME` detail under Advanced, M4A cover wording, Stop during lookups in the app section, and CLI.md's extensions, refusals, Ctrl-C during lookups and padding. Not checked: whether the Music app's Get Info re-reads changed files (the owner to try). | FX-8. One writer for all four kinds keeps the safety rules in one place | Accepted 2026-12-24 (owner: "continue with all the still open") |
| D64 | Phase 8 planned (§2.8, B2-1 to B2-12): one profile, `b2`, for the B2, B3, B3+ and BB1, as they run the same software (owner, 2026-12-24); USB first (`b2Export/music/Artist/Album/NN Title.ext`, no `id` files, no paced copy, FLAC/MP3/WAV/AAC/ALAC as they are), then NAS mode. Brennan's pages (read 2026-12-24) confirm the `NN Title` naming, the 175-character names, FAT32 and MBR, and that ALAC plays and AIFF, Ogg, Opus and WMA don't (correcting §2.8's earlier note). Without a CD drive, the real export layout is learned by importing what we write and exporting it back (L-B2). Q-B2-1 to Q-B2-7 open | The engine was kept device-neutral for this (D16, D17), so it's a profile and a few rules, not a rework | Accepted 2026-12-24 (owner: proposals 1–6 agreed; release 0.2.0, then Phase 8 as 0.3.0-dev) |
| D65 | Phase 8 step 1, the engine and CLI (§2.8): the `b2` profile, "Brennan B2, B3, B3+ or BB1", marked unconfirmed. The profile gains `Nested` (`AlbumPath` gives `Artist`, `Album`), `Numbered` (always `NN Title`, three digits from 100 tracks), `TrackSeparator` (` - ` in a compilation's names), `DiscFormat` (` (Disc n)`; the JB7 keeps ` CDn`), `MaxName` (175), `MakeMusicDir`, `Paced` (JB7 only), `Load` (the menu named afterwards: JB7 *Restore Music*; B2 *USB Functions > Import USB C*, B3 and BB1 *USB Functions > Browse USB A*, then the folder and *Next*, from Brennan's "Music Transfer & Backing Up" page, which the owner pointed to; the B3+ isn't named there) and `Unconfirmed`. `drive.Open` never makes folders: for a `MakeMusicDir` profile with no music folder it checks the path is the drive's top (its volume differs from its parent's), that no file is in the way and that there's no `hardfi` (Brennan: don't mix the two; a drive with both is used), and sets `MakeMusic`; the first `WriteAlbum` makes `b2Export/music`, so a dry run makes nothing. `WriteAlbum` takes `Artist/Album` for a Nested profile (each name checked; an artist folder made for a failed album is removed again), still writing into the unfinished folder and renaming into place. `Find` looks in the artist folder; with no info files, `Holds` counts a track there in another format (`01 Hunter.flac` for `01 Hunter.mp3`), so `--existing replace` replaces an album added before as FLAC. `transfer` plays M4A holding AAC or ALAC; `best` makes other lossless tracks FLAC. `add` passes no pause for an unpaced profile. CLI: `--device jb7|b2`; with `b2`, `--as` defaults to `best`, and `--pause` and `--id-files` are refused. The JB7's behaviour and tests are unchanged. The app's device picker comes next. **The review** (two agents) changed: a re-add to a B2 drive said every album "has an id file" and to replace it (the check now needs a profile with one); the lock, free space and the Mac eject used the music folder before it existed, so the first add ran unlocked (they now go by `Drive.Anchor`: the top until it's made); `Taken.Claim` cut a joined `Artist/Album` to 255 and lost the ` (Disc n)` (it now claims the last part only); three-digit numbers applied to the JB7's `--numbered` too (now `Numbered` profiles only); folders made for a failed first album, and an artist folder on every failure path, are removed again; float and 32-bit sources go to CD WAV under `best`, as FLAC can't hold them exactly; the unfinished folder is in `b2Export`, beside `music`, so the import never sees half an album; plainer errors (no volume ID; a Linux example; a file in the way, `ErrInTheWay`; a JB7 user given a `b2Export` drive is told about `--device b2`); `add` prints the unconfirmed note; `eject --device`; `--device` takes any case and `b3`, `b3+`, `bb1`; `add --help` covers the B2. **Risk to test** (L-B1): `music` is a short lowercase name, so macOS and Windows give it no FAT long-name entry; if the B2 family finds names only by those, as the JB7 does (D55), a stick made from a Mac or PC shows nothing. The owner (2026-12-24): the later players run Linux, with Linux's own FAT driver, not the JB7's hand-written firmware, so this is probably fine; to be confirmed by L-B1. The docs proposals (a task page, *Put music on your B2, B3, B3+ or BB1*; try one album first; hi-res; changing an album on the player) were agreed by the owner and applied; the import menus come from Brennan's page (2026-12-24), to check on the BB1; the second docs review's proposals (drag the folder into the terminal, a drive with the player's own export, albums already there, a stopped run, the `--device` aliases and FAT16) agreed by the owner and applied | The rules come from Brennan's guides (D64); every JB7 rule stays in its profile, so the B2 is new fields, not branches in the engine | Proposed 2026-12-24 (owner: "start the B2+ support as 0.3.0-dev") |
| D66 | Phase 8 step 1, the app (B2-1): a **Your player** choice at the top of the Add screen, *Brennan JB7* (the default) or *Brennan B2, B3, B3+ or BB1 (not yet tested)*, remembered in the settings (`add.device`, `jb7` or `b2`). For the B2 family the screen says it hasn't been tried on one yet, names the drive's card and button for the player (*4. Your player's drive*, *Add to my player*), offers *Best sound: keep lossless as it is* (the default) and *Smallest: everything MP3*, and leaves out the JB7's pause, *Album details* and numbered names; the pause remembered for the JB7 is kept. Switching players takes the new player's default for *Tracks become*, and checks the drive again for it. The home screen's button names the player last used (*Add music to my B2, B3 or BB1*), and its description says "your Brennan". **The review** (two code agents, two docs personas) changed: the player is remembered as soon as it's chosen (not over a settings file that can't be read); *Tracks become* is remembered for each player (`add.as` for the JB7, `add.b2As`), so switching back shows the player's own choice; a drive check started for one player is ignored if it ends after another was chosen (a race, now tested); the button names all four (*Add music to my B2, B3, B3+ or BB1*); a JB7 user given a `b2Export` drive is told about *Your player* as well as `--device b2`; Shrink, Fix my music and `idfile` refuse a `b2Export` drive's music as they do a JB7's (`PlayerDrive`); the closing notes no longer name the JB7's button or only the JB7; the screenshot shows the drive's card whole. Docs fact corrections applied; the rest are proposals for the owner | One screen for both keeps the JB7 guide and its screenshot as they were, with the player asked first, as everything below depends on it | Accepted 2026-12-24 |
| D67 | Cover art for the B2 family (B2-6, Q-B2-5): the profile's `Cover` (`cover.jpg`; none for the JB7) is written after an album's tracks, at most `CoverSide` (500) pixels across and down, as Brennan's album-art page asks ("jpg and not very much bigger than 500x500"; the owner pointed to it). The pictures tried, best first: those in the part's folder, then the album's (`library.FolderImages`: `cover`, `folder` or `front` first, never one named as the back, disc or booklet, nor over 4 MB, as Fix my music chooses; a plain file once links are followed), then each track holding a cover (`tagwrite.CoverPicture`, read from where its data starts, by the type its tag gives). The first that reads is made to fit by `art.Fit`, in Go (`golang.org/x/image/draw`, already in the build through Fyne), as our ffmpeg makes no pictures (D4): a JPEG that fits is copied byte for byte; a bigger one, or a PNG, is scaled (Catmull-Rom, keeping its shape, a see-through PNG onto white) and saved as a JPEG (quality 90) in the temporary folder. A picture over 100 million pixels isn't decoded. `Holds` ignores the cover, so adding again still finds the album there. A cover that can't be kept leaves the album without one, never fails it. **The first review** (two code agents, two docs personas) changed: tag pictures read by their type from where their data starts (a search for a JPEG's first bytes took the tail of a PNG, reproduced); every track tried; folder pictures plain files within 4 MB; the drive writes a cover only for a profile that has one; docs facts. Then the owner's pointer to the 500x500 advice replaced "as it comes, JPEG only" with fitting. **Its review** changed: the limit is the decoded picture's memory (`art.MaxBytes`, a 6000 x 6000 colour picture, so a 16-bit PNG counts double; a 794 KB 16-bit PNG had taken 917 MB), with a quick bilinear first step for big pictures; a JPEG is copied as it is only if it decodes whole, is baseline YCbCr or grey, and has no EXIF turn (a phone's photo is turned the right way up); when an album has pictures but none can be used, the run says why (`no cover: …`); a copied cover's size is checked as a track's is; covers are prepared ahead like conversions; `golang.org/x/image` is now a direct requirement. A cover's colour profile isn't kept (colours may shift a little) | A cover is what a player with a screen shows first, the old export has one beside the tracks, and Brennan says huge pictures cause problems; scaling in Go needs no picture encoder in our ffmpeg | Accepted 2026-12-24 |
| D68 | The B2 family's drive rules (B2-8): the profile's `MaxDrive` (2 TiB, which takes any drive sold as 2 TB) and `MBR`, from Brennan's "2TB or less" and "MBR (Master Boot Record)". `drive.Open` adds a warning (not a refusal) for a drive over the size, or one whose partition scheme is GPT; the scheme comes from `diskutil info -plist` (the volume's `ParentWholeDisk`, then its `Content`) on macOS, udev's `ID_PART_TABLE_TYPE` on Linux, and `IOCTL_DISK_GET_PARTITION_INFO_EX` on the volume on Windows (drive letters only). What can't be read (a disk with no partition table, a volume on a folder, no udev) gives no warning. Warnings name the profile's own guide (`Profile.Guide`), in the plan, the confirm question (warnings first, then the question) and the app's drive dialogue. The size is the FAT volume's, not the whole disk's: a FAT32 volume on a drive with 512-byte sectors can't pass 2 TiB anyway, so this catches a big drive formatted whole, and the docs say "volume". **The review** (two code agents, two docs personas) changed: a profile with no drive rules (the JB7) asks the system nothing; `diskutil` runs by its full path with a 5-second limit, and not at all when the volume can't be read; Linux also reads the partition's own `ID_PART_ENTRY_SCHEME`; a Windows test runs the real check on CI; the GPT warning says formatting erases everything; a boundary test at 2 TiB; the guide's fix is split by problem, says plainly that formatting erases the drive (and the player's export on it), and gives Disk Utility's steps with the scheme it starts on | Warnings, as the rules come from Brennan's pages and are untested on a player (a GPT stick may well work: the players run Linux); a refusal would stop users for a rule that may not hold. Reading the scheme needs no extra rights on any system. To check in L-B1 with a GPT stick | Accepted 2026-12-24 (D68: warnings, not refusals, until a GPT stick is tried) |
| D69 | Fix my music on old MP3s (and any file with damaged sound) (found by the owner's run on the test library: 114 of 895 files refused, all kept as they were). **ID3v1 only**: ffmpeg reads ID3v1 only when there's no ID3v2 metadata, so a file's first ID3v2 tag hid its end tag and the check saw the title, artist and so on vanish (69 files). Now, for an MP3 with an ID3v1 tag, every field ffprobe reported that the fix doesn't set and the ID3v2 tag lacks is added to the new ID3v2 tag, and listed in the undo, so putting it back still gives the old tag byte for byte; the ID3v1 tag is left. **Damaged frames**: the sound check decoded strictly (`-xerror`), so an original with a broken frame couldn't be checked (45 files). Now, when the original fails a strict decode, both copies are decoded passing over damage (`encode.AudioHashAnyway`) and must match, on top of the byte-for-byte check of the sound. The ID3v1 comment is carried too, as a COMM frame with language `XXX` (ffmpeg reads any other language as `comment-eng` and so on), and the undo takes it out again (`Undo.Comment`). Still refused, safely: files whose sound doesn't start where an MP3's should (7; one with nothing before it now says it doesn't start with MP3 sound), an ID3v1 year ffmpeg reports but that isn't a real year (`0000`), and taking away a value only the ID3v1 tag holds (ffmpeg would still read it there). Review: check failures no longer say "the disk gave an error", and an undecodable original says so plainly, without ffmpeg's output or the path | The byte-for-byte copy check already proves the sound unchanged; the decode is a second check against tags laid out where a decoder would play them, which a lenient decode still gives. Carrying the ID3v1 values is what a reader of the new file needs to see the same tags | Accepted 2026-12-24 |
| D70 | On macOS the folder window is the app's own `NSOpenPanel` (cgo, `internal/ui/picker_darwin.go`), shown on the main thread from the goroutine that asks, which waits for it; no helper program. The owner found (edge build a6501ca, 2026-12-24) the D46 window's sidebar greyed out and ignoring clicks again, while `osascript -e 'choose folder'` from Terminal worked: zenity activates its osascript helper before making it a normal app, and macOS's cooperative activation doesn't always let a helper take focus from the app in front, so it's down to timing. The app is already in front, so its own panel has the focus. The owner confirmed the sidebar works in a local build. One window at a time: asked again while one shows, it's brought to the front, so a window lost behind the app's is found by clicking Choose again. The panel itself is checked by hand (it needs a person); `onePanel` is tested. Code review (two agents) changed: one panel at a time (brought forward when asked again), a path conversion that can't raise, an autorelease pool, and D28's wording. Windows and Linux keep zenity (D28) | A beginner must be able to pick a folder in the system's own dialog (D28), every time | Accepted 2026-12-24 |
| D71 | Names read back from a drive are compared in one Unicode form (NFC, case aside): after writing (tidy, each wanted name counted once), and when looking for an album already there (Find, Holds). Found by the owner (B2 stick, macOS): "05 Sleepy Joe's Café.flac" failed the album as "unexpected". macOS's msdos driver stores what it's given as composed (NFC) UTF-16 in the long-name entries (checked on a FAT32 image), but lists names decomposed (NFD). The JB7 is untouched (its names are ASCII); Linux and Windows hand back the bytes written. Still open: on Linux, an album folder some other tool wrote in NFD would be looked up (Has) by its NFC name and so get a second folder beside it, nothing lost | The player reads composed names, so nothing changes in what's written; the check only stops refusing its own files | Accepted 2026-12-24 |
| D72 | A looked-up release that isn't a sure match, but has the album's title, artist and tracks per disc (only the lengths are off: a vinyl rip's tracks rarely match), now gets its fixes proposed, marked (`Proposal.Unsure`; the fix's text ends "It may not be this album … check each change"), for a person to check: nothing is ticked in the app (as always), and `--yes` leaves them out (said). A track whose length is off already keeps its own title and number (it gets the album's year, genre, cover). Releases further off (another title, artist or track count) still propose nothing. MusicBrainz and Discogs alike (`fix.Fit`). When none is sure, `Lookup` puts close ones first, then the most lengths that fit. Close also covers "no lengths to compare" and 0 of N fitting. Code review (two agents) changed: the closest release taken, not the first fetched; a kind's box in the app leaves unsure fixes out (ticked one by one); a failed cover keeps the "not sure" note; JSON `unsure` and `replaces`; shorter wording, said once, that's right when no lengths are known; the note says tracks of another length keep their titles; `Plural` gives "fixes" (and "album folder is/are" is worded apart). Not done: covers are still fetched for unsure releases with `--apply --yes`, then not used Asked for by the owner (2026-12-24): a vinyl rip of Western Stars matched Discogs's in title and 13 tracks, but only 1 of 13 lengths | Lengths can't tell a right release from a wrong one for a rip, so a person decides; widening the 3 seconds would let another pressing's running order pass as sure | Accepted 2026-12-24 |
| D73 | Lookups and a busy service (the owner found MusicBrainz "always busy", 2026-12-24). MusicBrainz is asked every 1.1 s (requests sent a second apart can arrive closer), and a busy answer is retried up to 10 times, waiting 1, 2, 4, then 5 s, each with up to 0.5 s at random (about 45 s; Retry-After still wins, over a minute gives up). A live test (2026-12-24, 28 requests, 1.1 to 4 s apart) found MusicBrainz refusing about three in four with 503 "Retry-After: 1" whatever the pace, its X-RateLimit headers showing a pool of 400 shared by all its users: it's busy as a whole, not limiting us, and refusals land at random, so short waits and more tries do better than long waits (at 3 in 4 refused, a request fails all 11 tries about 4% of the time). After the third refusal of a request, `fix` says "MusicBrainz is busy: still trying…", once an album (`Client.OnBusy`, via `fix.MusicBrainz.WhenBusy`). Still busy after that, the album is noted as passed over and the next tried; three busy albums in a row end the lookups, as one that can't be reached does at once (Discogs alike). A close release (D72) with nothing to add (and no cover, which `--apply` would offer) says so, not "check its fixes". The busy note reads "Passed over: MusicBrainz was busy, so look it up again later"; the third busy album in a row is counted with those not looked up. The estimate counts 1.1 s a MusicBrainz question. Code review (two agents, twice) changed: a line while it keeps trying (once an album), the nothing-to-add note kept from contradicting `--apply`, the estimate, the note's wording, the album-details guide's pacing | A busy spell passes; one album's bad luck shouldn't end a long run, and three in a row is a busy spell worth stopping for | Accepted 2026-12-24 |
| D74 | The BB1 live tests (L-B1, L-B2, part of L-B5, 2026-12-24; `docs/dev/LIVE-TESTS.md`) confirm the `b2` profile over USB: the BB1 imports what `add` writes (FLAC, AAC, MP3, accents, `cover.jpg`, track order, titles from the tags), its own backup writes the same layout (`b2Export/music/Artist/Album/NN Title.ext`, `NN Artist - Title` on compilations), and its import copies the music in. Its NAS share (`music`, SMB, `root`/`brennan`) holds the same `Artist/Album` tree without `b2Export/music`, so B2-10 can write there with the same names. A copy into it shows after *Scan Disk* only, and the BB1 names albums by **folder** (one title over two discs shows as two albums, `… (Disc 1)`, `… (Disc 2)`), so the folder names `add` writes are what the player shows. Copying from macOS leaves `._` files beside each file on the share (its SMB client, whatever it's told), so B2-10 must remove them, as `drive.Clean` does; it must leave no empty folder either (the BB1's own empty `My Albums` shows after a scan as an artist with 0 albums); and copy one file at a time, as the BB1 is a single-core Pi Zero whose screen slows while copying. Found: the BB1's *Browse USB A* shows the drive's top, `.Spotlight-V100` included (the JB7 never looks there, D35); its backup once left tracks empty while saying "All Done", and a second backup doesn't replace files already on the stick; its web page has an undocumented upload. Decisions for the owner (proposed): take "not yet tested" off for the BB1; guide lines on the backup; whether to look at stopping `.Spotlight-V100`; NAS writing (B2-10) over SMB rather than the undocumented upload | What the player itself writes is the best evidence for what it reads | Accepted 2026-12-24 (owner +1 to all four). Done: `Profile.Unconfirmed` became `Untried` ("B2, B3 or B3+"), so the app's choice reads *(tested on the BB1)*, its note and `add`'s say which players are untried, and the docs say tested on the BB1; the B2 guide covers the Mac's hidden folders in *Browse USB A*, an album shown twice while the drive is in, folder-named albums (so a disc shows as its own album, `:` left out), and checking a player's own backup. B2-10 (NAS writing) next |
| D75 | B2-10, writing to the B2 family over the network (owner +1 2026-12-24 to the option name `--device b2-share`, and to a third player choice in the app rather than a checkbox under the B2 one): a `b2-share` profile, `device.B2Share()`, is `b2` with `Share` set, no `MusicDir` (the share's top is the music folder, D74), no `MaxDrive`/MBR, and *Settings > Maintenance > Scan Disk* as its `Load`. `drive.Open` for a share skips the FAT, size, scheme and computer-made checks; instead the folder must be on a network drive (`remoteVolume` per OS: macOS `MNT_LOCAL` clear; Linux cifs, smb2, smbfs, nfs, or FUSE under `gvfs`; Windows `DRIVE_REMOTE`), `ErrNotShare` otherwise, must be called `music` (`shareVolume` gives the share's name: macOS `Mntfromname`, Linux mountinfo's source or the gvfs `smb-share:…,share=` folder, Windows the UNC root or `WNetGetConnection` for a letter; `ErrOtherShare` otherwise, so a NAS's share is never written to or tidied), and must be the share's top (`ErrShareFolder`: by volume, or for gvfs, a folder of gvfs itself). A USB profile given a network folder says so (`ErrIsShare`). The unfinished folder is hidden on a share, and one per run (`.Brennan Toolkit unfinished album XXXXXXXX`), as the BB1 lists every top folder as an artist after a scan and two computers may write at once (locks are per computer); others' are removed once a day old. Before each album the share is checked again (a dropped Linux mount leaves a local folder). `._` removal per file and per folder and the unmade folders of a failed album are as for USB; the end's `Clean` tidies the share's top only, not the player's library. Replace says in the plan that it deletes the player's own copy. Not done (review): a rescue for the hidden copy after a failed swap (older logic); one lock for two paths to the same share; separate remembered paths for the drive and the share (done in D77); Amended 2026-12-24 (owner): `shrink`, `fix` and `idfile` refuse a folder on a share called `music` as they refuse a player's USB drive (`PlayerDrive`, through `drive.OnPlayerShare`); `add` still reads one as a source. A NAS's share called `music` can't be told from the player's, so it's refused by them too, and accepted by `--device b2-share`. Each album a scan finds is judged too (`JB7Albums`), so a share mounted inside the folder is caught. Left (review): a share whose name can't be read (a failing `WNetGetConnection`, an unreadable mountinfo) counts as not the player's for these checks, as refusing on every error would stop shrink where shares can't be read at all; a mount of a folder inside the share (`//bb1/music/Dido`) reads as that folder's name, to look at after L-B6. Brennan's NAS guide (brennan.co.uk, *How-to guides: NAS*, B2 and B3 only) adds: Start NAS restarts the player once and stays on until *Stop NAS* (same menu; the B3's is *Settings & Tools > Maintenance*); Windows lists the player under Network as `BRENNANB2`/`BRENNANB3`; after deleting or renaming music, restart, then *Scan Disk* (so the guide says so for Replace); it gives *Settings > Scan Disk* for the scan. The BB1 shows its address at the bottom left of its display (the owner). Brennan's BB1 menu summary: *Settings & Tools > Maintenance* holds *Scan Disk* and *Start NAS* (a toggle) on the BB1, as on the B3; the B2's is *Settings*. The profile's `Load` and the messages name both (L-B5's "Settings → Maintenance" was short for it). No eject: `--eject` and `eject --device b2-share` are refused, the app hides its checkbox (keeping its value for USB), and the end says to Scan Disk. Over SMB rather than the BB1's undocumented web upload (D74). Not yet run on a real share: L-B6 | A third choice keeps each card and message about one thing (a drive, or a share), where a checkbox would leave the USB wording to explain away; detecting the network drive catches the likely mix-ups (a local folder, the stick) before writing | Proposed |
| D76 | Copies bigger than their originals, and tidier left-out lists (owner's Shrink runs, 2026-12-23; accepted to do 2026-12-24): Shrink's plan notes tracks whose copy will be more than 5% and 64 KB bigger than they are (the 64 KB so the estimate's allowance for tags and art doesn't decide it for a short track; tracks whose length is unknown or guessed, where the estimate is the space check's generous 3×, aren't counted), with a warning when the copies take more room than the originals in all; for MP3 it suggests the offered rate nearest the growing tracks' own (from their bytes and length) when that's below the chosen one, else lossless only. Add's notes lossy tracks made bigger MP3s, with the same rate, and makes no claim that the player can't play them (a B2-family player plays AAC, converted only with Smallest). Terms name the choices: --bitrate/--from lossless, or the app's "MP3 quality" (Add), "Quality" and "Convert: Lossless ones" (Shrink). Shrink lists AAC left out when making FLAC from both (it was passed over silently) in one line (a single one by name; not with copy-the-rest, which copies them), and copy-protected tracks as a count per album folder (those at the top of the folder shrunk named one by one) (`shrink.LeftOut.Kind`) | Said where the user can still change it, before anything is written; a library of thousands of AAC or protected tracks no longer floods the plan | Done |
| D77 | The app remembers the USB drive and the player's network share apart (`settings.Add.Drive` and `Share`; the D75 review's open item): switching **Your player** between a USB choice and the network choice shows the other's path, kept as it was; the JB7 and B2 USB choices keep sharing one drive. Settings from before (no `apart` marker, which this version always writes), with the player on the network share, read their `Drive` as the share. Both paths, the player and the marker are saved as soon as one is chosen or the player is switched, not only when albums are added, so a switch and quit can't leave a file that reads as the old kind (review). Switching clears the line under the path (the other's free space or check). An older app reading the file ignores `share`, shows the USB drive's path for the network choice (its check says it can't use it), and drops `share` and the marker when it saves: after upgrading again that file reads as the old kind, so the share is chosen again | Switching back and forth no longer makes you choose the drive or share again, nor checks a USB drive as a share | Done |
| D78 | Recordings of records named or tagged by **side position** (owner, 2026-12-26: VinylFlow, beside VinylStudio). VinylFlow (open source, read 2026-12-26) writes `Artist - Album/A1-Title.ext` (FLAC, AIFF or MP3 320k), `folder.jpg`, and either "sequential" tags (the default for new installs: a disc per record, A+B disc 1, C+D disc 2, track numbers 1 to N per record, the position kept in `VINYLPOSITION`) or "vinyl" (the track tag is `A1` itself, no disc). Positions come from Discogs: a side letter, possibly repeated (`AA1`), a number, a part (`B6.1`, `A1a`), or a side alone (`A`). `probe.Tags.Position` is `VINYLPOSITION`, or a track tag holding a letter. The scanner (`library.sides`) puts an album in side order when every track has a position (tags first, else the file name's `A1-`, `A1 - `, `A1. ` or `A1 `), no two the same, and, from file names alone, the sides start at A (so `B52 - Rock` isn't side B); sides go to L. The tracks are numbered 1 to N in that order and take the folder's disc (0 for a plain album), so **a double LP is one album**, sides A to D, not split by record (owner: agreed); a double CD still splits. Titles from file names drop the position. A top-level `Artist - Album` folder whose tracks have no tags at all takes its names from that. No new kind in the picker: found on its own. On the player tracks keep `NN Title` (owner: agreed; the B2 family's layout needs it). **Fix my music** doesn't change the source for this (owner: agreed): Add reads the positions as they are; an option to turn "vinyl" tags into numbers (keeping `VINYLPOSITION`) can come later if wanted. **The review** (two agents) changed: file names are held to less than tags (sides A–L with a number, `-`, ` - ` or `. ` after it, only a numbered part), never in a JB7 backup, so an untagged backup's `A1   Caught In The Middle` and `B52s   Love Shack` keep their artists and order; tags take any side, a repeated letter after the single (a double-A single's `AA1`), and VinylFlow's other part forms (`B6-1`, `B4-a`, `B4.a`); records in disc folders, each with its own sides, play in side order disc by disc; `Dido/Dido - No Angel` is the album `No Angel`, and an untagged album folder chosen itself takes its `Artist - Album` name; Fix my music leaves a record's track and disc tags alone in a lookup (which also fits a double LP to a release of two discs, `lookupParts`), in "Number the tracks" and in tagging from names (so VinylFlow's `A1` tags stay); the docs say the JB7 doesn't number names unless asked. Left: one track without a position (a bonus added by hand) turns side order off for the album, as the docs say; Shrink's copies beside their originals share their positions, so that folder's order is as before (copies beside originals already double every album) | Order from the record itself, wherever the program put it; strict enough that ordinary names are never taken for sides | Accepted |
| D79 | **Symbols spelled with "/" in JB7 names** (owner, 2026-12-26, testing a real VinylFlow double LP, Ed Sheeran's `+-=÷× (Tour Collection)`). The JB7's ASCII spelling (`layout.ASCII`) turns `÷` into `/`, and the fraction slash `⁄` that NFKD makes of `½` into nothing, and `Clean` then drops the `/` from names: `+-=÷×` became `+-=x`, the album `÷` had no name, and `½` read as `12`. In names (`device.asciiName`) a `/` from spelling becomes `-` (`+-=-x`, `1-2`), a tag's own `/` is still dropped (`ACDC`), and a name that is `÷` alone is `Divide`, because `-` would be taken for Ed Sheeran's album `-` (owner: liked as a workaround for now). The id file's text keeps `/` as the JB7 does (`+-=/x`, `1/2`), with the same `Divide`. The same goes for `⅓`, `℅` and the division slash `∕` (now spelled `/`); a full-width `／` counts as the tag's own and is dropped. The B2 family keeps names as they are. **The review** (two agents) changed: a `÷` beside an invisible character (a byte-order mark) is still `Divide`, and the full-width slash. Left: an album added before this with the old spelling (`+-=x`, `Live 12`, or `Unknown Album` for `÷`) isn't recognised by its new name, so adding it again writes a second folder; delete the old one on the JB7 (only affects these rare names). `:` and `\` still drop out (`1:2` → `12`), as before | Every mark of a symbol name still shows, and the one album named by `÷` alone reads as its spoken name | Accepted |

## 13. Status

### Where things stand (2026-12-22)

- The source repos and microcloud-ui have been reviewed. This plan and `CLAUDE.md`
  are drafted. Q1–Q7, Q9 and Q10 are answered. JB7 research is in §2.0.
  B2/B3/BB1 support is recorded as Phase 8 (§2.8, D17).
- **Plan signed off (2026-12-22).** Go 1.27.5 and golangci-lint 2.16.0 are installed
  on the owner's Mac. The public repo was created as `moon127/jb7-toolkit` with this
  plan as its first commit.
- **Now: Phase 0 (bootstrap).** Done locally:
  - renamed to **Brennan Toolkit** (D21): repo `moon127/brennan-toolkit` (GitHub
    redirects the old URL), module `github.com/moon127/brennan-toolkit`, command
    `brennan`, app ID `io.github.moon127.brennantoolkit`, and an "unofficial"
    disclaimer in the README, the docs, the app and the CLI help;
  - the Go module, `cmd/brennan` (no args → GUI, a command → CLI);
  - the `cli` (cobra: `version`), `ui` (Fyne home screen) and `version` packages,
    all with tests;
  - `make lint test check hooks`, the coverage gate script and the git hooks;
  - `ci.yml` (lint, plus tests on ubuntu/macos/windows, the gate, and a build);
  - the docs skeleton (index, glossary, how the JB7 stores music, the four
    `docs/dev/` pages).
- **Pushed and on CI** (2026-12-22): the first CI runs found and fixed a push
  trigger that skipped branch pushes, missing Wayland headers on Linux, and four
  reachable `golang.org/x/image` vulnerabilities (govulncheck). Dependabot is on.
  Lint, Linux and Windows are green. The macOS job has three times been cancelled
  after 15 minutes because GitHub had no macOS arm64 runner ("not acquired by
  Runner of type hosted"), so macOS has no CI result yet; to be handled with the
  edge workflow so that capacity can't block edge builds.
- **Windows programs (D20)**: `make build` on Windows also writes
  `bin/Brennan Toolkit.exe`; CI builds it and checks, with `scripts/pe-subsystem.py`,
  that it's a GUI program and `brennan.exe` a console program. The first design
  (console attach) was reviewed by two agents and dropped; see D20. The second
  review found and fixed: cobra reading `os.Args` when given nil arguments (the app
  would have treated a dropped folder as a command and exited with no window);
  a Go test now checks the Makefile and CI name the real `cli.AppOnly` (the linker
  ignores `-X` on a missing symbol); a double-clicked `brennan.exe` points to the
  app; `make run` opens the app on Windows; the PE check verifies the header magic
  and avoids `\r` under Git Bash; the script tests check their cross-compile.

  Reviewed by two code reviewers (2026-12-22), which led to these fixes:
  - **Windows double-click would never open the GUI**: cobra's "mousetrap" exits
    when started from Explorer. Now disabled, with a test;
  - `.gitignore` no longer drops audio fixtures under `testdata/`;
  - the coverage gate rejects a non-numeric threshold and explains an empty
    profile; the commit-msg hook ignores comments and catches more forms;
  - `scripts/test-scripts.sh` tests the gate, the hook and the ignore rules;
  - the Makefile version comes from `v*` tags via `JB7_VERSION` (not `$VERSION`),
    and `.exe` is added on Windows;
  - CI: `make test` on Linux and macOS, coverage uploaded even on failure,
    `govulncheck`, concurrency cancel, no CI rerun on release tags, and no
    persisted checkout token;
  - the home screen gets a plain-words line under each button and is centred;
    cobra's `completion` command is hidden.

  Known and accepted for now:
  - the GUI-error exit path in `main.go` can't happen (Fyne's `ShowAndRun`
    returns nothing): a start-up failure panics instead;
  - the gate runs on Linux and macOS, so Windows-only files (`//go:build
    windows`) won't be measured. Revisit D7 when the first one appears.

  Still to do in Phase 0:
  - the user docs for Windows, once there's a download (README download section,
    getting-started page): use "Extract All", not run from inside the zip (the
    bundled ffmpeg needs its folder); unblock the zip so SmartScreen asks once,
    not per program; open `Brennan Toolkit.exe` and pin that one; `brennan.exe` is
    for terminals (put its folder on `PATH`); what to do if antivirus quarantines
    an unsigned program; dragging files onto the app does nothing yet;
  - repo rulesets (need the owner's OK);
  - the README download section.

  Later, recorded from code review: a per-drive lock before the device-write phase
  (the app and a `brennan` command could otherwise write to the same JB7 at once),
  and a log file or error dialog before 1.0 (errors in the Windows app build have
  no console to go to).
- **Edge builds (D23)**: `edge.yml`, `make licenses`, `make dist`,
  `scripts/publish-edge.sh`. Packaging was checked locally on macOS: the universal
  `.app` runs on both architectures (Intel under Rosetta), needs macOS 13, and its
  signature verifies after unzipping. Linux and Windows packaging, and `make` on
  Windows, are first exercised by the workflow. Finder's `-psn_…` argument is now
  ignored, so the `.app` can't quit on it. Reviewed by two agents, which led to:
  the macOS minimum (the build had silently required the build machine's macOS
  26); licence files from module subfolders (fonts under the OFL, GLFW's zlib C
  code, HarfBuzz); macOS built and published in its own jobs; files uploaded
  before the tag moves, and a deleted tag or release recreated; `APP_VERSION`
  required; stricter script tests, including `publish-edge.sh` against a stand-in
  `gh`. The first edge release (2026-12-22) was downloaded and checked: checksums,
  contents, the Windows program types and the licence notices. Its Linux builds
  needed glibc 2.38 (Ubuntu 24.04 runners), which rules out Debian 12 and
  Raspberry Pi OS Bookworm, so Linux now builds on Ubuntu 22.04 (glibc 2.35); the
  job logs the newest glibc symbol needed.
- `docs/PREPARE-A-DRIVE.md` now has the real menu steps (Backup Music, then hold Stop
  once the first track starts). Docs review: 13 proposals, owner +1 (2026-12-22),
  applied; the details marked for checking are live test L-9.
- **ffmpeg (D24)**: `ffmpeg/build.sh`, `ffmpeg/smoke-test.sh` and the `ffmpeg`
  workflow; `docs/dev/FFMPEG.md`. Built and smoke-tested locally on macOS (both
  architectures). Reviewed by two agents, which led to: cover art (JPEG, PNG with
  zlib, BMP) that the MP3 and M4A writers can copy (before, any file with art
  failed to convert); more PCM decoders; tiny committed test files in
  `ffmpeg/testdata/` that the smoke test reads; guards that can't pass when
  ffmpeg doesn't run; `ffmpeg/check-linkage.sh` (no stray MinGW DLLs, glibc 2.35
  at most, system libraries only on macOS); the Intel macOS slice tested under
  Rosetta; a signature check that accepts only the pinned key; a combined
  BUILD-INFO for the universal build; a bad download deleted; a concurrency group
  that won't clash when another workflow calls this one. Bundling into the
  downloads followed (D30, below).
- **Release workflow (D25)**: `release.yml` and `scripts/publish-release.sh`,
  tested against a stand-in `gh` in a throwaway repo; `docs/dev/RELEASING.md`.
  No tag has been pushed: the first real run will be the first release, which is
  the owner's call.
- **Phase 1 started**: `internal/layout` (naming helpers and the old tools' parsing
  cases), `internal/device` (the JB7 profile: music dir, formats, album and track
  names) and `internal/ffmpeg` (finding ffmpeg and ffprobe, running them, the
  version). Reviewed by two agents, which led to D26 (names from cleaned parts,
  stand-ins, lengths that keep " CD<n>", unique names), and in `ffmpeg`: a
  cancelled run reports the cancel; a `Cmd`/`Run` shape that streams output, for
  progress; errors keep ffmpeg's last three lines; a bundled copy without its
  executable bit is skipped; a configured program is used as it is; the ffprobe
  beside ffmpeg is preferred; Homebrew's folders are tried on macOS (an app opened
  from Finder doesn't get them on PATH); D7 amended for Windows-only files.
- **Phase 1, scanning**: `internal/probe` (ffprobe's JSON: codec, quality, length,
  tags, cover, DRM) and `internal/library` (D27: albums from iTunes,
  VinylStudio, JB7 or any folders; discs, numbers, titles and play order;
  flags; the codec and file-type summary; the DRM list as CSV). Reviewed by two
  agents; their findings are in D27's reasons. The SC-5 wording ("possibly
  protected") was agreed by the owner on 2026-12-22.
- **`brennan scan` (D29)**: the command, with `--json`, `--albums`, `--drm-list`,
  `--kind`, `--min-tracks` and `--ffmpeg`; Ctrl-C exits 130. User docs: "Check
  your music library" and the command-line reference `docs/CLI.md`. Edge builds
  now include ffmpeg (D30); the not-found error says first to keep it beside
  `brennan`. Code-reviewed (findings in D29). Docs reviewed by the two personas;
  all 23 proposals got the owner's +1 (2026-12-22) and are applied.
- **Native dialogs (D28)**: agreed by the owner; wired up with the GUI.
- **ffmpeg in the downloads (D30)**: edge and release builds bundle our ffmpeg
  and attach its sources, through shared steps with the Actions cache. Checked
  locally on macOS (the app's signature holds with ffmpeg inside, and `brennan
  scan` uses it); the Linux and Windows packaging is checked by CI only. L-8 now
  includes running a scan with the bundled ffprobe on a fresh machine.
- **Phase 2: writing to the JB7 (D31)**: `internal/drive`, `internal/transfer`,
  the JB7 profile's ASCII and short-name rules, the `id` file writer, and
  `brennan add` (`--dry-run`, `--yes`, `--existing`, `--pause`, `--numbered`).
  Checked end to end on a FAT32 disk image on macOS (raw directory entries read
  back: order, long names, no `._` entries). User docs: "Add albums to your JB7",
  the `add` section of `docs/CLI.md`, and updates to the drive, JB7 and glossary
  pages. LIVE-TESTS now has a running order for the owner's two JB7s (L-2, L-3,
  L-6, L-7, L-9 to L-13). Not done yet in Phase 2: ejecting the drive (SY-8), the
  cleanup of `.fseventsd`, `.Spotlight-V100` and `.Trashes` at the drive's top
  (SY-7; the JB7 is believed to ignore them), a per-drive lock, and converting on
  the way (Phase 3 onwards). The lock matters more now: two adds to one drive at
  once would share the unfinished-album folder (no music would be lost, but both
  would fail). Code-reviewed by two agents (findings in D31). Docs reviewed by the
  two personas: their proposals (grouped A–I) got the owner's +1 (2026-12-22) and
  are applied. Not tested on a Linux or Windows FAT drive (CI covers
  the code; the FAT check reads `vfat` and `FAT32`).
- **Phase 3 started: converting on the way (D32)**: `internal/encode`, and
  `brennan add --as auto|mp3|wav --bitrate`. Albums from the Music app, iTunes
  and FLAC libraries now go onto the JB7. Real conversions tested with our ffmpeg
  build and Homebrew's on macOS, and with Ubuntu's in CI; Windows runs only the
  fake-runner tests. Checked end to end on the FAT32 image. Converting the next
  album while one is written is still to do. Code-reviewed by two agents (findings in D32). Docs reviewed by
  the two personas: their proposals (A to L) got the owner's +1 (2026-12-23) and
  are applied, with the WAV rewrap (M). Live tests to add when hardware is back:
  does the JB7 play converted MP3s with cover art, gapless albums, a WAV with a
  `LIST` chunk. Windows still has no real-ffmpeg test in CI.
- **`brennan shrink` (D33)**: the master library to FLAC (default, checked bit for
  bit), AAC or MP3, in place or to `--out`, originals deleted only with
  `--delete-originals` after each copy's check. Replaces `jb7-hardfi-encode`.
  Real FLAC and AAC conversions tested with our ffmpeg; checked end to end on a
  scratch library (FLAC, then delete; ALAC replaced by AAC). New user page
  `docs/SHRINK-YOUR-LIBRARY.md`; its two-persona docs review (proposals A–K) got
  the owner's +1 (2026-12-23) and is applied, including the Music app's real
  folder name on a Mac (`Media.localized`) in every example. Its code part (K: the
  art estimate uses the real cover size, at least 64 KB, where the audio stream's
  bit rate is known) came with the Phase 4 commit, after review.
- **Phase 4: `id` files and MusicBrainz (D34)**: `internal/musicbrainz`,
  `internal/idfile`, `brennan idfile` and `add --id-files`. Replaces the
  MusicBrainz part of `vinylstudio-to-jb7`. Tested with fakes and a local test
  server (fixtures trimmed from real MusicBrainz answers); live against
  musicbrainz.org: a 13-track "No Angel" was matched without asking, and the
  questions were driven through a pseudo-terminal. After the review fixes,
  MusicBrainz was overloaded (503 for everyone), so the final build was checked
  live only as far as reporting it busy. New user page `docs/ALBUM-DETAILS.md`;
  its two-persona docs review (A–M) got the owner's +1 (2026-12-23) and is
  applied, with the four code items it raised (D34). Not tested: Windows' console, and whether
  the JB7 shows MusicBrainz `id` files as expected (live test, when hardware is
  back). ID-8 (Brennan's CD database) is still research.
- **Tidying and ejecting (D35, SY-7, SY-8)**: `add` removes the junk computers
  leave on the drive at the end of every run; `add --eject` and `brennan eject
  DRIVE`. Checked on macOS with a FAT32 disk image (junk removed, music kept,
  ejected). Not tested: Linux (`udisksctl`) and Windows (Shell Eject) for real,
  only with a faked runner: live test L-18.
- **One run at a time per drive (D36)**: `add` and `eject` lock the drive (a lock
  file on the computer); checked across two processes on macOS.
- **Converting ahead (D37)**: the next album is converted while one is written.
  Next: Phase 5 (the pipeline and settings), then the GUI (Phase 6).
- **Phase 5 started (D38)**: `add --suffix`; remembered settings for the app
  (D39, not wired up until the GUI); the shared pipeline (D40) that the CLI's add
  and eject now run on.
- **Phase 6 started (D41)**: the app's Add music screen, on the pipeline, with its
  user docs and screenshot. Shrink moved onto the pipeline (D42), and the app's
  Shrink music screen (D43) runs on it; both show a progress bar (D44). The
  newcomer walkthrough passes (D45) and its docs proposals are applied (owner's
  +1, 2026-12-23): **Phase 6 is done**, pending live tests with the app.
  **Open bug (owner, macOS edge build, 2026-12-23):** while Shrink read a large
  iTunes library, switching away left no way back to the app, and no app on the
  Mac would take focus (menu bar stuck on Finder) until the app was brought to
  the front from outside; then it worked. Separately, the folder dialog's sidebar
  ignored clicks: that is fixed in D46, to confirm on the edge build. The focus
  lock-up during the scan is still unexplained (no dialog was open then) and
  stays open. Afterwards the Dock was confused too (clicking Safari showed it in
  Applications), so it may be macOS's state rather than the app. **Then (owner,
  2026-12-23): rebooting the network KVM the Mac is used through cleared it**,
  with no reboot of the Mac. Likely a key (Cmd) the KVM left held down:
  Cmd-click on a Dock icon shows it in Finder, as seen. So probably not the app,
  and the sidebar test (D46) may be confounded too. **Closed (owner,
  edge build 8b64e16, 2026-12-23):** the folder window's sidebar takes clicks,
  and a long Shrink of a large library on a NAS can be switched away from and
  back to (Cmd-Tab and the Dock) while it reads.
- Shrink can copy the rest as it is, making a complete new library in another
  folder (D49), after live tests on an old iTunes library (owner, 2026-12-23:
  293 Apple Lossless tracks to FLAC and 2,832 AAC tracks to MP3, all checked; the
  originals untouched). Feedback from those runs, done in D76: say why AAC is
  left out when making FLAC; warn when the copies will be bigger than the
  originals (AAC to 320k MP3); list copy-protected tracks as a count per album.
- **Fix my music, first part** (D56): `brennan fix FOLDER` lists likely tag mistakes,
  read-only, with docs. **Second part** (D58): the engine that proposes fixes,
  writes tags (FLAC, MP3: our own exact writer) with checks, logs and exact
  undo. **Third part** (D59): `brennan fix --apply`, `--runs` and `--undo`, with
  docs; the MusicBrainz and Discogs lookup clients and matching. **Fourth part**
  (D60): `--lookup`. **Fifth part** (D61): the app's Fix my music screen, review
  and Put back a run, with docs and screenshots. **Then** (D62): stopping during
  lookups keeps what was found; looked-up covers are removed after 30 days unused;
  the ffmpeg smoke test's `art()` and EXIT trap hold under bash 3.2. **M4A and
  AIFF tags** (D63) are written too, completing FX-8 (WAV tags stay out: convert
  to FLAC). **Phase 8 planned** (D64, §2.8): the B2, B3, B3+ and BB1, one profile;
  the owner agreed the proposals. **0.2.0** (Fix my music) tagged 2026-12-24;
  Phase 8 step 1 is now under way as 0.3.0-dev: the engine and `brennan add
  --device b2` (D65), unconfirmed, reviewed, with its task page
  (`docs/ADD-MUSIC-B2.md`); the app's **Your player** choice (D66); `cover.jpg`
  beside the tracks (D67), made to fit 500 x 500; drive warnings for over 2 TB or
  GPT (D68). Fix my music on old MP3s (D69), from the owner's run on the test
  library: ID3v1-only files and damaged sound no longer refused. The Mac folder
  window is the app's own (D70): its sidebar greyed out again with the helper. Accented names on a
  B2 stick from a Mac no longer fail the album (D71). Lookups not sure of a release with the
  album's title, artist and tracks (a vinyl rip) now offer its fixes to check (D72). A busy MusicBrainz is waited for longer and skips one
  album rather than ending the lookups (D73). The owner accepted D66 to D73
  (2026-12-24), keeping D68's warnings rather than refusals. The BB1 live
  tests (L-B1, L-B2, part of L-B5, D74) passed over USB; the BB1's own backup writes
  our layout. Albums copied into its NAS share appear after *Scan Disk*. Still to try: a
  short all-lower-case folder name, a GPT stick, a Linux-made stick, a cut-off
  network copy. The owner accepted D74: the B2 family is now marked tested on the
  BB1. Writing to its NAS share (B2-10, D75) is built, as `--device b2-share` and
  a third player choice in the app, tested on folders made to look like a share;
  not yet on the BB1 itself (L-B6). Shrink and Add say when copies will be bigger than their originals, and Shrink counts AAC left out of FLAC and copy-protected tracks per album (D76). The app remembers the USB drive and the network share apart (D77).
  **0.3.0** (the B2 family) tagged 2026-12-24 on 66486d8 (owner: "cut 0.3.0 in
  time for Christmas"), before L-B6: the owner, the only user so far, tests
  writing to the share over the next few days. `main` is 0.3.1-dev: with no big
  features planned, minor releases follow as testing finds things (owner). Recordings of records named or tagged by side (VinylFlow's `A1-Title`) play in side order, a double LP as one album (D78).
  **0.3.1** (VinylFlow's side order, D78, accepted) tagged 2026-12-26 on the plan commit after the owner's testing
  (owner: "lets cut 0.3.1"); `main` is 0.3.2-dev. JB7 names keep a mark for symbols spelled with "/" (`÷` → `-`, a lone `÷` → `Divide`, D79).
  **0.3.2** (D79) tagged 2026-12-29 (owner: "yes lets push"); `main` then becomes 0.3.3-dev.
- **0.1.0's first tag failed its release**: the macOS tests found a bash-3.2-only
  script bug (D23 amended); its edge macOS job had been cancelled. The owner chose
  to re-tag `v0.1.0` on `main` once the fix is green. `ffmpeg/smoke-test.sh`'s
  `art()` now checks the width is a number (D62).
- **0.1.0 published** (2026-12-24, by the owner), re-tagged on ff56b83 after the
  first tag's failure; the release run needed six tries of its macOS build.
  `docs/INSTALL.md` and download links followed (D57), with the owner's +1 to the
  nine Fix my music docs proposals. `main` is 0.2.0-dev; next is Fix my music
  (Phase 9).
- First live restore (2026-12-23): Restore Music adds, doesn't replace (L-6); our
  `id` files, written from a Mac, aren't read (L-3), so none are written from macOS
  or Windows (D55); SY-13 (writing FAT entries ourselves) would bring them back.
- **Fix my music** is planned as Phase 9 (§2.9, FX-1 to FX-9); the owner answered
  Q-FX1 to Q-FX9 on 2026-12-23 (Discogs with a token, undo in the app, backup
  offer; rips become FLAC masters, so FLAC tags come first and WAV tags later,
  if at all). Next: a sample FLAC export from VinylStudio or VinylFlow, then
  build it as the next phase.
- Add's **Tracks become** has **Best sound** (lossless stays lossless as WAV,
  lossy becomes MP3), with MP3 still the default (D53); compilations follow the
  tags as they are (D54). To do: a loading-time estimate (owner to time a JB7
  restore); the warning when copies will be larger than their originals is done (D76).
- Tidying a drive no longer lists `.Spotlight-V100` or `.Trashes` that the Mac
  won't remove while the drive is mounted (D52), from the owner's live Add test.
- The app has an icon (D51): the Mac app's Dock icon, the Windows programs'
  icon in File Explorer, and the window and taskbar on Windows and X11 Linux.
  Still to do: a Linux desktop entry (needed on Wayland).
- Long runs no longer bog down the app (D50): updates are batched, the window
  shows the latest 200 lines, and Save report keeps the whole report. To confirm
  on the next edge build with a big library. Open: keep the computer awake during long
  runs; a "Get Brennan Toolkit" page before the first release; live tests on a
  real JB7 with the app.
- Docs review: all 11 proposals got the owner's +1 (2026-12-22) and were applied,
  including a new beginner page, `docs/PREPARE-A-DRIVE.md`.
- Waiting on the owner: the JB7 menus (above), live tests L-2 to L-5 when
  the JB7 is next on, and a single-artist JB7 backup (Q13). Repo settings
  (rulesets) and publishing workflows need the owner's OK before they're switched
  on.
