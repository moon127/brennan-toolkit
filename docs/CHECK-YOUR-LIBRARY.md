# Check your music library

This page shows you how to have Brennan Toolkit look through your music before you
put any of it on your JB7. It tells you what formats you have, which albums need a
look first, and which tracks are copy-protected and can't go on the JB7 at all.
Checking changes nothing: it only reads your files.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer.
- **Your music folder**, or a USB drive with a JB7 backup on it. Brennan Toolkit
  understands these layouts:
  - **Apple Music or iTunes**: `Artist/Album/tracks`. To find the folder, open the
    Music app (Mac) and choose **Music → Settings → Files**, or open iTunes
    (Windows) and choose **Edit → Preferences → Advanced**. The folder shown there
    holds a **Music** folder: that's the one to check.
  - **VinylStudio**, or any folder where each album is called `Artist   Album`.
  - **A JB7 backup**: choose the USB drive itself. Brennan Toolkit finds the
    `hardfi` folder on it.
  - **Any folders of albums**: names are then taken from the tags inside the files.
- **A terminal window**, for now. Checking is done with the `brennan` command.
  - Mac: open **Terminal** (in Applications → Utilities).
  - Windows: open **Command Prompt** or **PowerShell**, and use `brennan.exe`,
    not `Brennan Toolkit.exe`, which is the app.
  - Linux: open your terminal.

## Check a folder

1. In the terminal, type `brennan scan` and a space. Don't press Return yet.
2. Drag your music folder from Finder or File Explorer into the terminal window.
   Its full path appears after what you typed.
3. Press **Return**.

While it works, you see how many files it has read so far. A big library takes a
few minutes, since every file is opened. To stop, press **Ctrl-C**.

## What you see

When it's done, you get a report like this:

```
Scanned /Users/sam/Music/Music/Media/Music
1,204 tracks in 98 albums by 61 artists · 9.3 GB · 3 d 2 h

Formats
  Format                 Tracks  Bitrate
  AAC                    880     256k
  Apple Lossless (ALAC)  290     700k–1100k
  MP3                    30      128k–320k
  Couldn't be read       4       -

File types
  Type  Tracks  JB7 plays it              Notes
  .m4a  1,171   no: converted when added  1 possibly copy-protected
  .m4p  3       no: can't be converted    3 copy-protected (DRM)
  .mp3  30      yes

Needs a look: 3 albums
  Abba             Gold         3 tracks copy-protected (DRM)
  Dido             No Angel     track order unknown
  Various Artists  Ladykillers  only 2 tracks (fewer than 4)

Found 3 tracks copy-protected (DRM) and 1 track possibly copy-protected (unreadable). These can't be converted.
To get a list of them, add --drm-list FILE.
```

- **Formats** shows what's inside your files. The JB7 plays only MP3 and WAV, so
  anything else is converted when you add it. That's normal and needs nothing from
  you.
- **Needs a look** lists albums with something to check before you add them:
  - **track order unknown**: some tracks have no track number, in their tags or
    their file name, so Brennan Toolkit can't be sure what order they play in. Add
    track numbers in the Music app, iTunes or a tag editor, or start the file names
    with the number (`01 Here With Me.mp3`).
  - **only N tracks**: a short album. Often it's fine (a single, an EP). Sometimes
    it means the rest of the album is in another folder, or wasn't copied.
  - **copy-protected**, **possibly copy-protected** or **unreadable**: see the
    next section.
- An album that isn't listed has nothing to check.

To see **every** album, with the folder name each one will have on your JB7, add
`--albums`:

```
brennan scan --albums /Users/sam/Music/Music/Media/Music
```

## Copy-protected tracks

Some music from Apple is copy-protected (this is called **DRM**). Brennan Toolkit
can't convert those tracks, and it never tries to remove the protection. The report
says how many you have. To get a list you can open in a spreadsheet:

```
brennan scan --drm-list drm-tracks.csv /Users/sam/Music/Music/Media/Music
```

That writes `drm-tracks.csv` in the folder your terminal is in, with the artist,
album, track and file of each one. The name must end `.csv`. Brennan Toolkit won't
replace a file that's already there, unless it's a list it wrote before.

What you can do about them:

- **Music bought from the iTunes Store**: download it again from your purchase
  history (in the Music app or iTunes, **Account → Purchased**). Music still on
  sale in the store downloads without copy protection.
- **Apple Music subscription downloads** are always protected. To put an album on
  your JB7, buy it, or rip it from CD.
- **"Possibly copy-protected"** means an `.m4a` file couldn't be opened at
  all. Try playing it in the Music app or iTunes. If it plays, it's protected; if
  it doesn't, the file is damaged, and you'll need a fresh copy.

## If something goes wrong

- **"can't find ffmpeg and ffprobe"**: Brennan Toolkit uses these free programs
  to read music files. If yours didn't come with them, install ffmpeg, which
  includes both:
  - Mac, with [Homebrew](https://brew.sh): `brew install ffmpeg`
  - Windows: `winget install --id Gyan.FFmpeg`, then open a new terminal window
  - Linux: your package manager, for example `sudo apt install ffmpeg`

  Then run the check again.
- **"ffprobe … won't run"**: ffprobe is there but can't start. It may be for a
  different kind of computer, or blocked by antivirus software. Install ffmpeg
  again as above, or point to a working one with `--ffmpeg`.
- **"can't open …: no such file or directory"**: the path is wrong. Drag the folder
  into the terminal again rather than typing it. A path with spaces must be in
  quotes, which dragging does for you.
- **"Couldn't open …"** above the report: a folder Brennan Toolkit isn't allowed to
  read. The rest is still checked. On a Mac, if it's your whole Music folder, allow
  Terminal in **System Settings → Privacy & Security → Files and Folders** (or
  **Full Disk Access**).
- **Albums under the wrong artist**, or with "Unknown" names: Brennan Toolkit
  guessed the layout wrongly. Tell it which one it is; see **Advanced** below.
- **"No music files found."**: check you chose the folder that holds the albums,
  not one above or inside it.

## Advanced

### Choose the layout yourself

Brennan Toolkit works out each folder's layout by itself. If it gets one wrong, say
which layout you have with `--kind`:

| `--kind` | Use it for | Names come from |
|---|---|---|
| `auto` | Not sure (the default) | Worked out per folder |
| `itunes` | `Artist/Album/tracks` | The folder names |
| `vinylstudio` | `Artist   Album/tracks`, as VinylStudio and the JB7 name them | The folder names |
| `folder` | Anything else | The tags in the files, then the folder names |

For example: `brennan scan --kind folder ~/Downloads/Bandcamp`.

### Other options

- `--min-tracks N`: call an album short below N tracks (4 unless you say).
- `--json`: everything the check found, as JSON, for your own scripts.
- `--ffmpeg LOCATION`: use a particular ffmpeg: the folder holding `ffmpeg` and
  `ffprobe`, or the `ffmpeg` program itself.

Every option, the JSON format and the exit codes are in the
[command-line reference](CLI.md).

### How it decides

- Every folder holding music files is an album. Folders called `CD1`, `CD2`,
  `Disc 1` and so on are discs of the album in the folder above.
- An artist folder called `Various`, `Various Artists`, `VA` or `Compilations`, or
  tracks tagged as a compilation, make the album a compilation, shown as
  "Various Artists" (on a JB7, `Various   Album`).
- The play order is: disc, then track number (from the tags, or the start of the
  file name), then file name. Tracks with no number come last. In a JB7 backup, the
  tracks keep the JB7's own order.
- Hidden files and folders, and Windows' own system folders, are left out.

---

[Back to the docs index](README.md)
