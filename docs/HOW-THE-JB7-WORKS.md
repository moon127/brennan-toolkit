# How the JB7 stores music

This page explains what the Brennan JB7 expects to find on a USB drive: the
folders, the names, the files and the formats. You don't need any of this to use
Brennan Toolkit, which takes care of it for you. It's here if you're curious, or if
something goes wrong and you want to understand why. Words you don't know are in
the [glossary](GLOSSARY.md).

## How music gets onto a JB7

The JB7 keeps its music on its own internal disk. A USB drive is how music moves
on and off it: the JB7 **backs up** music to a USB drive, and **restores** music
from one. Brennan Toolkit prepares a USB drive with your albums laid out exactly
as the JB7 expects, ready for the JB7 to restore from.

## The short version

- The JB7 plays only **WAV** and **MP3** files. Not sure which? Use **MP3 320k**: it
  sounds excellent and takes about a quarter of the space of WAV.
- The USB drive must be formatted **FAT32** (not exFAT or NTFS), and at most
  2 TB. See [Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md).
- Music lives in `hardfi/music/`, one folder per album, named
  `Artist   Album` with **three spaces** between the artist and the album.
- The `hardfi` and `music` folders **must be made by the JB7 itself**. On a Mac or
  Windows computer, folders with those names made by hand are ignored.
- As far as we can tell, tracks play in the order they were **added to the album
  folder**, not in alphabetical order. They need to be copied one at a time, in
  order.

## What's on a drive the JB7 has backed up to

```
USB drive (FAT32)
├── MYDB            (only if you've put Brennan's CD database on the drive)
└── hardfi/
    ├── playlists/
    └── music/
        └── Various   Ladykillers - 23 Tracks To Die For/
            ├── id
            ├── Garbage   Stupid Girl.wav
            ├── Sleeper   What Do I Do Now.wav
            └── …
```

- **`hardfi/`** is the JB7's own folder. Everything it backs up goes in here.
- **`music/`** holds one folder per album.
- **Album folders** are named `Artist   Album`. For compilations the JB7 uses
  `Various` as the artist.
- **Track files** are named after the track. On a compilation, the JB7 names them
  `Track Artist   Title.wav`, again with three spaces.
- **`id`** is a small text file listing the album's details (see below).
- **`playlists/`** holds playlists.
- **`MYDB`**, if present, is Brennan's CD database (see the [glossary](GLOSSARY.md)).
  It isn't part of your music.

## Why you can't just drag and drop

### The `hardfi` and `music` folders must come from the JB7

If you make a `hardfi` folder on a Mac or Windows computer and copy music into it,
the JB7 won't see any of it. The easy fix is to let the JB7 create the folders: see
[Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md). After that, albums can be
added inside the `hardfi/music` folder it made.

### Play order comes from the order files are added

As far as we can tell, the JB7 plays an album's tracks in the order their files
were added to the album folder, not by their names or dates. If you drag a whole
album at once, your computer may copy several files at the same time, in any
order, and the album can play shuffled. Copying one file at a time, first track
first, keeps the order right. This is what Brennan Toolkit does.

For the same reason, if you replace one track in an album that's already on the
drive, it may end up playing out of place. Brennan Toolkit rewrites the whole
album instead.

[Add albums to your JB7](ADD-MUSIC.md) shows how. Without Brennan Toolkit, you can
do it by hand: copy an album's tracks into its folder one at a time, first track
first, waiting for each copy to finish.

### Hidden files from your computer

A Mac adds a hidden file whose name starts with `._` beside every file and folder
it creates on the drive. It also adds hidden folders such as `.Spotlight-V100` and
`.fseventsd` at the top of any drive it touches. The `._` files sit between your
tracks in the album folder and can upset the play order, so Brennan Toolkit deletes
each one as soon as the Mac makes it, before copying the next track.

After adding albums, and when you run `brennan eject`, it also clears off the
other hidden files computers leave: `.DS_Store` from a Mac, `Thumbs.db` from
Windows, and the Mac's hidden folders at the drive's top. The JB7 doesn't need
any of them. It only ever removes these hidden files, never your music.

## Names

- Some characters can't be used in file names on a FAT32 drive (`" * / : < > ? \ |`).
  They're dropped from file names, so `What Do I Do Now?` becomes the file
  `What Do I Do Now.wav`, but they're kept in the `id` file, when there is one
  (albums added from Linux).
- The JB7 doesn't accept `_` in names, so Brennan Toolkit replaces it with `-`.
- The JB7's own CD database uses plain letters only (`Bjork`, `Motorhead`), so
  Brennan Toolkit writes names the same way: accents are left off, and letters
  like `ß` are spelled out (`ss`). Symbols are spelled too: `×` becomes `x`, and
  `÷` becomes `-` (`Divide` when it's the whole name).
- The JB7 only finds a file by its long name. A computer doesn't store a long name
  for a short name that's all capitals or all small letters, such as `intro.mp3`
  ([why](#why-the-jb7-ignores-computer-made-hardfi-folders)). Brennan Toolkit puts
  the track number in front of such names (`03 intro.mp3`), which makes them long.

## Formats

Not sure? Use **MP3 320k**. Choose **Best sound** only if you have plenty of space
and want lossless music kept at CD quality.

| Format | Plays on the JB7? | Notes |
|---|---|---|
| MP3 | Yes | About 2.4 MB a minute at 320k. |
| WAV | Yes | CD quality: 16-bit, 44.1 kHz, stereo. About 10 MB a minute. Brennan Toolkit converts any other WAV (such as 24-bit, 96 kHz or mono) when it adds it: to MP3 (320k unless you choose otherwise), or to CD-quality WAV if you choose **Best sound**. |
| FLAC | No | Keep FLAC as your master copies on your computer. Brennan Toolkit converts it to MP3 (320k unless you choose otherwise), or to CD-quality WAV if you choose **Best sound**, when it copies to the drive. |
| ALAC (Apple Lossless, `.m4a`) | No | Brennan Toolkit converts it to MP3 (320k unless you choose otherwise), or to CD-quality WAV if you choose **Best sound**, when it copies to the drive. |
| AAC (`.m4a`) | No | Brennan Toolkit converts it to MP3 (320k unless you choose otherwise) when it copies to the drive. AAC has already lost some detail, so WAV would sound no better. |
| Other lossless formats (AIFF, APE, WavPack, WMA Lossless) | No | As ALAC: MP3, or CD-quality WAV with **Best sound**. |
| Other lossy formats (Ogg Vorbis, Opus, WMA) | No | As AAC: MP3. |
| Protected iTunes files (`.m4p`) | No | Can't be converted. If you bought them from Apple, you may be able to download them again without protection from your purchase history in the Music app or iTunes. |

## The `id` file

Each album folder can hold a text file called `id`, describing the album. Here's
the one the JB7 wrote for the compilation above, where the year and genre lines
are empty:

```
Various / Ladykillers - 23 Tracks To Die For


Garbage / Stupid Girl
Sleeper / What Do I Do Now?
…
```

- Line 1: `Artist / Album`, or `Various / Album` for a compilation.
- Line 2: the year. Line 3: the genre. Either may be empty. The JB7 keeps them
  but doesn't show them or search by them.
- Then one line per track: the title, or `Track Artist / Title` on a compilation.

The JB7's own `id` files list every track on the CD, even tracks that aren't on
the drive. The JB7 doesn't need an `id` file to play an album: without one, it
takes the names from the tracks' tags and the folder and file names. Brennan
Toolkit writes `id` files only when adding from Linux (where the JB7 should be
able to read them; not yet tried), as the JB7 can't read one written from a Mac or
Windows PC
([why](#why-the-jb7-cant-read-an-id-file-made-on-a-mac-or-pc)).

## Advanced

### Why the JB7 ignores computer-made `hardfi` folders

FAT32 stores every name as an old-style 8.3 short name (up to 8 characters plus a
3-character extension, in capitals). Names that aren't valid 8.3 names also get a
separate long-name entry. A short, all-lowercase name like `hardfi` can be stored
without one: Windows and macOS store it as `HARDFI` with a "lowercase" flag and no
long-name entry.

The JB7 always writes a long-name entry, even for `hardfi`, and it looks names up
through those entries only (a JB7 test confirmed it for the `id` file, below). A
`hardfi` made on a Mac or Windows computer has none, so the JB7 can't find it.

Album folder and track names contain spaces, capitals or more than 8 characters,
so every operating system writes a long-name entry for them. That's why they work
wherever they were made. A short name that fits the 8.3 form and is all one case,
such as `id`, `intro.mp3`, `ABBA.mp3` or `1979.mp3`, doesn't get one, so the JB7
can't see a track named like that. Brennan Toolkit puts the track number in front
(`03 intro.mp3`), which makes the name long.

### Why the JB7 can't read an `id` file made on a Mac or PC

The JB7 looks for a file called exactly `id`, so Brennan Toolkit can't lengthen
its name the way it does for tracks. A Mac or Windows PC stores `id` with no
long-name entry, and a JB7 test confirmed the result: an `id` file written from a
Mac isn't read as the album's details, but shows as an extra track 1 called "WAV",
which the JB7 can't play, so the album's first song becomes track 2. So Brennan
Toolkit writes no `id` file from a Mac or Windows PC.

Linux is different: by default it writes a long-name entry for any name that isn't
all capitals, so a `hardfi` made on Linux may be accepted. This hasn't been tested
yet. Brennan Toolkit goes by the operating system, not by how the drive is
mounted, except that on Linux it checks for the two mounts that store `id`
without a long name, as macOS does: the `msdos` driver, and `vfat` with
`shortname=winnt`. From those, it writes no `id` file either.

| Name | As the JB7 writes it | As a Mac writes it |
|---|---|---|
| `hardfi` | long name `hardfi`, short name `HARDFGHJ` | short name `HARDFI` + lowercase flag, no long name |
| `music` | long name `music`, short name `MUSICHAY` | short name `MUSIC` + lowercase flag, no long name |
| `Artist   Album` | long name + short name | long name + short name |

### `id` file bytes

The JB7 ends every line of an `id` file, including the last, with the bytes
`0D 0D 0A` (carriage return, carriage return, line feed). Brennan Toolkit writes the
same.

### WAV header

The JB7's own WAV files use a plain 44-byte header (`RIFF`, `fmt `, `data`): PCM,
16-bit, 44,100 Hz, 2 channels, with no extra chunks. Brennan Toolkit copies
CD-quality WAVs you already have as they are when they're like that. One with
anything more (tags, a `LIST` chunk, an extended header) is rewritten in the same
plain form, with the same audio, bit for bit.

---

[Back to the docs index](README.md)
