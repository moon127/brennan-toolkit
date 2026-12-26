# Check your music library

This page shows you how to have Brennan Toolkit look through your music before you
put any of it on your JB7. It tells you what formats you have, which albums need a
look first, and which tracks are copy-protected and can't go on the JB7 at all.
Checking changes nothing: it only reads your files. The one thing it can write is a
list of the copy-protected tracks, and only if you ask for one.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)).
- **Your music folder**, or a USB drive with a JB7 backup on it. Not sure? Check
  your Music app's folder:
  - **Mac (Music app)**: in Finder, choose **Go → Home**, then open **Music →
    Music → Media**. The **Music** folder inside it is the one to check. (In the
    terminal its path is `/Users/sam/Music/Music/Media.localized/Music`, with your
    name for `sam`: Finder hides the `.localized`. Dragging the folder in gets it
    right.)
  - **Windows (Apple Music app)**: in File Explorer, open **Music → Apple Music →
    Media**. The **Music** folder inside it is the one to check.
  - **Windows (iTunes)**: in File Explorer, open **Music → iTunes → iTunes
    Media**. The **Music** folder inside it is the one to check.
  - If you moved your library, the app shows where it is: **Music → Settings →
    Files** in the Music app, or **Edit → Preferences → Advanced** in iTunes.

  Only songs downloaded to your computer are in that folder. Songs that show a
  cloud icon in the app aren't, so they aren't checked.

  Brennan Toolkit also understands:
  - **VinylStudio**, or any folder where each album is called `Artist   Album`;
  - **VinylFlow**, and other recordings of records whose tracks are named or
    tagged by side, such as `A1-Here With Me.flac`: they play in side order;
  - **a JB7 backup**: choose the USB drive itself, or its `hardfi` folder;
  - **any folders of albums**: names are then taken from the tags inside the files.
- **A terminal window**, for now. Checking is done with the `brennan` command.
  - Mac: open **Terminal** (in Applications → Utilities).
  - Windows: open **Command Prompt**
    ([how](INSTALL.md#use-the-brennan-command-in-a-terminal)), and use
    `brennan.exe`, not `Brennan Toolkit.exe`, which is the app.
  - Linux: open your terminal.

## Check a folder

1. In the terminal, type `brennan scan` and a space. Don't press Return yet.

   If typing `brennan` doesn't work (you get "command not found", or "is not
   recognized" on Windows), set it up as in
   [Use the `brennan` command in a terminal](INSTALL.md#use-the-brennan-command-in-a-terminal).
2. Drag your music folder from Finder or File Explorer into the terminal window.
   Its full path appears after what you typed.
3. Press **Return** (**Enter** on Windows).

If your Mac asks whether Terminal may access files in a folder or on a removable
volume, click **Allow**.

While it works, you see how many files it has read so far. A big library takes a
few minutes, since every file is opened. To stop, hold **Control** and press **C**
(on a Mac too: Control, not Command).

## Read the report

When it's done, you get a report like this:

```
Scanned /Users/sam/Music/Music/Media.localized/Music
1,204 tracks in 99 albums by 62 artists · 14.8 GB · 3 d 2 h

Formats
  Format                 Tracks  Bitrate
  AAC                    883     256k
  Apple Lossless (ALAC)  290     700k–1100k
  MP3                    30      128k–320k
  Couldn't be read       1       -

File types
  Type  Tracks  JB7 plays it              Notes
  .m4a  1,171   no: converted when added  1 possibly copy-protected
  .m4p  3       no: can't be converted    3 copy-protected (DRM)
  .mp3  30      yes

Needs a look: 4 albums
  Abba             Gold         3 tracks copy-protected (DRM)
  Adele            21           1 track possibly copy-protected
  Dido             No Angel     track order unknown
  Various Artists  Ladykillers  only 2 tracks (fewer than 4)

Found 3 tracks copy-protected (DRM) and 1 track possibly copy-protected (unreadable). These can't be converted.
To get a list of them, add --drm-list FILE.
```

- The second line is the totals: tracks, albums, artists, the space they take, and
  how long they'd take to play (here 3 days 2 hours).
- **Formats** shows what's inside your files. The JB7 plays only MP3 and WAV, so
  anything else is converted when you add it. That's normal and needs nothing from
  you. **Couldn't be read** counts files that couldn't be opened at all.
- **Needs a look** lists albums with something to check before you add them:
  - **track order unknown**: some tracks have no track number, so Brennan Toolkit
    can't be sure what order they play in. In the Music app, select the track,
    choose **Song → Info → Details** and fill in **Track**. In iTunes, choose
    **Get Info**, then **Details**. If you add the album anyway, the tracks without
    a number play last, in file-name order.

    > Don't rename files inside your Music app's folder: the app loses track of
    > them. For other folders of music, starting each file name with its number
    > (`01 Here With Me.mp3`) works too.
  - **only N tracks**: a short album. Often it's fine (a single, or an EP).
    Sometimes it means the rest of the album is in another folder, or wasn't
    copied.
  - **copy-protected** or **possibly copy-protected**: see
    [Deal with copy-protected tracks](#deal-with-copy-protected-tracks). If you
    add the album anyway, those tracks are left out and the rest is added.
  - **unreadable**: a file that isn't copy-protected but couldn't be opened. It's
    damaged, or isn't really music. Get a fresh copy: download it again, or rip
    the CD again.
- An album that isn't listed has nothing to check. **If no album needs a look,
  there's no "Needs a look" section at all**: your music is ready to add.

To see **every** album, with the folder name each one will have on your JB7, add
`--albums`:

```
brennan scan --albums /Users/sam/Music/Music/Media.localized/Music
```

## Deal with copy-protected tracks

Some music from Apple is copy-protected (this is called **DRM**). Brennan Toolkit
can't convert those tracks, and it never tries to remove the protection.

To get a list you can open in a spreadsheet, put `--drm-list` and a file name
before the folder:

```
brennan scan --drm-list drm-tracks.csv /Users/sam/Music/Music/Media.localized/Music
```

That writes `drm-tracks.csv` in your home folder (the folder with your name; on a
Mac, open it with **Go → Home** in Finder), with the artist, album, track and file
of each one. The name must end `.csv`. Brennan Toolkit won't replace a file that's
already there, unless it's a list it wrote before: if it says the file is already
there, choose another name, such as `drm-tracks-2.csv`.

What you can do about them:

- **Music bought from the iTunes Store**: download it again. In the Music app or
  iTunes, right-click the track and choose **Remove Download** (not **Delete from
  Library**), then click the cloud icon to download it again. Music still on sale
  comes back without copy protection. Music that's no longer sold stays protected:
  rip it from the CD instead (your JB7 can rip CDs itself).
- **Apple Music subscription downloads** are always protected. To put an album on
  your JB7, buy it, or rip it from the CD.
- **"Possibly copy-protected"** means an `.m4a` file couldn't be opened at all. To
  find out which it is, select it in the Music app or iTunes and choose **Get
  Info**. If **Kind** says *Protected AAC audio file* or *Apple Music AAC audio
  file*, it's protected. If it won't play at all, the file is damaged: download
  it again from your purchases, or rip the CD again.

## If something goes wrong

- **"command not found"** (Mac, Linux) or **"is not recognized"** (Windows): the
  terminal doesn't know where `brennan` is. Set it up as in
  [Use the `brennan` command in a terminal](INSTALL.md#use-the-brennan-command-in-a-terminal).
- **"can't find ffmpeg and ffprobe"**: Brennan Toolkit uses these free programs
  to read and convert music files. If yours didn't come with them, install ffmpeg, which
  includes both:
  - Mac, with [Homebrew](https://brew.sh): `brew install ffmpeg`
  - Windows: `winget install --id Gyan.FFmpeg`, then open a new terminal window
  - Linux: your package manager, for example `sudo apt install ffmpeg`

  Then run the check again.
- **"ffprobe … won't run"**: ffprobe is there but can't start. It may be made for
  a different processor (for example Intel rather than Apple silicon), or blocked
  by antivirus software. Install ffmpeg again as above, or point to a working one
  with `--ffmpeg`.
- **"can't open …: no such file or directory"**: the path is wrong. Drag the folder
  into the terminal again rather than typing it. A path with spaces needs quotes
  (or a `\` before each space), and dragging adds them for you.
- **"Error: … operation not permitted"** or **"permission denied"** (Mac):
  Terminal isn't allowed to read that folder or drive. Open **System Settings →
  Privacy & Security → Full Disk Access**, turn on **Terminal** (if it isn't
  listed, click **+** and choose Applications → Utilities → Terminal), then quit
  Terminal, open it again and run the check again.
- **"Couldn't open …"** above the report: a folder inside the one you chose
  couldn't be read. Everything else is still checked.
- **Albums under the wrong artist**, or with "Unknown" names: Brennan Toolkit
  guessed the layout wrongly. Tell it which one it is; see **Advanced** below.
- **"No music files found."**: check you chose the folder that holds the albums,
  not one above or inside it.

## Next

Fix anything under **Needs a look** that you want to, then
[prepare a USB drive for your JB7](PREPARE-A-DRIVE.md).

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
- A USB drive whose top level holds only the `hardfi` folder (apart from hidden
  and system files) is read as a JB7 backup, from `hardfi/music`. If anything else
  is at the top of the drive, the whole drive is checked.
- An artist folder called `Various`, `Various Artists`, `VA` or `Compilations`, or
  tracks tagged as a compilation, make the album a compilation, shown as
  "Various Artists" (on a JB7, `Various   Album`).
- The play order is: disc (a track with no disc counts as disc 1), then track
  number, then file name, with "2" before "10". The track number comes from the
  tags or, failing that, from 1 to 3 digits at the start of the file name (after a
  `1-` disc number, if there is one). Tracks with no number come last on their
  disc; in a JB7 backup, those keep the order the JB7 plays them in.
- Hidden files and folders, and Windows' own system folders, are left out.

---

[Back to the docs index](README.md)
