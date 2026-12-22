# Command-line reference

This page lists every `brennan` command and option, the exit codes, and the JSON
output, for use in a terminal or in scripts. To get started instead, see
[Check your music library](CHECK-YOUR-LIBRARY.md).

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
| `brennan version` | Prints the version (as does `brennan --version`) |

More commands are coming, to add albums to a JB7 drive and to shrink a library.

## `brennan scan FOLDER`

Reads every audio file under `FOLDER` and prints a report. The report covers the
formats and file types it found, the albums that need a look, and the
copy-protected (DRM) tracks. `FOLDER` can be a music library, a VinylStudio export,
any folder of albums, or a USB drive with a JB7 backup. Given a drive (or its
`hardfi` folder) whose top level holds nothing but `hardfi`, apart from hidden and
system files, the scan starts in `hardfi/music`. Otherwise it scans the whole
folder.

The files it reads: `.mp3`, `.m4a`, `.m4p`, `.mp4`, `.aac`, `.flac`, `.wav`,
`.wave`, `.aiff`, `.aif`, `.wma` and `.ogg`, in any case. Hidden files and folders,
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
seconds and bitrates in bits per second; `0` means not known.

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
| `tracks[].disc`, `tracks[].number` | `0` when not known |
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

## Exit codes

| Code | Meaning |
|---|---|
| `0` | Done. A scan that found albums needing a look is still `0` |
| `1` | Something went wrong: a bad option, a folder that isn't there, ffprobe missing or not running, or a refused `--drm-list`. The reason is printed on standard error, after `Error:` |
| `130` | Stopped with Ctrl-C. `Stopped.` is printed on standard error |

---

[Back to the docs index](README.md)
