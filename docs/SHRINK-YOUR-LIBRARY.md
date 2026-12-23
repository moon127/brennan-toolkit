# Make your music library take less space

This page shows you how to make the music on your computer take less space, with
`brennan shrink`. It's for your own collection, such as a folder of WAVs from
VinylStudio or a CD ripper, not for a JB7 drive.

It converts your lossless tracks (WAV, AIFF, Apple Lossless and others) to
**FLAC**, which keeps every bit of the sound in about 60% of the space of WAV.
Each FLAC copy is checked to hold exactly the same sound, sample for sample,
before anything else happens. If you need more space than that, it can make AAC or
MP3 copies instead, which are smaller still but lose a little of the sound, so
they're checked for their format and length instead. Every copy is also checked
for its original's tags and cover art.

Your originals are kept unless you ask for them to be deleted, and then each one
is deleted only once its copy has passed its check.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer, and a terminal window, as in
  [Check your music library](CHECK-YOUR-LIBRARY.md#before-you-start).
- **The folder you want to shrink.** It can be one album's folder, an artist's
  folder, or your whole library.
- **A backup of that folder**, if you plan to delete the originals. Shrink checks
  every copy, but a backup protects you from everything else.
- **Free space for the copies**: they're made beside the originals, so you need
  room for them first. Brennan Toolkit checks before it starts.

**Is your music in the Music app or iTunes?** Then don't shrink the app's own
folder in place: the app won't know about the copies, it can't play FLAC, and
tracks whose originals are deleted will show as missing. Make a separate, smaller
copy with `--out` instead ([Advanced](#put-the-copies-in-another-folder)).
Brennan Toolkit warns you if the folder looks like the app's own (a `Media`
folder in a `Music` folder, or `iTunes Media`), but doesn't stop you.

## 1. See what would be converted

Run a dry run first. It changes nothing:

```
brennan shrink /Users/sam/Music/VinylStudio --dry-run
```

On Windows, use `brennan.exe` and a Windows folder, for example
`brennan.exe shrink "C:\Users\sam\Music\VinylStudio" --dry-run`.

You'll see something like this:

```
Shrinking /Users/sam/Music/VinylStudio: lossless tracks to FLAC, beside the originals; the originals are kept.

To convert:
  Album              Tracks  From  Now       As FLAC
  Dido   No Angel    13      WAV   612.4 MB  about 367.4 MB
  Moby   Play        18      WAV   780.1 MB  about 468.1 MB
Total: 31 tracks, 1.4 GB now, about 835.5 MB as FLAC.

Dry run: nothing was changed. Run again without --dry-run to convert them.
```

- **To convert** lists each album folder, how many tracks it has to convert, and
  about how big they'll be. The sizes are estimates until the copies are made.
- **Already converted** (if shown) counts tracks with a file of their copy's name
  already beside them, usually from an earlier run. They're skipped.
- **Left out** (if shown) lists tracks that can't be converted, and why, and
  leaves them as they are. For example: copy-protected tracks; damaged files that
  can't be read; music videos; 32-bit or floating-point WAVs, which FLAC can't
  hold exactly.

MP3s are never converted again: that would only lose more of the sound.

## 2. Make the copies

Run the same command without `--dry-run`:

```
brennan shrink /Users/sam/Music/VinylStudio
```

It shows the same list, then asks:

```
Convert 31 tracks? The originals are kept. [y/N]
```

Type `y` and press **Return** (**Enter** on Windows). Each track is listed as its
copy is made and checked:

```
  converted 1/31  Dido   No Angel/02 Hunter.wav
  converted 2/31  Dido   No Angel/01 Here With Me.wav
  …
Done: 31 tracks converted (1.4 GB → 840.2 MB) in 2 min.
The originals are kept. Once you're happy with the copies, run the same command with
--delete-originals to delete each original whose FLAC is there (each is checked first).
```

Several tracks are converted at once, so they finish in any order. Each copy sits
beside its original, with the same name and a new extension: `01 Here With
Me.flac` next to `01 Here With Me.wav`.

To stop, hold **Control** and press **C**. The tracks finished so far are kept,
and any copies being made are removed. Run the same command again later to go
on: tracks already converted are skipped.

## 3. Delete the originals (when you're ready)

Listen to a few of the copies first. When you're happy, run the command again
with `--delete-originals`:

```
brennan shrink /Users/sam/Music/VinylStudio --delete-originals
```

```
Convert 0 tracks, check 31 copies already made, and delete each original once its copy is checked? [y/N]
```

Each FLAC is checked again, sound sample for sample against its original, and
only then is the original deleted. An original whose copy fails its check is
kept, and listed.

You can also delete as you go: add `--delete-originals` the first time, and each
original is deleted as soon as its copy is made and checked.

## If something goes wrong

- **"couldn't convert …"**: that track's copy couldn't be made, or failed its
  check, so its original is untouched. The others carry on. The message says
  what went wrong: often the original is damaged ("Invalid data found"), or its
  cover art couldn't be copied.
- **"couldn't check …"**: with `--delete-originals`, a file with the copy's name
  was already there but isn't the same sound, or lacks the original's tags. The
  original is kept. If that file isn't one you want, move or delete it and run
  again to make a new copy.
- **"not enough space"**: free some space, use `--delete-originals` (which needs
  room for only a few copies at a time), or put the copies on another disk with
  `--out`.
- **"is on a JB7 drive"**: shrink is only for the music on your computer. To make
  albums on a JB7 drive smaller, add them again from your computer with
  `brennan add --as mp3 --existing replace` ([Add albums](ADD-MUSIC.md)).
- **"its copy would take its name"**: an Apple Lossless `.m4a` converted to AAC
  would also be an `.m4a`. Use `--out`, or `--delete-originals` to have the copy
  replace the original once it's checked.
- **"can't find ffmpeg and ffprobe"**: see
  [Check your music library](CHECK-YOUR-LIBRARY.md#if-something-goes-wrong).

## Advanced

### Choose what tracks become

Not sure? Leave it at FLAC: nothing of the sound is lost, so you can always make
smaller copies later.

| `--as` | What you get | Size of an hour of CD-quality music |
|---|---|---|
| `flac` (default) | Lossless: exactly the same sound. Keeps the sample rate and bit depth (24-bit, 96 kHz stays so) | about 380 MB (WAV: about 635 MB) |
| `aac` | Lossy, at 256k unless you choose otherwise. Plays in the Music app and on Apple devices | about 115 MB |
| `mp3` | Lossy, 44.1 kHz stereo, at 320k unless you choose otherwise. Plays almost anywhere, including the JB7 | about 145 MB |

`--bitrate` sets the quality of AAC or MP3 copies: `128k`, `160k`, `192k`,
`224k`, `256k` or `320k`. Every copy keeps the tags and cover art of its original;
a copy that can't is counted as failed, and its original kept.
An AAC copy of a recording above 48 kHz is brought down to 48 kHz, or to 44.1 kHz
for 88.2 kHz and 176.4 kHz recordings.

### Choose which tracks are converted

`--from` says which tracks are converted:

| `--from` | Tracks converted |
|---|---|
| `lossless` (default) | WAV, AIFF, Apple Lossless, FLAC (not to FLAC), WavPack, Monkey's Audio, WMA Lossless |
| `aac` | AAC, as bought from or ripped by the Music app or iTunes. Not to FLAC, which would be bigger and sound no better |
| `all` | Both |

Tracks already in the format you've chosen are left as they are.

### Put the copies in another folder

`--out` puts the copies in another folder, in the same artist and album folders
as the originals, and leaves the original folder exactly as it was:

```
brennan shrink /Users/sam/Music/Music/Media/Music --from all --as aac --out /Users/sam/Music/Small
```

Only the converted tracks go there: MP3s, cover pictures and other files aren't
copied. `--out` can't be used with `--delete-originals`, and can't be inside the
folder you're shrinking.

### How copies are checked

Each copy is made under a hidden name beside where it goes (a name starting with
`.` and ending `.brennan-partial`), so a copy cut short by a crash never looks
finished; any left by a crash are deleted when you next run shrink there. A
damaged original stops its conversion instead of being skipped over. Then the
copy is read back with ffprobe: the format it should be, the right sample rate
and channels, as long as the original, and the original's title, artist, album
artist, album, genre, year, track and disc numbers, and cover art. A FLAC copy is
also decoded and compared with its original, sample for sample. Only a copy that
passes gets its real name, and only then can its original be deleted. On drives
that aren't the Mac's own format, the `._` file macOS keeps beside a deleted
original is deleted with it.

When you run again with `--delete-originals`, existing FLAC copies are checked
the same way before their originals go. Existing AAC or MP3 copies aren't: an
MP3 next to a WAV might be one you made yourself, at any quality, so those
originals are left for you to delete.

All the options are in the [command-line reference](CLI.md#brennan-shrink-folder).

---

[Back to the documentation index](README.md)
