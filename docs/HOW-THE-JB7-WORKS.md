# How the JB7 stores music

This page explains what the Brennan JB7 expects to find on a USB drive: the
folders, the names, the files and the formats. You don't need to know any of this
to use Brennan Toolkit, which takes care of it for you. It's here if you're curious,
or if something goes wrong and you want to understand why.

## The short version

- The JB7 plays only **WAV** and **MP3** files.
- The drive must be formatted **FAT32**.
- Music lives in `hardfi/music/`, one folder per album, named
  `Artist   Album` with **three spaces** between the artist and the album.
- The `hardfi` and `music` folders **must be made by the JB7 itself**. Folders
  with the same names made on a Mac, Windows or Linux computer are ignored.
- Tracks play in the order they were **copied into the album folder**, not in
  alphabetical order. They need to be copied one at a time, in order.

## What's on a drive the JB7 has backed up to

```
USB drive (FAT32)
└── hardfi/
    ├── playlists/
    └── music/
        └── Various   Ladykillers - 23 Tracks To Die For/
            ├── id
            ├── Garbage   Stupid Girl.wav
            ├── Sleeper   What Do I Do Now.wav
            └── …
```

- **`hardfi/`** is the JB7's own folder. Everything it reads or writes is in here.
- **`music/`** holds one folder per album.
- **Album folders** are named `Artist   Album`. For compilations the JB7 uses
  `Various` as the artist.
- **Track files** are named after the track. On a compilation, the JB7 names them
  `Track Artist   Title.wav`, again with three spaces.
- **`id`** is a small text file listing the album's details (see below).
- **`playlists/`** holds playlists.

You may also find a large file called `MYDB` at the top of the drive. That's
Brennan's CD database (see the [glossary](GLOSSARY.md)), not part of your music.

## Why you can't just drag and drop

### The `hardfi` and `music` folders must come from the JB7

If you make a `hardfi` folder on your computer and copy music into it, the JB7
won't see any of it. The easy fix is to let the JB7 create the folders: plug the
drive into the JB7 and back up a few tracks to it. Then you can add albums inside
the `hardfi/music` folder it made.

### Play order comes from copy order

The JB7 plays an album's tracks in the order their files were created in the
album folder. If you drag a whole album at once, your computer may copy several
files at the same time, in any order, and the album plays shuffled. Copying one
file at a time, first track first, keeps the order right. This is what JB7
Toolkit does.

For the same reason, if you replace one track in an album that's already on the
drive, it may end up playing out of place. Brennan Toolkit rewrites the whole album
instead.

### Hidden files from your computer

Macs add hidden files (whose names start with `._`) and folders such as
`.Spotlight-V100` to any drive they touch. These can take up the "slots" in an
album folder that set the play order, so Brennan Toolkit avoids creating them and
removes any it finds.

## Formats

| Format | Plays on the JB7? | Notes |
|---|---|---|
| WAV | Yes | CD quality: 16-bit, 44.1 kHz, stereo. Large: about 10 MB a minute. |
| MP3 | Yes | About 2.4 MB a minute at 320k. Not sure which bitrate? Use 320k. |
| FLAC | No | Keep these as your master copies; Brennan Toolkit converts them on the way. |
| AAC / ALAC (`.m4a`) | No | Converted on the way. |
| Protected iTunes files (`.m4p`) | No | Can't be converted. See your iTunes purchase history for DRM-free downloads. |

## The `id` file

Each album folder can hold a text file called `id`, describing the album:

```
Various / Ladykillers - 23 Tracks To Die For
(year: may be empty)
(genre: may be empty)
Garbage / Stupid Girl
Sleeper / What Do I Do Now?
…
```

- Line 1: `Artist / Album`, or `Various / Album` for a compilation.
- Line 2: the year. Line 3: the genre. Either may be empty.
- Then one line per track: the title, or `Track Artist / Title` on a compilation.

The JB7 doesn't need an `id` file to play an album.

## Advanced

### Why the JB7 ignores computer-made `hardfi` folders

FAT32 stores every name as an old-style 8.3 short name in capitals. Names that
don't fit also get a separate long-name entry. A short, all-lowercase name like
`hardfi` fits, so Windows, macOS and Linux store it as `HARDFI` with a
"lowercase" flag and no long-name entry.

The JB7 always writes a long-name entry, even for `hardfi`, and it looks names up
through those entries only. A computer-made `hardfi` has none, so the JB7 can't find
it. Album folders and track names are long enough to always get a long-name entry,
which is why they work wherever they were made.

| Name | As the JB7 writes it | As a computer writes it |
|---|---|---|
| `hardfi` | long name `hardfi`, short name `HARDFGHJ` | short name `HARDFI` + lowercase flag, no long name |
| `music` | long name `music`, short name `MUSICHAY` | short name `MUSIC` + lowercase flag, no long name |
| `Artist   Album` | long name + short name | long name + short name |

### `id` file bytes

The JB7 ends every line of an `id` file, including the last, with the bytes
`0D 0D 0A` (carriage return, carriage return, line feed). Brennan Toolkit writes the
same.

### WAV header

WAV files written for the JB7 use a plain 44-byte header (`RIFF`, `fmt `, `data`),
PCM, 16-bit, 44,100 Hz, 2 channels, with no extra chunks.

---

[Back to the docs index](README.md)
