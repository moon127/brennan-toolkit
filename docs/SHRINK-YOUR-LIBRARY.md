# Make your music library take less space

This page shows you how to make the music on your computer take less space, with
the Brennan Toolkit app (the **Shrink music** button) or the `brennan shrink`
command. It's for your own collection, such as a folder of WAVs from VinylStudio,
AIFFs from VinylFlow, or a CD ripper, not for a JB7 drive. Not sure which to use? Use the app.

**You don't need this to use your JB7.** It's only for freeing up space on your
computer. The JB7 can't play FLAC, but that's fine: when you
[add albums](ADD-MUSIC.md), FLAC is converted on the way. If your music is only in
the Music app or iTunes, bought or ripped as AAC, this page probably isn't for you,
unless you want to [make a new library from an old iTunes
backup](#make-a-new-library-from-an-old-itunes-backup).

It converts your lossless tracks (WAV, AIFF, Apple Lossless and others) to
**FLAC**, which keeps every bit of the sound, usually in about 60% of the space of
WAV. Each FLAC copy is checked to hold exactly the same sound, sample for sample,
before anything else happens. If you need more space than that, it can make AAC or
MP3 copies instead, which are smaller still but lose a little of the sound, so
they're checked for their format and length instead. Every copy is also checked
for its original's tags and cover art.

Your originals are kept unless you ask for them to be deleted, and then each one
is deleted only once its copy has passed its check.

**Not sure?** Make FLAC copies and keep your originals. Delete the originals only
once you've listened to some of the copies, and have a backup.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)). For
  the command line, a terminal window
  too, as in [Check your music library](CHECK-YOUR-LIBRARY.md#before-you-start).
- **The folder you want to shrink.** It can be one album's folder, an artist's
  folder, or your whole library.
- **Something that plays FLAC**, if you'll listen to the copies on your computer.
  The Music app and iTunes can't. Before you delete any originals, check that
  whatever you listen with plays the copies.
- **A backup on another drive**, if you plan to delete the originals: for example
  Time Machine, or a copy on a USB drive. Deleted originals don't go to the Trash
  (or Recycle Bin). Shrink checks every copy, but a backup protects you from
  everything else.
- **Free space for the copies**: they're made beside the originals, so until you
  delete the originals you need about two-thirds of the folder's size again (for
  a 100 GB folder, about 60 GB). Deleting as you go needs room for only a few
  copies at a time. Brennan Toolkit checks before it starts.

**Do you play this music in the Music app or iTunes?** Then don't shrink the
app's own folder (**Music → Music → Media** on a Mac; **Music → Apple Music →
Media** or **Music → iTunes → iTunes Media** on Windows), and don't delete
originals from any folder you've added to the app, such as VinylStudio's. The app
can't play FLAC, it won't know about the copies, and tracks whose originals are
deleted will show as missing. If you want a smaller copy, for example for a
laptop, put it in another folder
([Advanced](#put-the-copies-in-another-folder)). Brennan Toolkit warns you if the
folder looks like the app's own, but doesn't stop you.

## Shrink your music with the app

Open Brennan Toolkit and click **Shrink music**. The screen has three parts:

![The Shrink music screen: the folder, what the copies become, and where they go](images/app-shrink.png)

1. **Your music**: click **Choose…** and pick the folder to shrink.
2. **Copies**: what tracks become, and which tracks are converted. Not sure?
   Leave them as they are: WAV, AIFF and Apple Lossless tracks become FLAC.
   MP3s are never converted again. **Quality** is greyed out unless you choose
   AAC or MP3 ([Advanced](#choose-what-tracks-become)).
3. **Where**: leave **Put the copies** as **Beside the originals**, and leave
   **Delete each original once its copy is checked** unticked the first time. If
   you choose another folder for the copies, the originals are always kept, so
   the delete box is greyed out: click **Put them back** to go back to **Beside
   the originals**. Leave **Advanced** (where ffmpeg is) alone.

Click **Shrink**. Brennan Toolkit reads the folder (the bar at the top counts its
files), then lists each album it will convert, how many tracks, and about how big
the copies will be. Below the list it asks whether to go ahead. Nothing has
changed yet: click **No** if you only wanted to look, or **Yes** to make the
copies. Each track is listed as its copy is made and checked, and the bar counts
the tracks. For a long run, keep your computer plugged in and stop it going to
sleep.

The list follows the newest lines. If you scroll up to read something, it stays
where you are (the bar keeps counting) until you scroll back to the bottom, where
it catches up.

When it's done:

- **Finished.** at the top: that's success, even though your music folder is now
  bigger, not smaller. Each FLAC copy sits beside its original (`01 Here With
  Me.flac` next to `01 Here With Me.wav`), and the space is freed only when you
  delete the originals.
- **Nothing to convert.** in the list: everything is converted already.
- **Finished, but some tracks couldn't be done**: the end of the list says which,
  and why. Their originals are as they were.
- **It didn't finish**: for example not enough space, or ffmpeg missing. Read the
  last lines of the list, and see [If something goes wrong](#if-something-goes-wrong).
- **Nothing was changed.** after you clicked **No**.

For a long run the window shows only the latest lines of the list, and says how
many earlier ones it isn't showing. What went wrong is listed again at the end
(the first 50 things; the saved report has them all). To keep the whole list,
click **Save report…** when it has finished (while it's working, it saves the
list so far) and choose a folder. It's saved there as a text file named
**Brennan Toolkit report** with the date and time: handy if you ask someone for
help.

Click **Done** to go back.

To stop part way, click **Stop**. Copies already made are kept, and any copy
being made is removed. If you ticked the delete box, originals already deleted
stay deleted, and no original goes without its checked copy. Shrink the folder
again later to go on: tracks already converted are skipped. Closing the window
while it's working asks you first, and stops the same way.

### Delete the originals (when you're ready)

Listen to a few of the copies first: on a Mac, select a `.flac` file in Finder
and press the **Space bar**; on Windows, double-click it. Make sure you have a
backup: deleted originals don't go to the Trash (or Recycle Bin). Then shrink the
same folder again with **Delete each original once its copy is checked** ticked.
Each FLAC is checked again, sample for sample, before its original goes. This
works for FLAC copies only: originals of AAC or MP3 copies made earlier are left
for you to delete yourself. The box unticks itself after each run, so you tick
it each time.

> **With AAC or MP3, deleting the originals throws away sound for good.** If you
> tick the box while making AAC or MP3 copies, each original is deleted as soon
> as its copy is made, and that sound is gone. Not sure? Keep your lossless
> originals, and put AAC or MP3 copies in another folder.

The app remembers the folder and your other choices for next time, except the
delete box.

## Make a new library from an old iTunes backup

If you have an old iTunes library backed up on a drive, Brennan Toolkit can make
a new, complete library from it in a folder of its own: lossless tracks become
FLAC, and everything else (AAC and MP3 tracks, cover pictures, booklets) is copied
exactly as it is, so nothing loses any sound. Your backup isn't changed.

**Before you start:** a drive with room for the new library: about the size of
the old one, or less if much of it is WAV or AIFF (FLAC takes about 60% of their
space). Brennan Toolkit checks there's room before it starts. Every file is read
twice, once to copy it and once to check it, so a big library on a USB or network
drive can take hours: keep your computer plugged in, and stop it going to sleep.

1. Open Brennan Toolkit and click **Shrink music**.
2. **Your music**: click **Choose…** and pick the backup's music folder. In an
   old iTunes folder it's usually **iTunes Music**, or **iTunes Media → Music** in
   later versions.
3. **Copies**: set **Tracks become** to **FLAC** and **Convert** to **Lossless
   ones**. Not sure? Use those: they're the defaults, but the app remembers your
   last choices, so check them.
4. **Where**: click **Choose…** next to **Put the copies** and pick an empty
   folder for the new library. A box, **Copy the rest as it is (a complete
   library)**, appears below it: tick it.
5. Click **Shrink**. Read the plan: how many tracks will be converted, how many
   tracks and other files copied as they are, and the space they take. Then click
   **Yes**.

You can click **Stop** at any time, and shrink the same folder again later to go
on: what's already in the new folder is skipped.

**What success looks like:** **Finished.** at the top, and the last lines say how
many tracks were converted and how many files copied, and list any left out. The
new folder has the same artist and album folders as the old one. Play a few albums
before you rely on it, and keep the old backup.

**What doesn't come across:**

- **Copy-protected tracks** (songs bought from the iTunes Store before 2009, whose
  names end `.m4p`, and Apple Music downloads) are listed as left out. They only
  play in Apple's apps anyway.
- **Playlists, ratings and play counts.** iTunes keeps them in its library file,
  not in the music folders, so the new folder doesn't have them.
- The **FLAC** tracks won't play in the Music app or iTunes. They will on your JB7:
  [add albums](ADD-MUSIC.md) from the new folder, and they're converted on the way.

**If something goes wrong:**

- **"its copy would have the same name as …'s"**: two files would end up with one
  name in the new folder (for example `Song.wav` and `Song.aiff` both becoming
  `Song.flac`, or two names that differ only in capitals). Only the first is
  done: rename the other in the old library, and shrink again.
- **"a different file with its name is already in …"**: the folder you chose
  already holds a file of that name. Move it away, or choose an empty folder, and
  shrink again.
- **Stopped, or the drive was unplugged**: shrink again; what's already there is
  skipped.

The details, and the command line, are under
[Advanced](#what-a-complete-copy-includes).

## Shrink your music from the command line

### 1. See what would be converted

Run a dry run first. It changes nothing. Type `brennan shrink` and a space, drag
your music folder from Finder (File Explorer on Windows) into the terminal
window, then type ` --dry-run` and press **Return** (**Enter** on Windows). It
looks like this:

```
brennan shrink /Users/sam/Music/VinylStudio --dry-run
```

On Windows, use `brennan.exe`, for example
`brennan.exe shrink "C:\Users\sam\Music\VinylStudio" --dry-run`.

You'll see something like this:

```
Shrinking /Users/sam/Music/VinylStudio: lossless tracks to FLAC, beside the originals; the originals are kept.

To convert:
  Album              Tracks  From  Now       As FLAC
  Dido   No Angel    13      WAV   612.4 MB  about 368.3 MB
  Moby   Play        18      WAV   780.1 MB  about 469.3 MB
Total: 31 tracks, 1.4 GB now, about 837.6 MB as FLAC.

Dry run: nothing was changed. Run again without --dry-run to convert them.
```

- **To convert** lists each album folder, how many tracks it has to convert, and
  about how big they'll be. The sizes are estimates until the copies are made:
  24-bit vinyl recordings usually save less than CD-quality ones. If some copies
  would be noticeably bigger than their originals (for example, AAC tracks at
  256k becoming MP3s at 320k), a **Note** under the total says how many. It's a
  **Warning** if the copies would take more room in total than the originals.
  Either way it says what to change: usually a lower `--bitrate` (it suggests
  one near your tracks' own), or `--from lossless` to convert only the lossless
  tracks.
- **Already converted** (if shown) counts tracks with a file of their copy's name
  already beside them, usually from an earlier run. They're skipped.
- **Left out** (if shown) lists tracks that can't be converted, and why, and
  leaves them as they are. For example: copy-protected tracks (one line per album, with how many,
  when there are several); damaged files that can't be read; music videos; 32-bit
  or floating-point WAVs (some recording programs make these), which FLAC can't
  hold exactly. When you make FLAC with `--from all`, your AAC tracks are
  counted here in one line: FLAC made from AAC would be bigger, and sound no
  better, so they stay as they are.

MP3s are never converted again: that would only lose more of the sound.

### 2. Make the copies

Run the same command without `--dry-run` (press the up arrow key to get it back,
then delete `--dry-run`):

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

**That's success**, even though your music folder is now bigger, not smaller: the
space is freed when you delete the originals, in step 3.

To stop, hold **Control** and press **C**. The tracks finished so far are kept,
and any copies being made are removed. Run the same command again later to go
on: tracks already converted are skipped.

### 3. Delete the originals (when you're ready)

Listen to a few of the copies first. On a Mac, select a `.flac` file in Finder and
press the **Space bar**. On Windows, double-click it to open it in Media Player.
When you're happy, and have a backup, run the command again with
`--delete-originals`:

```
brennan shrink /Users/sam/Music/VinylStudio --delete-originals
```

```
Check 31 copies already made, and delete each original once its copy is checked? Deleted originals don't go to the Trash (or Recycle Bin): make sure you have a backup. [y/N]
```

Each FLAC is checked again, sound sample for sample against its original, and
only then is the original deleted. An original whose copy fails its check is
kept, and listed.

You can also delete as you go: add `--delete-originals` the first time, and each
original is deleted as soon as its copy is made and checked.

> **With AAC or MP3, deleting the originals throws away sound for good.** An AAC
> or MP3 copy is checked for its format, length, tags and cover art, but it can't
> sound exactly the same as the original, and once the original is deleted you
> can't get that sound back. Not sure? Keep your lossless originals, and make AAC
> or MP3 copies in another folder with `--out`.

## What's left afterwards, and how to undo

- **Before you delete the originals**, undo is easy: delete the new `.flac` (or
  `.m4a` or `.mp3`) files.
- **After deleting**, a FLAC still holds exactly the same sound, so you can turn
  it back into a WAV with any converter if you need to (the file won't be
  byte-for-byte the old one, but the sound will). AAC and MP3 can't be undone:
  restore from your backup.
- Cover pictures, `.cue`, `.log` and other files stay where they are.
- **Anything that points at the old file names stops working** once the
  originals are deleted: playlists (`.m3u`), `.cue` sheets, and programs that keep
  a list of your files, such as the Music app, or VinylStudio for the albums you
  recorded in it. Check those before deleting.

## If something goes wrong

In the app, `--out` is **Put the copies**, `--delete-originals` is **Delete each
original once its copy is checked**, `--copy-the-rest` is **Copy the rest as it
is**, and "run the same command again" means
shrink the folder again. If ffmpeg is missing, download Brennan Toolkit again
and keep everything together (on Windows, extract the whole zip), or click
**Choose…** under **Advanced** and pick the folder holding `ffmpeg` and
`ffprobe`.

- **"Nothing to convert"**: your tracks are already MP3, AAC or FLAC (or whatever
  you chose), so there's nothing to shrink.
- **"couldn't convert …"**: that track's copy couldn't be made, or failed its
  check, so its original is untouched. The others carry on. The message says
  what went wrong: often the original is damaged ("Invalid data found"), or its
  cover art couldn't be copied.
- **"couldn't check …"**: with `--delete-originals`, a file with the copy's name
  was already there but isn't the same sound, or lacks the original's tags. The
  original is kept. If that file isn't one you want, move or delete it and run
  again to make a new copy.
- **"the original couldn't be deleted"**: the copy is made and checked, but the
  original is open in a player (often on Windows), or the folder is read-only.
  Close the player and run the same command with `--delete-originals` again: the
  copy is checked once more and the original deleted.
- **"a file with its name appeared meanwhile"**: another program wrote a file with
  the copy's name while it was being made. The copy was removed, and both files
  are as they were. Run again once the other program has finished.
- **"not enough space"**: free some space, use `--delete-originals` (which needs
  room for only a few copies at a time), or put the copies on another disk with
  `--out`.
- **"is on a JB7 drive"**: shrink is only for the music on your computer. To make
  albums on a JB7 drive smaller, add them again from your computer with
  `brennan add --as mp3 --existing replace` ([Add albums](ADD-MUSIC.md)).
- **"is on a network share called music"**: that's how a B2, B3, B3+ or BB1
  shares its own music over your network, and shrink leaves a player's music
  alone. A NAS's share called `music` looks the same, so it's refused too: shrink
  the music on a share of another name, or on the computer itself.
- **"its copy would take its name"**: an Apple Lossless `.m4a` converted to AAC
  would also be an `.m4a`. Use `--out` to put the copies in another folder. (With
  `--delete-originals`, the AAC copy would replace your Apple Lossless file, which
  loses sound for good.)
- **Tracks show as missing (with a "!") in the Music app**: their originals were
  deleted from a folder the app uses. Put them back from your backup.
- **Files ending `.brennan-partial`**: unfinished copies left by a crash. On
  Windows you can see them in File Explorer. They're deleted the next time you run
  shrink on that folder, or you can delete them yourself.
- **"can't find ffmpeg and ffprobe"**: see
  [Check your music library](CHECK-YOUR-LIBRARY.md#if-something-goes-wrong).

When it finishes, the command exits with `0` if everything worked and `1` if any
track failed, for scripts.

## Advanced

### Choose what tracks become

Not sure? Leave it at FLAC: nothing of the sound is lost, so you can always make
smaller copies later. In the app, this is **Tracks become**, and the quality is
**Quality**; on the command line, `--as` and `--bitrate`.

| `--as` | What you get | Size of an hour of CD-quality music |
|---|---|---|
| `flac` (default) | Lossless: exactly the same sound | about 380 MB (WAV: about 635 MB) |
| `aac` | Lossy, at 256k unless you choose otherwise. Plays in the Music app and on Apple devices | about 115 MB |
| `mp3` | Lossy, at 320k unless you choose otherwise. Plays almost anywhere, including the JB7 | about 145 MB |

`--bitrate` sets the quality of AAC or MP3 copies: `128k`, `160k`, `192k`,
`224k`, `256k` or `320k`.

What changes and what doesn't:

| | FLAC | AAC | MP3 |
|---|---|---|---|
| Sample rate | kept | kept up to 48 kHz; higher rates become 48 kHz (44.1 kHz for 88.2 and 176.4 kHz) | 44.1 kHz |
| Bit depth | kept (24-bit stays 24-bit) | not applicable | not applicable |
| Channels | kept (mono, stereo or surround) | kept | stereo: mono plays the same in both speakers; surround is mixed down |
| Tags and cover art | kept, and checked | kept, and checked | kept, and checked |

Every copy carries its original's title, artist, album artist, album, genre,
year, track and disc numbers, and cover picture (the first, if there are
several), and is checked for them: a copy that can't keep them counts as failed,
and its original is kept. Other tags, such as ReplayGain, are carried where the
format allows, but aren't checked: if they matter to you, look at a few copies
before deleting the originals. WAV markers and cue points
aren't carried. Whether gapless albums stay gapless as AAC or MP3 hasn't been
tested yet.

### Choose which tracks are converted

`--from` (in the app, **Convert**) says which tracks are converted. In the app,
**Lossless ones** is `lossless`, **AAC ones** is `aac`, and **Both** is `all`:

| `--from` | Tracks converted |
|---|---|
| `lossless` (default) | WAV, AIFF, Apple Lossless, WavPack, Monkey's Audio, WMA Lossless, and FLAC (only when making AAC or MP3) |
| `aac` | AAC, as bought from or ripped by the Music app or iTunes. Only to MP3 (the app won't start with FLAC chosen; AAC copies of AAC tracks would change nothing). Converting AAC to MP3 loses a little more of the sound, as it's lossy twice over |
| `all` | Both |

Tracks already in the format you've chosen are left as they are.

### Put the copies in another folder

`--out` (in the app, click **Choose…** next to **Put the copies**) puts the
copies in another folder, in the same artist and album folders as the originals,
and leaves the original folder exactly as it was:

```
brennan shrink /Users/sam/Music/Music/Media.localized/Music --from all --as aac --out /Users/sam/Music/Small
```

(That's the Music app's own folder on a Mac: Finder shows it as **Music → Music →
Media → Music**.)

Only the converted tracks go there, unless you also copy the rest (below). MP3s,
tracks already in the format you chose (such as AAC from the iTunes Store when you
choose AAC), cover pictures and other files aren't copied. `--out` can't be used
with `--delete-originals` (in the app, the delete box is greyed out), and can't be
inside the folder you're shrinking, or hold it.

### What a complete copy includes

This is the detail of [making a new library from an old
backup](#make-a-new-library-from-an-old-itunes-backup). On the command line, add
`--out` and `--copy-the-rest`:

```
brennan shrink "/Volumes/Backup/iTunes/iTunes Music" --out /Users/sam/Music/Library --copy-the-rest
```

With those choices, the new folder gets:

- **Lossless tracks** (WAV, AIFF, Apple Lossless and other lossless formats) as
  FLAC, each checked to hold exactly the same sound, with their tags and cover art.
- **Everything else, exactly as it is:** AAC and MP3 tracks (so they don't lose
  any more sound by being converted again), tracks that are FLAC already, lossless
  tracks FLAC can't hold exactly (such as 32-bit floating-point WAV), and the
  other files in the album's folders, disc folders included, and in folders
  inside them with no music (such as a **Scans** folder of cover pictures). Each
  copy is identical to its original, tags and cover art included: it's read back
  and compared with the original ([how](#how-copies-are-checked)), and keeps the
  original's date where the disk allows. Finder tags and other extended
  attributes aren't copied, and converted tracks are dated when they're made.

If you choose AAC or MP3 instead, the tracks you chose are converted and the rest
copied.

Not copied: copy-protected tracks and AAC or lossless tracks that couldn't be read
(both listed as left out), hidden files, and Windows' `Thumbs.db` and
`desktop.ini`. Of the folder you chose, only the albums' folders and its own loose
files are copied, not other folders in it with no music, so an iTunes folder's
library file and playlists aren't. The old library is left exactly as it was.
The folder and file names stay as they were; only a converted track's extension
changes.

Run it again later and a file already in the new folder is skipped, as it is
(not compared again), so you can stop and go on; a file there under the same name
but a different size is listed as left out instead. The plan before it starts
says how many tracks will be converted, how many tracks and other files will be
copied as they are, and how much space they take.

### How copies are checked

Each copy is made under a hidden name beside where it goes (a name starting with
`.` and ending `.brennan-partial`), so a copy cut short by a crash never looks
finished; any left by a crash are deleted when you next run shrink there. A
damaged original stops its conversion instead of being skipped over. Then the
copy is read back with ffprobe: the format it should be, the right sample rate
and channels, as long as the original, and the original's title, artist, album
artist, album, genre, year, track and disc numbers, and cover art. A FLAC copy is
also decoded and compared with its original, sample for sample: both are decoded
to 24-bit and compared by checksum, which is exact, because only tracks of 24 bits
or fewer are made into FLAC. Only a copy that passes gets its real name, and only
then can its original be deleted. On drives that aren't the Mac's own format, the
`._` file macOS keeps beside a deleted original is deleted with it.

A file copied as it is (with `--copy-the-rest`) is checked differently: it's read
back and compared with its original by SHA-256 checksum, and must be the same
size. The original is read only once. The copy is written to the disk before it
gets its real name, but its read-back can come from the computer's memory rather
than the disk, so the check catches copying errors, not a failing disk.

When you run again with `--delete-originals`, existing FLAC copies are checked
the same way before their originals go. Existing AAC or MP3 copies aren't: an
MP3 next to a WAV might be one you made yourself, at any quality, so those
originals are left for you to delete.

All the options are in the [command-line reference](CLI.md#brennan-shrink-folder).

---

[Back to the docs index](README.md)
