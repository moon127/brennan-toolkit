# Add albums to your JB7

This page shows you how to put albums from your computer onto a USB drive, ready
for your JB7 to load. Brennan Toolkit copies each album into the drive's `hardfi`
folder in the layout the JB7 expects, one track at a time, so the tracks play in
the right order. Then the JB7's **Restore Music** copies them onto its own disk.

For now, Brennan Toolkit adds albums that are already **MP3**, or **WAV at CD
quality**. Albums in other formats (FLAC, Apple Lossless, AAC) are listed and left
out: converting them on the way is coming in a later version.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **A USB drive your JB7 has backed up to**, so it holds the `hardfi` and `music`
  folders the JB7 made itself. If you haven't done this yet, follow
  [Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md) first: Brennan Toolkit
  can't make those folders for you, because the JB7 ignores folders a computer
  made.
- **Brennan Toolkit** on your computer.
- **The albums you want to add**, in a folder on your computer. It can be one
  album's folder, an artist's folder, or your whole library. It's worth
  [checking your library](CHECK-YOUR-LIBRARY.md) first.
- **A terminal window**, for now: Terminal on a Mac, Command Prompt or PowerShell
  on Windows (use `brennan.exe`), or your terminal on Linux. If typing `brennan`
  doesn't work, see
  [Check your music library](CHECK-YOUR-LIBRARY.md#check-a-folder) for how to run
  it from where you unpacked it.

## 1. Plug the drive into your computer

Note where it appears:

- **Mac**: in Finder's sidebar, under Locations. Its location is `/Volumes/` and
  the name Finder shows, for example `/Volumes/JB7STICK`.
- **Windows**: in File Explorer, under This PC, as a drive letter, for example
  `E:\`.
- **Linux**: usually `/media/` followed by your user name and the drive's name.

## 2. See what would be added

Type `brennan add`, the folder of albums, then `--to`, the drive and `--dry-run`.
For example:

```
brennan add ~/Music/VinylStudio --to /Volumes/JB7STICK --dry-run
```

On Windows:

```
brennan add "C:\Users\sam\Music\VinylStudio" --to E:\ --dry-run
```

Put a name in quotes if it has spaces in it. Instead of typing a folder's path, you
can drag the folder from Finder or File Explorer into the terminal window.

Brennan Toolkit reads the albums (this takes a moment for a big library) and shows
what it would do, without writing anything:

```
Drive: /Volumes/JB7STICK (7.6 GB free)

To add: 2 album folders, 23 tracks, 612.4 MB
  Dido   No Angel  (13 tracks)
  Various   Ladykillers  (10 tracks)

Already on the drive (left as they are; see --existing):
  Garbage   Version 2.0

Not added:
  Bjork - Homogenic: has 10 FLAC tracks, which need converting
```

- **To add** lists each album folder as it will appear on the drive.
- **Already on the drive** lists albums the drive already holds. They're left as
  they are, unless you ask for them to be replaced
  ([Advanced](#replace-albums-already-on-the-drive)).
- **Not added** lists albums that can't go as they are, and why.

## 3. Add them

Run the same command without `--dry-run`:

```
brennan add ~/Music/VinylStudio --to /Volumes/JB7STICK
```

It shows the same list, then asks:

```
Write 2 album folders to /Volumes/JB7STICK? [y/N]
```

Type `y` and press Return. Each track is listed as it's copied:

```
[1/2] Dido   No Angel
  1/13  Here With Me.mp3
  2/13  Hunter.mp3
  …
Done: 2 album folders added (23 tracks, 612.4 MB) in 4 min.
```

There's a short pause between tracks, so an album of a dozen tracks takes a few
seconds longer than a plain copy.

To stop, press **Ctrl-C**. The album being copied when you stop is removed from
the drive, because a half-copied album could play out of order. Albums finished
before it stay, and if you were replacing an album, the old copy stays as it was.

## 4. Load them onto your JB7

1. Eject the drive (on a Mac, click ⏏ next to it in Finder; on Windows,
   right-click it in File Explorer and choose **Eject**).
2. Plug it into your JB7.
3. Open the main menu, choose **USB Functions**, then **Restore Music**.

The JB7's USB connection is slow, so restoring takes a while, especially for WAV
albums, which are about four times the size of MP3s.

## What success looks like

The new albums appear on your JB7 with their tracks in the right order. On the
drive, each album is a folder in `hardfi/music` named `Artist   Album`, holding the
tracks and a small file called `id` that describes the album.

## If something goes wrong

- **"has no hardfi/music folder made by the Brennan JB7"**: the drive hasn't been
  backed up to by your JB7 yet, or you gave the wrong drive. Follow
  [Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md), then try again.
- **"drive isn't FAT32"**: the JB7 can only read FAT32 drives. See
  [Check the drive is FAT32](PREPARE-A-DRIVE.md#1-check-the-drive-is-fat32).
- **"Warning: … hardfi has a date (…), so a computer may have made it"**: the
  drive's `hardfi` folder looks as if a computer made it, not the JB7, and the JB7
  may ignore everything in it. Albums are still added. Only if the JB7 then doesn't
  find them: copy anything you want to keep off the drive, delete its `hardfi`
  folder, and [let the JB7 make it again](PREPARE-A-DRIVE.md#2-let-the-jb7-make-its-folders).
- **"not enough space on the drive"**: add fewer albums at a time, or use a bigger
  drive. Albums the JB7 has already restored can be deleted from the drive
  (delete the album's folder, never `hardfi` or `music`).
- **An album is under "Not added"**: the reason says why. Albums that need
  converting can be added once conversion arrives. An album whose names have no
  plain letters (such as Japanese or Russian) needs a romanised artist, album and
  track names in its tags, because the JB7 only shows plain A to Z.
- **"track left out: copy-protected"** beside an album: the album is added without
  its copy-protected tracks, which can't be added at all
  ([why](CHECK-YOUR-LIBRARY.md#deal-with-copy-protected-tracks)). Tracks that
  couldn't be read are left out the same way.
- **A folder called `Brennan Toolkit unfinished album`** in `hardfi/music`: an add
  was cut off, for example by unplugging the drive. Delete it before Restore
  Music, or the JB7 will load it as an album. The next add removes it too.
- **"add --yes to write without being asked"**: Brennan Toolkit couldn't ask you,
  for example because it was run from a script. Add `--yes` if you're sure.
- **"is on the drive you're adding to"**: the folder you gave is on the JB7 drive
  itself. Add from the copy on your computer instead.
- **The JB7 doesn't find the albums after Restore Music**: check they're inside
  `hardfi/music`, and see the warning above.

## Advanced

### Replace albums already on the drive

By default an album that's already on the drive is left alone. `--existing`
chooses otherwise:

| `--existing` | What happens |
|---|---|
| `skip` (default) | The copy on the drive is left as it is. |
| `replace` | The album is written again, whole, and takes the old copy's place once it's complete. Use this after changing an album on your computer. The drive needs room for both copies while it's written. |
| `stop` | If any album is already on the drive, nothing is written at all. |

An album counts as already on the drive when there's a folder with the name it
would get (or that name with ` (2)` and so on after it) holding the same album:
its `id` file names the same artist and album or, without one, at least half its
tracks are there. A different album that happens to have the same folder name is
left alone, and the new one gets ` (2)` after its name.

Replacing only touches the drive: the albums on your computer are never changed.
An album is always written whole, because a single replaced track could end up in
the wrong place in the play order.

### How names are made

- Folders are named `Artist   Album`, with three spaces, and `Various   Album` for
  compilations. A disc of a multi-disc set gets ` CD1`, ` CD2` and so on.
- Tracks are named as the JB7 names its own: `Title.mp3`, or
  `Track Artist   Title.mp3` on a compilation. Play order comes from the order
  they're copied, so they don't need numbers. `--numbered` gives `01 Title.mp3`
  instead, as older tools did.
- A short title that's all capitals or all small letters, such as `intro` or
  `ABBA`, gets its track number in front (`03 intro.mp3`). Your computer would
  otherwise store it in a form the JB7 can't see
  ([why](HOW-THE-JB7-WORKS.md#names)).
- Letters with accents are written without them, and other special letters are
  spelled out: `Björk` becomes `Bjork`, `Straße` becomes `Strasse`. That's how the
  JB7's own CD database spells names. Characters with no plain equivalent, such as
  Japanese, are left out; an album or track whose name would be left with nothing
  isn't added.
- Characters a FAT32 drive can't store (`" * / : < > ? \ |`) are left out of file
  names, and `_` becomes `-`.
- If two tracks would get the same name, the second gets ` (2)`.

### The `id` file

Each album gets an `id` file made from the tags in its tracks: artist and album,
year, genre and the track titles, in the JB7's own format
([details](HOW-THE-JB7-WORKS.md#the-id-file)). An album that already has an `id`
file, such as one from a JB7 backup, keeps its own.

### Other options

| Option | What it does |
|---|---|
| `--yes`, `-y` | Don't ask before writing. |
| `--pause 0.5s` | How long to wait between tracks. `0` for no pause. |
| `--kind KIND` | How to read album names: `auto` (default), `itunes`, `vinylstudio` or `folder`, as for [checking a library](CHECK-YOUR-LIBRARY.md#choose-the-layout-yourself). |
| `--ffmpeg LOCATION` | Use another copy of ffmpeg and ffprobe. |

You can give several folders: `brennan add FOLDER1 FOLDER2 --to DRIVE`. The full
reference is in the [command-line reference](CLI.md#brennan-add-folder---to-drive).

### How the copy works

Brennan Toolkit writes each album into a new folder called
`Brennan Toolkit unfinished album`: its `id` file first, then the tracks one at a
time in play order. Each track is fully written to the drive before the next
begins. When the album is complete and checked, the folder is renamed to the
album's name, so an album only appears under its own name once it's whole. A Mac
adds a hidden `._` file beside every file it creates on the drive; Brennan Toolkit
deletes each one straight away, before the next track, so none end up between your
tracks.

---

[Back to the docs index](README.md)
