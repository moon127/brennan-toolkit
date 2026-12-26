# Command-line reference

This page lists every `brennan` command and option, the exit codes, and the JSON
output, for use in a terminal or in scripts. To get started instead, see
[Check your music library](CHECK-YOUR-LIBRARY.md) and
[Add albums to your JB7](ADD-MUSIC.md).

## Before you start

- Brennan Toolkit on your computer. Run `brennan` with no command to open the app.
- On Windows, the command is `brennan.exe`. `Brennan Toolkit.exe` is the app, and
  always opens the app, whatever it's given.
- `brennan --help`, and `brennan COMMAND --help`, show the same details in the
  terminal.

## Commands

| Command | What it does |
|---|---|
| `brennan` | Opens the app |
| `brennan scan FOLDER` | Reports what's in a music folder. Changes nothing |
| `brennan add FOLDER... --to DRIVE` | Adds albums to a JB7 drive, in play order (or, with `--device b2`, a B2, B3, B3+ or BB1 drive; with `--device b2-share`, one of those players over the network) |
| `brennan shrink FOLDER` | Converts music on your computer to take less space |
| `brennan idfile FOLDER...` | Makes each album's `id` file in its folder on your computer, from its tags or MusicBrainz (`add` copies it to the JB7 only from Linux) |
| `brennan fix FOLDER` | Lists likely mistakes in a music folder's tags, album by album, and with `--apply` fixes them (FLAC, MP3, M4A and AIFF), with an undo |
| `brennan eject DRIVE` | Tidies up a JB7 drive (or, with `--device b2`, a B2, B3, B3+ or BB1 drive) and ejects it, ready to unplug |
| `brennan version` | Prints the version (as does `brennan --version`) |

## `brennan scan FOLDER`

Reads every audio file under `FOLDER` and prints a report. The report covers the
formats and file types it found, the albums that need a look, and the
copy-protected (DRM) tracks. `FOLDER` can be a music library, a VinylStudio or VinylFlow export,
any folder of albums, or a USB drive with a JB7 backup. Given a drive (or its
`hardfi` folder) whose top level holds nothing but `hardfi`, apart from hidden and
system files, the scan starts in `hardfi/music`. Otherwise it scans the whole
folder.

The files it reads: `.mp3`, `.m4a`, `.m4p`, `.mp4`, `.aac`, `.flac`, `.wav`,
`.wave`, `.aiff`, `.aif`, `.wma`, `.ogg`, `.opus`, `.ape` and `.wv`, in any case. Hidden files and folders,
and `$RECYCLE.BIN` and `System Volume Information`, are skipped. Links to folders
aren't followed.

| Option | Default | What it does |
|---|---|---|
| `--albums` | off | Lists every album, with the folder name (one per disc) it gets on a JB7 |
| `--drm-list FILE` | none | Writes the copy-protected and possibly protected tracks to `FILE` as CSV. `FILE` must end `.csv`, and be new or a list written by an earlier scan (one that starts with its header row); anything else is refused. The list is written whole or not at all |
| `--json` | off | Prints the whole result as JSON instead of the report (see below) |
| `--kind KIND` | `auto` | The folder layout: `auto`, `itunes` (`Artist/Album`), `vinylstudio` (`Artist   Album`) or `folder` (names from tags) |
| `--min-tracks N` | `4` | An album with fewer tracks is flagged as short |
| `--ffmpeg LOCATION` | found by itself | The folder holding `ffmpeg` and `ffprobe`, or the `ffmpeg` program. When it's not given, Brennan Toolkit looks beside itself, then on `PATH`, then (on a Mac) in Homebrew's and MacPorts' folders. |

Before reading any files, the scan runs `ffprobe -version` once. If that fails, it
stops with `Error: ffprobe (PATH) won't run: …` and exit code 1.

While it runs, it shows progress on the terminal (on standard error). The progress
line is left out when standard error is a file or a pipe. A folder it can't open,
or a link to a missing file, is reported on standard error as
`Couldn't open PATH: REASON`, and the scan goes on.

### The DRM list

`--drm-list` writes CSV with a header row, in UTF-8:

| Column | Holds |
|---|---|
| `Artist` | The album's artist |
| `Album` | The album |
| `Track` | The track's title |
| `Status` | `protected`, or `unreadable: protected or damaged` for an `.m4a` or `.mp4` that couldn't be read |
| `File` | The file's full path |

A value that starts with `=`, `+`, `-`, `@`, a tab or a carriage return gets a `'`
in front, so that a spreadsheet doesn't run it as a formula. The list is written to
a temporary file in the same folder and then renamed, so an existing list is
replaced only once the new one is complete.

### JSON output

`--json` prints one object, shown here shortened to one entry per list. Its
`schema` is `1`. Keys may be added in later
versions; a key renamed or removed raises `schema`. Lists are always lists (`[]` when empty), never `null`. Durations are in
seconds and bit rates in bits per second; `0` means not known.

```json
{
  "schema": 1,
  "root": "/Users/sam/Music/Music/Media/Music",
  "summary": {
    "tracks": 1204, "albums": 98, "artists": 61,
    "bytes": 14800000000, "duration_seconds": 266400,
    "codecs": [{"codec": "aac", "tracks": 880, "min_bit_rate": 256000, "max_bit_rate": 256000, "lossless": false}],
    "file_types": [{"ext": "m4p", "tracks": 3, "protected": 3, "maybe_protected": 0, "jb7_plays": false}]
  },
  "albums": [{
    "dir": "/Users/sam/Music/Music/Media/Music/Dido/No Angel",
    "artist": "Dido", "title": "No Angel", "kind": "itunes",
    "compilation": false, "disc": 0, "suffix": "",
    "small": false, "order_unknown": false, "protected": false, "maybe_protected": false,
    "jb7_folders": ["Dido   No Angel"],
    "tracks": [{
      "path": "/Users/sam/Music/Music/Media/Music/Dido/No Angel/01 Here With Me.m4a",
      "title": "Here With Me", "artist": "Dido", "disc": 0, "number": 1, "bytes": 8123456,
      "codec": "alac", "bit_rate": 1050000, "sample_rate": 44100, "channels": 2, "bits_per_sample": 16,
      "duration_seconds": 254.1, "has_cover": true, "protected": false, "maybe_protected": false
    }]
  }],
  "skipped": [{"path": "/Users/sam/Music/Locked", "error": "open /Users/sam/Music/Locked: permission denied"}]
}
```

| Key | Meaning |
|---|---|
| `root` | The folder scanned (inside `hardfi/music` for a JB7 backup) |
| `summary.artists` | Album artists, so all compilations count as one, "Various Artists" |
| `summary.duration_seconds` | A number, which can have a fraction |
| `summary.codecs[]`, `summary.file_types[]` | Most tracks first |
| `summary.codecs[].codec` | The codec as ffprobe names it (`aac`, `alac`, `mp3`, `flac`, `pcm_s16le`, ...), or `unreadable` |
| `summary.codecs[].lossless` | A lossless codec: a JB7 MP3 copy would be much smaller |
| `summary.file_types[].ext` | Lower case, with no dot: `m4a` |
| `summary.file_types[].jb7_plays` | The JB7 plays this file type as it is; others are converted |
| `albums[]` | In order of artist, then title, ignoring case |
| `albums[].kind` | How the names were read: `itunes`, `vinylstudio` or `folder` |
| `albums[].disc` | Non-zero when this folder is one disc of several (`Album CD2`) |
| `albums[].suffix` | A `[...]` suffix on a VinylStudio or JB7 folder name, such as `[DL]` |
| `albums[].small` | Fewer tracks than `--min-tracks` |
| `albums[].order_unknown` | A track has no number in its tags or file name |
| `albums[].protected` | A track is copy-protected |
| `albums[].maybe_protected` | A track is possibly copy-protected |
| `albums[].jb7_folders` | The folder name the album gets on a JB7, one per disc |
| `albums[].tracks[]` | In play order: disc (none counts as 1), then track number, then file name in natural order ("2" before "10"). Unnumbered tracks come after numbered ones on their disc; in a JB7 backup they keep the folder's own order. A file-name number is 1–3 digits at the start, followed by a space, `.`, `-`, `_` or `)`, optionally after a `1-` disc prefix |
| `tracks[].title`, `tracks[].artist` | From the tags; otherwise from the file name. `artist` is `""` if neither says |
| `tracks[].disc`, `tracks[].number` | `0` when not known. For a record in side order (`A1`, `A2`, `B1`…), the place in that order, and the disc `0` (or the folder's) |
| `tracks[].protected` | Copy-protected: an `.m4p` file, or a protected codec |
| `tracks[].maybe_protected` | An `.m4a` or `.mp4` that couldn't be read: protected or damaged |
| `tracks[].error` | Only present when the file couldn't be read: ffprobe's message, as text for people, not for matching |
| `skipped[]` | Folders that couldn't be opened, and links to files that aren't there |
| `skipped[].error` | Why, as text for people, not for matching: it varies by system |

`root`, `dir`, `path` and `skipped[].path` are absolute paths, as the system gives
them. On Linux, a name that isn't valid UTF-8 has
its bad bytes replaced with `\ufffd` in the JSON, so it can't be opened from
there.

For example, with [jq](https://jqlang.org), list the albums whose order isn't
known:

```
brennan scan --json ~/Music | jq -r '.albums[] | select(.order_unknown) | "\(.artist) - \(.title)"'
```

## `brennan add FOLDER... --to DRIVE`

Scans each `FOLDER` (as `brennan scan` does), then copies its albums into the
JB7 drive's `hardfi/music` folder. It prints what it will do, checks there's room,
and asks before writing anything. For a B2, B3, B3+ or BB1, add `--device b2`:
what changes is under [For a B2, B3, B3+ or BB1](#for-a-b2-b3-b3-or-bb1).

`DRIVE` is the drive's top folder (`/Volumes/NAME`, `E:\`, `/media/USER/NAME`), or
its `hardfi` or `hardfi/music` folder, in any case. The drive must be FAT32 (or
FAT16) and must already hold a `hardfi/music` folder made by the JB7: `add` never
creates `hardfi` or `music`. If `hardfi` carries a real date, which the JB7 never
writes, a warning says a computer may have made it, and `add` goes on. A drive
whose format the system doesn't report (shared into a virtual machine, WSL or a
Chromebook's Linux) is refused, as is a `DRIVE` inside an album folder.

A `FOLDER` inside the drive's `hardfi/music`, or one containing it (such as the
drive's top folder or `hardfi`), is refused. Other folders on the drive are
allowed.

**What goes.** MP3s and WAVs at CD quality (`pcm_s16le`, 44.1 kHz, 2 channels, as
ffprobe reports it) are copied byte for byte: MP3s keep their bit rate, sample rate
and tags. A CD-quality WAV is copied only if it's plain: the 44-byte header
(a 16-byte PCM `fmt ` chunk, then `data`), then the audio and nothing after it,
with RIFF and data sizes that add up. One with other chunks (`LIST`, `id3 `), an
extensible header or a streamed header is rewritten as a CD WAV under `auto`,
`best` and `wav` (bit for bit the same audio), or converted to MP3 under `mp3`, and shows as
converted. A two-channel source is taken as left and right, whatever channel mask
it carries. A file is judged by what it holds, not only its name: an `.mp3` holding
AAC is converted. Other tracks are converted, as `--as` says (below); a track in a
codec our ffmpeg can't decode (such as ADPCM) is left out, noted in the plan. Extensions are
written in lower case. Copy-protected tracks, and tracks ffprobe couldn't read,
are left out and the rest of the album goes; the plan notes them. An album is
listed under `Not added` with the reason if it has a track over 4 GB (for a
converted track, its estimated size) or an artist, album or track name with no
letters left in plain ASCII.
Several reasons are joined by `; `. Tracks are written in play order: by disc,
then track number, then file name in natural order, with unnumbered tracks after
the numbered ones (a JB7 backup keeps its folder's own order). An album where some
tracks have no number goes in that order, noted "track order guessed". Each disc of a multi-disc album is its own folder (`… CD1`, `… CD2`). The
same album given twice is added once.

**Converting.** Before an album is written, its tracks to convert are converted
with ffmpeg into a new folder in the system's temporary folder, as many at once as
the computer has processors; the folder is deleted once the album is written.
While an album is written to the drive, the next album's conversion, if it
needs one, runs too, so the temporary folder can hold two albums at once; its
messages are shown when its turn comes, so the output reads one album after
another. If that conversion fails (for example, the temporary folder had room
for only one album), it's tried again in its turn, once the album before has been
written and its folder deleted, and `trying again` is shown. If the run stops
first, that conversion is stopped and its folder deleted. An MP3 is LAME CBR at
`--bitrate`, 44.1 kHz stereo, ID3v2.3, with the source's tags (the file's and its
audio stream's, where Ogg keeps them) and its attached picture copied unchanged
as cover art (if ffmpeg can't copy it, the track is converted again without it). A WAV is `pcm_s16le`, 44.1 kHz, stereo, with
triangular dither whenever the audio is resampled or has more than 16 bits
(24-bit sources, and lossy ones such as AAC, which decode to floating point; a
16-bit 44.1 kHz source gets none and comes out bit for bit), no tags, and a plain
44-byte header (bit for bit the same as the CD for a 16-bit 44.1 kHz stereo
source). Both resample with ffmpeg's `aresample`; mono is copied to both channels
at its own level, and more than two channels are mixed down with ffmpeg's
standard stereo mix. Each result is probed:
its codec, 44.1 kHz and 2 channels, its length within 1 second plus 0.5% of the
original's (not for raw AAC or MP3 streams, whose length ffprobe can only guess),
and for WAV, its header. If any track fails, nothing of that album is written,
and the next album goes on; the run ends with exit code 1 and lists the albums
not added. If the run is stopped, it stops there. Before converting, `add` runs
each conversion it needs on a moment of generated silence, so an ffmpeg that
can't (older than 5.1, or without LAME) is found before anything is written; and
before each album, it checks the temporary folder has room. Sizes in the plan,
and the space check, use estimates for converted tracks: the length at the bit
rate plus 64 KB, plus the cover art (what's left of the source after its audio,
at least 64 KB, or 1 MB when the audio's bit rate isn't known), or 176,400 bytes a second plus one second for WAV; with no
length, or a guessed one, 3 times the source's size for MP3 and 12 times for
WAV. Once an album is converted, its real size is checked against the space left
before it's written.

**Already on the drive.** An album is on the drive when a folder with its name, or
its name followed by ` (n)`, holds the same album: the `id` files' first lines
match (ignoring case) or, without an `id` file there, at least half its track
names are present. A folder of that name holding a different album is left alone,
and the new album gets the next free ` (n)` name.

**How it writes.** Albums are written one after another, each into
`hardfi/music/Brennan Toolkit unfinished album` (a leftover from an interrupted
run is deleted first): the `id` file (from Linux only), then the tracks, one at a time in play order,
each flushed to the drive and its size checked before the next starts. On a Mac,
the `._` file macOS makes beside each new file is deleted before the next file is
written. The folder must then hold exactly those files; with `--existing replace`
the old copy is deleted, and the folder is renamed to the album's name. If writing
fails or is stopped before that, the unfinished folder is removed and the drive is
as it was; albums finished before it stay. If the final delete or rename fails,
the error says where each copy is.

**Names.** Folders are `Artist   Album` (three spaces), or `Various   Album` for a
compilation. Tracks are `Title.ext`, or `Track Artist   Title.ext` on a
compilation, or with `--numbered`, `NN Title.ext`. Names are written in plain
ASCII (`Björk` → `Bjork`); characters with no ASCII spelling are dropped. Symbols
are spelled too, with `-` where the spelling would be `/` (`+-=÷×` → `+-=-x`,
`½` → `1-2`); a name that is `÷` alone becomes `Divide`. A track
with no title tag is named from its file name, less any track number and
JB7-style `Artist   ` prefix. A missing artist, album or title becomes
`Unknown Artist`, `Unknown Album` or `Unknown Track`. A name that fits DOS's 8.3
form and is all one case, or has no letters (`intro.mp3`, `ABBA.mp3`,
`1979.mp3`), gets its play-order number in front (`03 intro.mp3`), because an OS
would store it with no long name, and the JB7 only reads long names.
FAT32-illegal characters are dropped, `_` becomes `-`, Windows device names
(`CON`, `NUL`, …) get a `-`, and a repeated track or folder name (ignoring case)
gets ` (2)`. Names over 255 UTF-16 units are shortened, the title first, never the
` CDn` or suffix.

**The `id` file.** Written only when `add` runs on Linux. macOS's and Windows'
FAT drivers store an 8.3, all-lowercase name like `id` as a short entry with no
long-name entry, and the JB7 finds names only through long names, so it would
list the file as an extra track 1 called "WAV", which the JB7 can't play, so the
album's first song becomes track 2. From macOS or Windows, no `id` file is
written (not even one already in the album's folder), and the summary shown
before you say yes says so. On Linux, it's made from the tags: `Artist / Album` (or `Various / Album`),
year, genre, then one line per track (`Track Artist / Title` on a compilation), in
plain ASCII (with `?` for characters it can't spell), every line ending
`CR CR LF`. The year and genre come from the first track that has each, and the
track lines list only the tracks being written. Each disc's album line ends
` CDn`. On Linux, a single-disc album whose folder already holds an `id` file (a
JB7 backup) keeps it, if it's UTF-8 text under 1 MB with three header lines and one line per
track of the album: its header and the lines of the tracks being written (all of
them, unless some are left out) are written again as made ones are (plain ASCII,
single spaces, `Unknown Artist / Unknown Album` or `Unknown Track` for an empty
line, `CR CR LF` endings), so a file edited by hand is safe. Otherwise a new one
is made, and `idfile` says why the file wasn't used. `--id-files`
chooses where new ones come from.

| Option | Default | What it does |
|---|---|---|
| `--to DRIVE` | required | The player's drive |
| `--device PLAYER` | `jb7` | The player the drive is for: `jb7`, or `b2` (`b3`, `b3+` and `bb1` mean the same) for a Brennan B2, B3, B3+ or BB1 (see [For a B2, B3, B3+ or BB1](#for-a-b2-b3-b3-or-bb1) below), or `b2-share` for one of those over the network (see [Over the network](#over-the-network)) |
| `--dry-run` | off | Shows what would be added, and writes nothing |
| `--yes`, `-y` | off | Doesn't ask before writing, or anything else (with `--id-files musicbrainz`, albums without a clear match get their tags). Without it, `add` asks on the terminal, and fails with exit code 1 when standard input isn't a terminal (piping `y` in doesn't work: use `--yes`) |
| `--existing WHAT` | `skip` | For an album already on the drive: `skip` leaves it, `replace` writes the album again whole and puts it in the old copy's place, `stop` writes nothing at all (exit code 1) if any album is already there |
| `--pause DURATION` | `0.5s` (refused with `--device b2`) | Waits between tracks (`0`, `250ms`, `1s`, or a number of seconds such as `0.5`) |
| `--numbered` | off | Starts each track name with its number (always so with `--device b2`) |
| `--suffix TEXT` | none | Adds ` [TEXT]` to the end of each album folder's name (`Artist   Album CD2 [DL]`, after any ` CD2`; text already in square brackets, such as `"[DL] [2024]"`, is kept as it is), cleaned as names are and cut to 64 characters, except for albums whose VinylStudio or JB7 source folder already ends in a `[...]` suffix, which keep theirs. The brackets keep it apart from the album's title and disc number when the drive is read again. Refused if nothing of it can be shown. Only the folder name changes, not the `id` file. An album already on the drive is found with or without a suffix (`Artist   Album` and `Artist   Album [DL]` are the same album, if it holds the same album); two different suffixes are two copies. `--existing replace` keeps the folder's existing name |
| `--as FORMAT` | `auto` (`best` with `--device b2`) | What tracks become. `auto`: MP3s and CD-quality WAVs are copied (tagged WAVs rewritten plain, see *What goes*), the rest converted to MP3. `mp3`: MP3s are copied, everything else (CD-quality WAVs too) converted to MP3. `best`: as `auto`, but lossless tracks the JB7 can't play (FLAC, Apple Lossless, AIFF, WavPack, Monkey's Audio, WMA Lossless, and WAV that isn't CD quality) become CD-quality WAV: bit for bit from CD-resolution sources, while higher resolutions are brought down to 16-bit 44.1 kHz with dither. Lossy ones (AAC, Ogg, Opus, WMA) still become MP3. `wav`: MP3s and CD-quality WAVs are copied, the rest converted to CD-quality WAV |
| `--bitrate RATE` | `320k` | The bit rate of converted MP3s: `128k`, `160k`, `192k`, `224k`, `256k` or `320k` (`k` optional). Refused with `--as wav`. When lossy tracks (such as AAC) will be more than 5% bigger as MP3 than they are, the plan says so in a note, with the rate nearest their own that keeps them about the same size |
| `--kind KIND` | `auto` | The folder layout, as for `scan` |
| `--ffmpeg LOCATION` | found by itself | As for `scan`. When there's anything to convert, `add` checks this ffmpeg can do it, on a dry run too |
| `--eject` | off | Ejects the drive at the end, when the run had no error, or its only error was albums that couldn't be converted (the drive is complete without them), or there was nothing to add. After any other error it says `Not ejected, because of the error below.` Answering no ejects nothing, and a dry run doesn't eject (it says so). If the eject itself fails, the albums are still complete on the drive, but the exit code is `1` |
| `--id-files SOURCE` | `tags` | JB7 only (refused with `--device b2`), and on Linux only: from macOS or Windows no `id` file is written (the JB7 can't read one made there; the summary says so once), and this changes nothing. Where each album's `id` file comes from: `tags`, `musicbrainz` or `none` (no `id` file). With `tags` or `musicbrainz`, an `id` file already in the album's folder is used, as above. With `musicbrainz`, albums are looked up after you say yes and before anything is written, as `idfile` does but without the question about the tags; an album that can't be looked up, or with no release chosen, gets the tags. If MusicBrainz can't be reached or stays busy, it isn't asked again: the rest get their tags. The details go onto the drive only, not into the album's folder. A dry run doesn't look anything up |

From when it starts until it ends, including while it waits for your yes or a
MusicBrainz choice (not on a dry run), `add` keeps other Brennan Toolkit commands
and windows on the same computer, run by you, off the drive: a second `add` or
`eject` to it stops at once with `DRIVE: another Brennan Toolkit window or
command is using this drive` (exit code `1`). The lock is a small file in
`Brennan Toolkit/locks` in your user cache folder (`~/Library/Caches` on macOS,
`$XDG_CACHE_HOME` or `~/.cache` on Linux, `%LocalAppData%` on Windows), never on
the drive. The file stays afterwards, but holds nothing once the command ends,
even if it crashes. If the lock itself can't be made (for example, a home folder
on a network drive that doesn't support locks), `add` and `eject` warn and go on
without it.

The free space check counts the albums to be written, including those that replace
a copy on the drive (both copies are there until the new one is complete). It runs
with `--dry-run` too. It adds up file sizes, not the space FAT32 rounds each file
up to, so leave some room spare.

### For a B2, B3, B3+ or BB1

> **Tested on the BB1.** The B2, B3 and B3+ run the same software but haven't
> been tried yet: on one of those, check the first album you add before adding
> the rest. `add` says so in its plan too. The app
> does the same when its **Your player** is **Brennan B2, B3, B3+ or BB1**. For step-by-step
> instructions, see [Put music on your B2, B3, B3+ or BB1](ADD-MUSIC-B2.md).

With `--device b2`, `add` writes albums the way these players' own *Export*
writes them, so the player reads them back with its USB import:

```
b2Export/music/Dido/No Angel/01 Here With Me.flac
b2Export/music/Various Artists/Now 1/01 Dido - White Flag.mp3
b2Export/music/The Beatles/The Beatles (Disc 2)/01 Birthday.flac
```

What's different from the JB7:

- **Folders.** One folder for the artist (`Various Artists` for a compilation),
  and one inside it for the album, with ` (Disc n)` after the title for each disc
  of a multi-disc album. `add` makes `b2Export/music` itself, when it writes the
  first album, so `DRIVE` must be the drive's top folder (or its `b2Export` or
  `b2Export/music` folder once they're there). The drive must still be FAT32 (or
  FAT16). A drive holding a JB7 backup (a `hardfi` folder) and no `b2Export/music`
  folder is refused: Brennan advise against mixing the two on one drive. A
  drive whose FAT volume is over 2 TB (the volume's size is checked, not the
  whole disk's), or set up with the GUID (GPT) partition scheme rather than the
  Master Boot Record (MBR) one, gets a warning in the plan (Brennan's rules for
  these players), but isn't refused. The scheme is read from `diskutil` on a
  Mac, udev on Linux, and the volume's partition information on Windows (not for
  a drive mounted on a folder); when it can't be read, nothing is said.
- **Names.** Every track name starts with its number in play order (`01`, or
  `001` for an album of 100 tracks or more), as these players play tracks in name
  order and read no tags: a compilation's tracks carry their artist
  (`01 Dido - White Flag.mp3`). Each name is at most 175 characters, Brennan's
  limit. Characters FAT can't hold are left out, as for the JB7, but `_`, accents
  and other letters are kept. There are no `id` files, so `--id-files` is refused.
- **What goes.** FLAC, MP3, CD-quality WAV and M4A (`.m4a` files holding AAC or
  Apple Lossless; `.mp4` and `.m4b` are converted) are copied as they are,
  whatever their resolution. `--as` is `best` unless you give it: other lossless
  tracks (AIFF, WavPack, Monkey's Audio, WMA Lossless, WAV that isn't CD quality)
  become FLAC, bit for bit, except 32-bit and floating-point audio, which FLAC
  can't hold exactly: that becomes CD-quality WAV. Lossy ones (Ogg, Opus, WMA)
  become MP3. `--as auto` and `--as wav` also keep FLAC and M4A as they are, and
  make the rest MP3 (`auto`) or CD-quality WAV (`wav`); `--as mp3` makes
  everything MP3 except MP3s.
- **Cover art.** Each album folder gets `cover.jpg`, made from a picture in the
  album's folder or the tracks' own, at most 500 × 500 pixels (Brennan's
  advice); see [Advanced](ADD-MUSIC-B2.md#advanced) in the guide for which
  picture is used. When none can be, the plan says `no cover:` and why.
- **Writing.** Each album is still written whole into a fresh folder,
  `b2Export/Brennan Toolkit unfinished album` (beside `music`, so the player's
  import never sees a half-written album), and then put in place, with no pause
  between tracks (`--pause` is refused): the order comes from the names. If the
  first album fails, the `b2Export/music` folders made for it are removed again. An album already there is found as for the JB7 by its
  track names, in any format, so adding a FLAC album again as MP3 with
  `--existing replace` replaces it.
- **Afterwards**, on the player: on a B2, *USB Functions > Import USB C*; on a
  B3 or BB1, with the drive in USB A, *USB Functions > Browse USB A*, then choose
  the `b2Export` folder and press *Next* (Brennan's guide doesn't name the B3+'s).
  *Restore* is for JB7 backups. The import copies only what the player
  hasn't got, by name: to change an album that's already on the player, delete it
  there first. A `--suffix` is part of the album's folder name, so the player
  shows it in the album's name.
- **Ejecting.** `brennan eject DRIVE --device b2` tidies and ejects the drive, as
  `--eject` does.

### Over the network

With `--device b2-share`, `add` writes straight onto the player, through the
network share its NAS mode offers (*Start NAS*, under *Settings & Tools >
Maintenance*; on a B2, *Settings > Maintenance*): an SMB
share called `music`, with the name `root` and the password `brennan`. Connect
to it first (on a Mac, Finder's *Go > Connect to Server*, `smb://ADDRESS/music`),
then give the share as `DRIVE`:

```
brennan add ~/Music/iTunes --to /Volumes/music --device b2-share
```

The share's top is the player's music folder, so albums go in `Dido/No Angel/`,
named as above. What's different from `--device b2`:

- `DRIVE` must be the player's share: on a network drive (SMB, or NFS), called
  `music` (another computer's or a NAS's share is refused, as albums would go
  there), and the share itself, not a folder in it. On
  Linux, that's where you mounted it, or for a share opened in GNOME's Files,
  `/run/user/1000/gvfs/smb-share:server=ADDRESS,share=music` (`1000` being your
  user number, from `id -u`). It isn't checked for FAT32, size or partition scheme.
- Each album is written into `.Brennan Toolkit unfinished album` followed by a
  code for the run (so two computers adding at once don't meet), at the share's
  top but hidden, as the player lists the folders there as artists, and moved
  into place once whole. One left by a run that was cut off is removed by a later
  run once it's a day old. macOS's SMB client leaves a `._` file beside each file
  and folder it writes: each is removed as it's made, and at the end the share's
  top is tidied, but not the rest of the player's library.
- With `--existing replace`, the player's own copy of an album is deleted, even
  one it copied from a CD, and yours written in its place: the plan says
  `deletes the player's own copy` beside each.
- There's nothing to eject: `--eject` is refused, and so is
  `brennan eject --device b2-share`. Instead, on the player, run *Scan Disk*
  (under *Settings & Tools > Maintenance*; on a B2, under *Settings*): albums appear only after it. `--existing replace`
  replaces an album on the player itself, so there's no need to delete it first.
- Free space is the player's, as the share reports it.

## `brennan shrink FOLDER`

Converts tracks in FOLDER, on the computer, to a smaller format, and asks first.
Guide: [Make your music library take less space](SHRINK-YOUR-LIBRARY.md).

FOLDER is scanned as `scan` does (with `--kind auto`). The tracks converted are
those `--from` chooses, except: MP3s, which never are; tracks already in the
target's codec; tracks whose copy is already there (counted as already
converted); and, listed as left out: copy-protected tracks, unreadable files,
codecs our ffmpeg can't decode, files with a video stream (other than cover art)
or more than one audio stream, WavPack with a `.wvc` correction file beside it,
and for FLAC, floating-point and 32-bit sources, which it can't hold exactly.
With `--as flac --from all`, AAC tracks are left out too, counted in one line:
FLAC made from AAC would be bigger, and sound no better. Copy-protected tracks are counted per album folder when
there are several. Tracks whose copy will be more than 5% (and 64 KB) bigger than
they are (AAC at 256k made MP3 at 320k) get a note under the total, or a warning
when the copies take more room than the originals in all, with the `--bitrate`
nearest their own. Tracks whose length isn't known aren't counted.
Copy names are compared ignoring case and Unicode normalisation. Two sources that would make the same copy (`01 X.wav` and
`01 X.aiff`) convert only the first; the second is left out.

**Where copies go.** A copy is named like its original with the target's
extension (`.flac`, `.m4a`, `.mp3`), beside it, or with `--out`, in the same
folders under `--out` (made as needed). A copy whose name would be its original's
(Apple Lossless `.m4a` to AAC) is left out, unless `--delete-originals` is given:
then the checked copy is renamed over the original. FOLDER and `--out` are refused
on a player's drive (a path through a `hardfi` or `b2Export` folder, after
following links, or a drive whose scan would go into a `hardfi` folder) or on a
network share called `music` (a B2, B3, B3+ or BB1's own library, in NAS mode; a
NAS's share of that name is refused too), and so
is a scan that finds any album in a `hardfi` or `b2Export` folder.

**Converting.** As many tracks at once as the computer has processors. Each copy
is written as `.NAME.XXXXXXXX.brennan-partial` beside its destination (leftovers
in the folders written to are removed before the run starts), with ffmpeg's
`-xerror` (a decode error fails it; without it, ffmpeg skips undecodable data),
probed, and renamed only if it passes: the right codec;
sample rate (FLAC: the source's; AAC: the source's up to 48 kHz, else 44.1 kHz
for multiples of 44.1 kHz and 48 kHz otherwise; MP3: 44.1 kHz) and channels (MP3:
2; FLAC and AAC: the source's); length, as for `add`; and the source's title, artist,
album artist, album, genre, year, track and disc numbers, and cover art. A FLAC is
also decoded (with `-xerror`), as is its source, to 24-bit PCM, and the two are
compared by SHA-256; no audio at all fails. FLAC is
ffmpeg's `flac` at its default level; AAC is ffmpeg's `aac` encoder, CBR at
`--bitrate`, in an `.m4a` with `+faststart`; MP3 is as for `add`. All three carry
the source's tags and cover art; unlike `add`, a copy whose cover art ffmpeg can't
copy fails, rather than being made again without it. If a destination name is taken while its copy is
made, the copy is removed and the track counts as failed (a file copied as it is, with `--copy-the-rest`, counts as couldn't be copied).

**Deleting.** Only with `--delete-originals`, and only once a copy has passed its
check. The `._NAME` file beside an original is deleted with it. With
`--delete-originals`, a FLAC copy already there is checked as above, and its
original deleted if it passes. An existing AAC or MP3 copy is left, and so is
its original.

The free space check is on the disk the copies go to: all the copies, or with
`--delete-originals`, the largest few (as many as are converted at once).

| Option | Default | What it does |
|---|---|---|
| `--as FORMAT` | `flac` | What tracks become: `flac`, `aac` or `mp3` |
| `--from WHICH` | `lossless` | Which tracks: `lossless` (PCM in WAV, AIFF and others, FLAC, Apple Lossless, WavPack, Monkey's Audio, WMA Lossless), `aac`, or `all`. `--from aac` is refused with `--as flac` |
| `--bitrate RATE` | `256k` (AAC), `320k` (MP3) | As for `add`. Refused with `--as flac` |
| `--out FOLDER` | none | Puts the copies under FOLDER instead of beside their originals. Refused inside FOLDER, around it, or with `--delete-originals` |
| `--copy-the-rest` | off | Also copies, as they are, the tracks not converted (except copy-protected ones) and the other files in the albums' folders (such as cover pictures), each checked byte for byte: a complete library in FOLDER. Refused without `--out` |
| `--delete-originals` | off | Deletes each original once its copy is checked |
| `--dry-run` | off | Shows what would be converted, and changes nothing |
| `--yes`, `-y` | off | Doesn't ask. As for `add`, without it `shrink` needs a terminal |
| `--ffmpeg LOCATION` | found by itself | As for `scan`; checked as for `add` |

A track that fails is listed and the others carry on; the run then exits `1`. So
does an original that couldn't be deleted after its copy passed.

## `brennan idfile FOLDER...`

Makes an `id` file in each album's folder on the computer, which `add` then copies
to the JB7 with the album when run on Linux (from macOS or Windows, `add` writes no
`id` file: see *The `id` file* under `add`). Guide:
[Get the right album details on your JB7](ALBUM-DETAILS.md).

Each FOLDER is scanned as `scan` does (always with `--kind auto`); an album
found twice is done once. An album whose folder already holds a file called `id`
keeps it; if `add` wouldn't use the file (see *The `id` file*, and a folder of
several discs), `idfile` says why. There's no `--json` output yet.
A folder holding several discs is left alone, since each disc needs its own
`id` file on the JB7: `add --id-files musicbrainz` makes those. A FOLDER on a
player's drive, or on a network share called `music`, is refused, as for `shrink`. The file is new, never written over one:
`Artist / Album`, year, genre, then a line per track, in the JB7's format (see
*The `id` file* under `add`).

**From MusicBrainz.** The album is searched for by its artist and title
(`Unknown Artist` isn't searched for; an `Unknown Album` isn't searched at all).
A release is used without asking if it's the only one with the same title and
artist (ignoring case, spacing, Unicode forms and curly quotes and dashes; a
compilation matches a Various Artists credit) and number of tracks (in total;
disc by disc for a folder of several discs; that disc's for a folder that is one
disc of several; tracks left out of `add` count), or if all such releases are
editions of one album (one release group) with the same discs: then the
earliest. Otherwise, at a terminal, it asks:

1. which of the search results (those with the album's title and tracks first);
2. else, an artist to search for (Enter takes the one shown, `-` stops), which
   of the artists found, and which of their albums and EPs (up to 300, oldest
   first; those with the right number of tracks first);
3. else, whether to use the tags with year `1970` and genre `Unknown` where they
   have none.

In the release lists, Enter takes the first entry if it has the album's tracks
(and title), else none; in the artist list, the first artist; at the last
question, yes. Answering no to it writes nothing for the album. `--ask` shows
the first list even when a release would be used without asking. With no
terminal (standard input isn't one), an album without a release to use is
skipped: listed as `no id file written`, and not an error (the exit code stays
`0`). The year is the
album's first release (from its release group), else the release's own, else the
tags'. The
genre is the one with the most votes from the release group's genres, then the
release's genres, then the release group's tags, then the release's tags (ties go
alphabetically); tags that aren't genres (`compilation`, `live`, `soundtrack`,
`various`, …) and names that aren't plain ASCII are skipped, and the first letter
is made a capital; with none, the tags' genre. A compilation is a release credited to Various Artists, or
whose tracks are by several artists other than the release's. A release whose
disc has a different number of tracks from the album keeps the album's own track
lines and the release's other details, and says so; so does one whose tracks
across several discs in one folder are numbered again from 1 on each disc, with
no disc numbers. Tracks are matched to the release's by their place in the whole
album, so a track left out doesn't shift the others' titles. A name from
MusicBrainz the JB7 can't show (no plain-ASCII spelling) is replaced by the
album's own.

MusicBrainz is asked at most once every 1.1 seconds (a little over the second it
asks for), with a `User-Agent` naming Brennan
Toolkit, its version and its web page; each album takes at least two requests. A
busy answer (HTTP 502, 503 or 429) is retried up to 10 times, after 1, 2, 4, then
5 seconds (each with up to half a second more at random, about 45 seconds in
all), or longer if `Retry-After` asks; after a request's third, `fix` prints
`MusicBrainz is busy: still trying…` (once an album); one asking for more than a minute
gives up at once. Each request times out after 30 seconds. When MusicBrainz can't
be reached or stays busy, `idfile` stops, keeping the files already written.

| Option | Default | What it does |
|---|---|---|
| `--source SOURCE` | `tags` | Where the details come from: `tags` (as `add` makes them) or `musicbrainz` |
| `--dry-run` | off | Shows each `id` file that would be written, and writes nothing (MusicBrainz is still asked, and so are you) |
| `--ask` | off | With `--source musicbrainz`: shows the releases found even when one would be used without asking, to choose another. Needs a terminal |
| `--ffmpeg LOCATION` | found by itself | As for `scan` |

An album that couldn't be looked up for another reason, or whose `id` file
couldn't be written, is listed, the others carry on, and the run exits `1`. Running out of answers
(standard input closed) stops with exit code `1`.

## `brennan fix FOLDER`

Reads every audio file under `FOLDER`, as `scan` does, and lists the albums whose
tags look wrong, each with one line per problem and why it's suspect, then a count
of albums per kind of problem, and the fixes it proposes. On its own it changes
nothing; `--apply` makes the fixes, `--runs` lists the runs that did, and `--undo`
puts one back. The guide is
[Find and fix mistakes in your music's tags](FIX-MY-MUSIC.md).

The checks read only the tags (and whether a track has a picture in it). An album
is one folder of tracks, found as `scan` finds them: folders called `CD1`,
`Disc 2` and so on are discs of the album above. Track numbers are checked per
disc: the disc-number tag, or else the disc folder or a `1-01` file name. Tracks
ffprobe can't read aren't checked: the list ends with how many (`scan` lists
them), and the JSON gives `unreadable_tracks`.

Tags are read through ffprobe, keys in any case, the first found winning: `artist`;
`album_artist`, `album artist` or `albumartist`; `album`; `title`; `genre`; the
year from `date`, `year` or `originaldate`; the track from `track` or
`tracknumber` (`3`, `3/12` or `3 of 12`); the disc from `disc` or `discnumber`,
with the number of discs from `disctotal`, `totaldiscs` or the `/N` part; the
compilation flag from `compilation`, `itunescompilation` or `tcmp` set to `1`,
`true` or `yes` (ID3 `TCMP`, MP4 `cpil`, Vorbis `COMPILATION`). Cover art is an
attached-picture stream.

Artists are matched ignoring case, accents, a leading "The ", a standalone "&" or
"+" (read as "and"), and anything that isn't a letter or digit, so "Simon &
Garfunkel" matches "Simon and Garfunkel", but "Beatles, The" doesn't match "The
Beatles". The library's usual spelling of an artist is the one on the most tags,
counting each track's artist and its album artist (when different), on a tie the
one with more capitals and accents, then the first alphabetically.

| Kind | Reported when |
|---|---|
| `no-tags` | No track has any of the tags above (a file with only, say, an encoder tag counts as untagged). The album's other checks are skipped |
| `one-artist-compilation` | The album is filed as a compilation (more than half its tracks carry the compilation flag, or its folder or album artist is "Various", "VA" and the like, as `scan` decides), there's more than one track, and every artist tag names the same artist (spelling aside) |
| `no-album-artist` | Not filed as a compilation, tracks by more than one artist (spelling aside), and some have no album artist |
| `album-title-differs` | Tracks give different album titles (compared exactly), or some give none |
| `album-artist-differs` | Tracks give different album artists, or some give none (unless `no-album-artist` already says so) |
| `artist-spelling` | The album's artist and album artist tags spell one artist more than one way; or its artist (its album artist, else its track artists; on a compilation, its track artists too) isn't the library's usual spelling, and the usual spelling isn't on the album at all |
| `track-numbers` | Several tracks and no track-number tags (the reason says whether the file names are numbered); some tracks unnumbered; a number used twice on one disc; or numbers left out, counted from 1 on each disc up to the highest present, when fewer are left out than there are numbered tracks (more is a partial album, and isn't reported). Track totals aren't used |
| `disc-numbers` | Some tracks have a disc number and some don't; tracks give different numbers of discs; or none has one, though they're in disc folders or named `1-01` |
| `no-year` | No track has a year |
| `no-cover-art` | No track has a picture in it (a picture file in the folder is mentioned) |
| `no-titles` | Some or all tracks have no title tag |

| Option | Default | What it does |
|---|---|---|
| `--only KINDS` | all | Lists only these kinds, separated by commas (and with `--apply`, offers only their fixes) |
| `--json` | off | Prints JSON instead of the list (below) |
| `--apply` | off | After the list, asks about each proposed fix, then makes the ones said yes to (below). Needs a terminal, or `--yes` |
| `--yes`, `-y` | off | With `--apply`, makes every proposed fix without asking; with `--undo`, puts the run back without asking |
| `--backup FOLDER` | none | With `--apply`, first copies each file to be changed into a folder of the run's own in `FOLDER` (made if needed; not inside `FOLDER`'s music folder, nor holding it, nor on a JB7 drive) |
| `--lookup[=SOURCE]` | off | Also looks up each album with problems on `musicbrainz` (`--lookup` alone) or `discogs` (`--lookup=discogs`, with the `=`; needs a token in `BRENNAN_DISCOGS_TOKEN`, letters and digits only, or one saved in the app), and proposes its tags from the release that fits best; fixes from one it isn't sure of are marked for you to check (below) |
| `--runs` | off | Lists the runs that changed tags, newest first, with how to put each back. Takes no folder |
| `--undo RUN` | none | Puts back a run's changes: `RUN` is its name (as `--runs` shows it), its number in `--runs`, or `latest` (the newest with something to put back). Asks first, unless `--yes`. Takes no folder |
| `--kind KIND` | `auto` | As for `scan` |
| `--ffmpeg LOCATION` | found by itself | As for `scan` |

The JSON: `schema` (`1`), `root`, `albums_checked`, `unreadable_tracks`, and `problems`, a list (empty
if none) of objects with `dir` (the album's folder), `artist`, `title`, `kind`
(from the table) and `why` (the sentence the list shows); and `proposals`, a list
(empty if none) of the fixes proposed, each with `dir`, `kind`
(a kind from the table, or `looked-up` for a lookup's fix), `source` (`tags`, from the album's or library's tags; `names`, from folder and file names; `musicbrainz` or `discogs`, looked up), `what` (the sentence), `cover` (a picture file to put in
every track; absent if none, and never set for a looked-up fix, as `--json`
doesn't fetch covers) and `changes` (empty for a cover-only fix), a list of
`file`, `field`, `old` and `new`. It includes files `--apply` can't change (WAV,
Ogg and others); `--apply` leaves those out.
Keys may be added in later versions; `kind` values aren't renamed.

**Applying.** Each fix proposed comes from the library alone: album artists and
compilations from the track artists, spellings from the library's usual one,
disagreeing tags from the most common value, track and disc numbers and titles from
file and folder names (and, for an album with no tags at all, its artist and title
too), and cover art from a picture in the album's folder (`cover`,
`folder` or `front` first; never a back, disc, booklet, inlay or tray picture, nor
one over 4 MB). `--apply` refuses, before reading anything, a folder on a player's drive (a JB7's or a B2, B3, B3+ or BB1's) or on a network share called `music` (a B2, B3, B3+ or BB1's in NAS mode),
or the Music app's (or iTunes's) own folder, also when reached through a link.
Files whose tags can't be written here (not FLAC, MP3, M4A (`.m4a`, `.mp4`,
`.m4b`) or AIFF (`.aif`, `.aiff`, `.aifc`, AIFF-C too); an M4A that isn't AAC or
Apple Lossless; a file that's really another kind; copy-protected; or with more
than one audio stream) are
counted with the reason, and their fixes aren't offered. Answers: `y`, `n` (or
Return), `a` (all the rest), `s` (stop asking); anything else is asked again; then
a last `[y/N]` before anything is changed. Standard input closing counts as `s`,
then no.

Only the named tags change: FLAC Vorbis comments and cover pictures (types 3 and
0); MP3 ID3v2.2, 2.3 or 2.4 frames (the version is kept; an MP3 with no ID3v2
tag gets a 2.3 one); an AIFF's ID3v2 tag, in its `ID3 ` chunk (one is added at
the end if there's none; `NAME` and other chunks are left alone); or an M4A's
iTunes items in `moov/udta/meta/ilst` (made if there are none; an M4A's pictures
have no types, so a new cover replaces all of them). Every other byte is copied,
except when an M4A's tags outgrow their padding: then the atoms holding them
grow (with 2 KB of new padding), and if its details come before its sound, its
chunk offsets move with it. A field's other spellings
(`ALBUM ARTIST`, `TXXX:ALBUMARTIST` and the like) are replaced with it, under the
name the file already used (in an M4A, always the standard iTunes item: a
numbered `gnre` genre becomes `©gen`, a free-form `ALBUMARTIST` becomes `aART`). A track or disc total (`/12`) is kept. A file whose
tags can't be rewritten exactly is left as it was, with the reason: data after the
last tag, unusual padding, an unsynchronised or compressed tag, an ID3 extended
header or footer, a frame stored compressed or encrypted, several different
values in a field to set, an AIFF whose size doesn't match the file or with data
after its last chunk, an AIFF with two ID3 chunks (or an empty one), a fragmented
(streamed) MP4, an M4A with two sets of iTunes tags or with them outside `udta`,
an M4A whose chunk offsets would pass 4 GB, or an M4A field stored in an
unexpected way. A read-only file, a link, a file with more than one name
(a hard link, on macOS and Linux), and one already as wanted are left as they were
too, and counted (`Left … as it was`). The new copy keeps the permissions, not the
dates or extended attributes. Each new copy is checked (sound byte for byte and decoded, tags read back
with ffprobe) and only then renamed over the file, if it hasn't changed meanwhile.
If the original doesn't decode cleanly (a damaged MP3 frame, say), the original
and the new copy are both decoded passing over the damage (ffmpeg without
`-xerror`), and the two must still match; if even that fails, the file is left as
it isn't changed (`its sound can't be decoded to check it`). An MP3 with an ID3v1 tag gets
the ID3v1 values the fix doesn't set (its comment too) in its ID3v2 tag as well,
because ffmpeg reads only the ID3v2 tag once there is one; the ID3v1 tag keeps
its old values, and putting the run back takes the added values out again.
Each file's undo is saved before its file is replaced. Runs are kept in `Fix log`
in the settings folder, one folder per run named by its start time.

**Looking up.** For each album with problems (after `--only`; with `--apply`, only
albums with a file that can be changed, and none in a refused folder), the
service is searched by the album's artist (none for a compilation) and title,
and up to 5 releases whose tracks per disc could fit are fetched, stopping at the
first sure one. An album with no title (`Unknown Album`) isn't looked up. A count
is printed on standard error every 10 albums. A release is sure when
the title and artist (or both compilations) agree, the tracks per disc match,
and every track length both know, at least half the tracks, is within 3
seconds; one that isn't sure is used only as below. It gives up to two proposals: one filling in empty tags (and cover art, when no
track has any), one changing tags that differ (and the cover, when tracks have
one; the second is left out with `--yes`). With `--only`, only the fields of those
kinds are kept (`no-year`: the year; `no-cover-art`: the cover; and so on). A
folder picture proposed for the album wins over a looked-up cover. A track whose
length is another's gets the album's tags but not its title, artist or number.
When no release is sure, the closest is taken (the same title, artist and tracks
per disc first, then the most lengths that fit). One with the same title, artist
and tracks per disc, but lengths that don't all fit (as for a vinyl rip), still
gets its fixes, each ending `it may not be this album, so check each change`,
and JSON `"unsure": true` (`"replaces": true` marks a fix changing tags that are
set; to make only the sure ones from a script, skip fixes with `"unsure": true`);
`--yes` leaves them out, and the run says how many. A release that's further
off, none found, or another error for one album is noted under it. A service
still busy after its retries is noted under that album (`Passed over: … was
busy, so look it up again later`) and the next is tried; busy for three albums in a row, or one that can't
be reached, ends the lookups (`Lookups stopped:` after the report), and the rest
of the run goes on. Ctrl-C during the lookups
still prints the report so far (or the JSON, with `lookup_stopped` starting `you
stopped them`), changes nothing, even with `--apply`, and exits `130`. A Discogs token it refuses
stops the run with exit `1`. MusicBrainz is asked at most once every 1.1
seconds, Discogs once a second; covers (the Cover Art Archive's 500-pixel front, or Discogs's
main picture) are fetched only with `--apply` (the app fetches them when it checks), at most 4 MB, JPEG or PNG, kept in
`Fix covers` in the settings folder (at the next lookup that fetches covers, any
not used for 30 days are removed). JSON `source` is `musicbrainz` or `discogs`
for these, and `lookups` lists each album looked up, with `dir`, `result`
(`found`, `not-sure`, `not-found`, `not-looked-up` or `failed`) and `why`;
`lookup_stopped` says why lookups stopped, if they did.

**Exit codes.** Finding problems isn't an error: `0`. With `--apply`, `1` if a change was
tried and failed (printed as `couldn't change …`); files left as they were (read-only,
a link, or already with these tags) don't count; with `--undo`, `1` if any couldn't be put back (run it
again to retry them). Also `1` when `--apply` refuses the folder (on a JB7 drive,
or the Music app's own) or the backup folder, when there's no terminal to answer
at and no `--yes`, when a Discogs token is missing or refused, or for a bad
option. A file whose tags changed since the check is left as it was, and doesn't
count. `--only` limits a lookup's fixes too (`--only no-year` sets only the
year).

## `brennan eject DRIVE`

Removes the hidden files computers leave on a JB7 drive (or, with `--device b2`, a
B2, B3, B3+ or BB1 drive), then ejects it so it can be unplugged. `add` does the same tidying once it has started writing, even if
writing then failed or was stopped with Ctrl-C (and, with `--eject`, when there
was nothing to add), and with `--eject` the same eject. A dry run, or a run that
stops before writing, leaves the drive alone.

```
brennan eject /Volumes/JB7STICK
```

```
Tidied up: removed 3 hidden items your computer left on the drive (such as .DS_Store and ._ files).
Ejecting /Volumes/JB7STICK...
Ejected: you can unplug the drive.
```

The exit code is `0` once it's ejected.

For a B2, B3, B3+ or BB1 drive, add `--device b2`: the same tidying is done in
`b2Export/music` and everything in it, `b2Export` and the drive's top folder.

What's removed, and nothing else:

- in `hardfi/music` and everything in it, and in `hardfi` and the drive's top
  folder: `.DS_Store`, `.localized` and `Thumbs.db` (in any mix of upper and lower case), and AppleDouble
  `._` files (only those that start with the AppleDouble header, so a file of
  yours whose name starts with `._` is kept). Only files: a folder with one of
  these names is left;
- at the drive's top: the `.fseventsd` and `.Spotlight-V100` folders;
- at the drive's top: the Mac's `.Trashes`, only when it holds nothing but the
  hidden files above. Otherwise its other files are counted and you're told, but
  it's kept. Linux's `.Trash-1000` (and so on) isn't touched.

Links aren't followed, and other folders on the drive (outside `hardfi`) aren't
looked in, apart from its top. A file that can't be removed is listed and
harmless. A folder at the drive's top that the computer won't let go of (a Mac
guards `.Spotlight-V100` and `.Trashes` while the drive is mounted) is left,
perhaps partly emptied, without a message, as the JB7 never looks there. macOS
may make `.fseventsd` again as it ejects the drive; the JB7 ignores it.

Ejecting uses the system's own way:

| System | How |
|---|---|
| macOS | `diskutil eject`, given the drive's mount point (the drive may be a folder on a bigger USB drive). Every volume on that USB device is ejected, not just the JB7 one |
| Linux | `findmnt` finds the drive's device; `udisksctl unmount`, then `udisksctl power-off`. Powering off fails while another partition of the same device is mounted; the drive is then still unmounted and safe to unplug. Needs `findmnt` (util-linux) and `udisksctl` (udisks2), which desktop Linux has; without them, or over SSH where polkit may refuse, the error names the program: unmount the drive yourself (`umount`, or your file manager) |
| Windows | File Explorer's **Eject**, through PowerShell; then waits up to 15 seconds for the drive to go, since Windows doesn't say whether it worked. If it's still there, that's an error. The drive needs a drive letter (`E:\`): one mounted in a folder can't be ejected this way, so use File Explorer |

If another Brennan Toolkit command is using the drive, `eject` stops at once
without tidying or ejecting it: run it again when the other one has finished.
The drive must be a JB7 drive, as for `add`, with its `hardfi/music` on the same
drive as the folder given (not a link to another). If it can't be ejected
(usually a window, a program, or a terminal whose current folder is on it), the
reason is printed and the exit code is `1`.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Done. A scan that found albums needing a look is still `0`, as is a `fix` that found problems, as is an `add` or `shrink` with albums or tracks left out, or with nothing to do, or answered "no" |
| `1` | Something went wrong: a bad option, a folder that isn't there, ffprobe missing or not running, a refused `--drm-list`, a drive that can't be used or that another command is using, not enough space, an album already on the drive with `--existing stop`, an album that couldn't be converted or written, a track `shrink` couldn't convert or whose original it couldn't delete, an album `idfile` couldn't look up or write, a file `fix --apply` couldn't change or `fix --undo` couldn't put back, or a drive that couldn't be ejected. The reason is printed on standard error, after `Error:` |
| `130` | Stopped with Ctrl-C. `Stopped.` is printed on standard error |

---

[Back to the docs index](README.md)
