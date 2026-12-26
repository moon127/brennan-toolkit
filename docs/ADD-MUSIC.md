# Add albums to your JB7

This page shows you how to put albums from your computer onto a USB drive, ready
for your JB7 to load. Brennan Toolkit copies each album into the drive's `hardfi`
folder in the layout the JB7 expects, one track at a time, so the tracks play in
the right order. Then the JB7's **Restore Music** copies them onto its own disk.
You can do it in the Brennan Toolkit app, or with the `brennan add` command.

Adding only reads the music on your computer: it never changes, moves or deletes
it. Everything it writes goes onto the USB drive.

The JB7 plays only **MP3** and **WAV at CD quality** (16-bit, 44.1 kHz, stereo).
Brennan Toolkit handles the rest for you:

- MP3s and CD-quality WAVs are copied as they are. (A CD-quality WAV with tags in
  it is rewritten without them, with the sound unchanged.)
- Everything else is **converted** to MP3, at the best quality (320k). That
  includes most music from the Music app or iTunes (`.m4a` files), FLAC, and any
  WAV that isn't exactly CD quality (such as 24-bit, 96 kHz or mono). Not sure?
  That's the right choice for most people. To keep FLAC and other
  [lossless](GLOSSARY.md) music at full [CD quality](GLOSSARY.md) instead, choose
  **Best sound** ([more](#choose-what-tracks-become)).
- Copy-protected tracks can't be converted, so they're left out
  ([why](CHECK-YOUR-LIBRARY.md#deal-with-copy-protected-tracks)).

Converting makes a new copy for the USB drive. Your own files stay exactly as
they were.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **A USB drive your JB7 has backed up to**, so it holds the `hardfi` and `music`
  folders the JB7 made itself. If you haven't done this yet, follow
  [Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md) first: Brennan Toolkit
  can't make those folders for you, because the JB7 ignores folders a computer
  made.
- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)).
- **The albums you want to add**, in a folder on your computer. It can be one
  album's folder, an artist's folder, or your whole library. Checking your
  library first is optional: the app's list of albums already flags
  copy-protected albums and unknown track order. (On the command line,
  [Check your music library](CHECK-YOUR-LIBRARY.md) does it in more detail.)
- **Some free space on your computer**, if any of your music needs converting.
  Converted tracks are made in a temporary folder first, and deleted once the
  album is on the drive. The next album is converted while one is copied, so
  allow for two albums: about 200 MB for typical albums, or 1 GB for WAV. With
  room for only one, it still works, just more slowly.
- **A terminal window**, only if you use the command line instead of the app
  ([details](#or-use-the-command-line)).

## 1. Plug the drive into your computer

It appears by its name, such as **JB7STICK**: on a Mac in Finder's sidebar under
**Locations**, on Windows in File Explorer under **This PC**, and on Linux in your
file manager's sidebar. You pick it in the app in the next step.

## 2. Add them with the app

Open Brennan Toolkit: double-click it where you unpacked it (on a Mac, in
Applications). If your computer warns that it was downloaded from the internet
and won't open it: on a Mac, open **System Settings → Privacy & Security** and
click **Open Anyway**; on Windows, click **More info**, then **Run anyway**.

Click **Add music to my JB7**. At the top, **Your player** is **Brennan JB7**
(for a B2, B3, B3+ or BB1, see
[Put music on your B2, B3, B3+ or BB1](ADD-MUSIC-B2.md) instead). The screen has
four parts, with the albums on the right:

![The Add music screen: your music and its albums, the options, and your JB7 drive](images/app-add.png)

1. **Your music**: click **Choose…**, select the folder your albums are in, and
   click **Open**. It can be one album, an artist, or your whole music folder
   ([where to find it](CHECK-YOUR-LIBRARY.md#before-you-start)). Brennan Toolkit
   reads it straight away; a big library takes a minute or two. Leave **Its
   folders are** at **Work it out for me**: it recognises a Music or iTunes
   folder, a VinylStudio folder or a JB7 backup, and otherwise takes the names
   from the music's tags (a VinylFlow folder is read that way, as **Any
   folders**). Only if the albums come out with the wrong names,
   choose another, and click **Look at the music** to read the folder again.
2. **Albums**: every album that can be added is ticked. Untick the ones you
   don't want, or click **Select none** and tick just a few. Not sure? The
   first time, click **Select none** and tick one album. Notes after an
   album's name are worth a look: **copy-protected: can't be added** means none
   of its tracks can go on the JB7, and **copy-protected tracks left out** means
   the rest of the album is added without them
   ([why](CHECK-YOUR-LIBRARY.md#deal-with-copy-protected-tracks)). **Track order
   unknown** means some tracks have no number, so check how it plays
   ([Play order](#play-order)). A track count, such as **3 tracks**, marks a very
   small album: check it's all there.
3. **Options**: the recommended choices suit most people. Not sure? Leave them
   as they are:
   - **Tracks become**: not sure? Choose **MP3 where needed**. The line under
     the choice sums it up ([more](#choose-what-tracks-become)).
     - **MP3 where needed** (recommended): anything the JB7 can't play becomes
       MP3; MP3s and CD-quality WAVs go on as they are.
     - **Best sound: lossless as WAV**: only your [lossless](GLOSSARY.md) tracks
       change, such as FLAC: they go on as CD-quality WAV, with nothing lost.
       Music from the Music app or iTunes (AAC) still becomes MP3. WAV takes about
       four times the space (an hour-long album: about 600 MB, against 145 MB as
       MP3), so the JB7 takes longer to copy it in with **Restore Music**. Try one
       album first and see how long that takes.
     - **Smallest: everything MP3**: WAVs you already have, such as CD rips,
       become MP3 too. Choose it if your drive or JB7 is short of space.
   - **MP3 quality**: **320k**, the best.
   - **Album details** (on Linux only): **From the music's tags**. If your tags
     are missing or wrong, choose **Look them up on MusicBrainz**
     ([more](ALBUM-DETAILS.md)). On a Mac or Windows PC this choice isn't shown,
     as the JB7 can't use the file it makes (see [The `id` file](#the-id-file)).
   - **Albums already there**: **Leave them as they are**
     ([more](#replace-albums-already-on-the-drive)).
   - **Folder name ending**: empty. Type `DL`, say, to mark downloads
     ([more](#other-options)).
   - **Advanced**: leave it alone.
4. **Your JB7 drive**: click **Choose…** and pick the drive itself (such as
   **JB7STICK**), not a folder on it; on a Mac it's under **Locations** in the
   sidebar. Brennan Toolkit checks it straight away, and says if the JB7 hasn't
   prepared it yet.

Leave **Eject the drive when done** ticked, next to the **Add to my JB7**
button, and click **Add to my JB7**. Brennan Toolkit lists what it will add:

- **To add**: each album as it will be named on the drive, how many tracks, and
  about how much space. "Converted to MP3 320k" means those tracks are converted
  on the way. It checks there's room before writing anything.
- **Already on the drive**: albums the drive already holds, left as they are
  (unless you chose to replace them under **Albums already there**).
- **Not added**: albums that can't go, and why.

Below the list it asks whether to go ahead. Nothing has been written yet: click
**Yes** to add the albums, or **No** if you only wanted to look.

If you chose MusicBrainz for the album details (on Linux), it may ask **Which is it?** for
an album with several matches: pick yours, or **None of these** to use the
music's tags.

It then shows each album and track as it's converted and copied, with a bar at
the top counting the tracks as they're copied to the drive (it waits while an
album is converted). Converting
takes a few seconds a track, so a whole library can take hours. You can use your
computer meanwhile, but don't unplug the drive. For a long run, keep your
computer plugged in and stop it going to sleep.

The list follows the newest lines. If you scroll up to read something, it stays
where you are (the bar keeps counting) until you scroll back to the bottom, where
it catches up.

When it's done:

- **Finished.** at the top, and near the end of the list **Ejected: you can
  unplug the drive.**, then the step to take on the JB7. That's success. A **Tidied up** line before it is normal: it removed
  hidden files your computer left on the drive.
- **Nothing to add.** in the list: every album you ticked is already on the
  drive, or listed under **Not added** with the reason.
- **Finished, but some albums couldn't be added**: the others were added; the end
  of the list says which weren't, and why.
- **It didn't finish**: read the last lines of the list, and see
  [If something goes wrong](#if-something-goes-wrong). Albums added before the
  problem stay on the drive.

For a long run the window shows only the latest lines of the list, and says how
many earlier ones it isn't showing. What went wrong is listed again at the end
(the first 50 things; the saved report has them all). To keep the whole list,
click **Save report…** when it has finished (while it's working, it saves the
list so far) and choose a folder. It's saved there as a text file named
**Brennan Toolkit report** with the date and time: handy if you ask someone for
help.

Click **Done** to go back.

To stop part way, click **Stop**. The album being converted or copied is removed
from the drive, because a half-copied album could play out of order (if you were
replacing it, the old copy stays as it was). Albums finished before it stay.
**A stopped run doesn't eject the drive**, so eject it yourself (step 3). Next
time, albums already on the drive are skipped, as long as **Albums already
there** is **Leave them as they are**.

The app remembers your choices, your music folder and your drive for next time,
and reads the music folder again when you open it
([where it keeps them](#what-the-app-remembers)).

## Or: use the command line

The `brennan add` command does the same as the app, from a terminal. It's handy
for scripts, or if you prefer typing. You need a terminal window: Terminal on a
Mac, Command Prompt on Windows (use `brennan.exe`), or your
terminal on Linux. If typing `brennan` doesn't work, see
[Use the `brennan` command in a terminal](INSTALL.md#use-the-brennan-command-in-a-terminal).

The drive's location, which you type, is:

- **Mac**: `/Volumes/` and the name Finder shows, for example `/Volumes/JB7STICK`.
- **Windows**: its drive letter, as shown under This PC, for example `E:\`.
- **Linux**: usually `/media/` (on some systems `/run/media/`), followed by your
  user name and the drive's name.

### See what would be added

1. In the terminal, type `brennan add` and a space. Don't press Return yet.
2. Drag the folder of albums from Finder or File Explorer into the terminal
   window. It can be one album, an artist, or your whole music folder
   ([where to find it](CHECK-YOUR-LIBRARY.md#before-you-start)).
3. Type a space, `--to` and another space, then type the drive's location (see
   above).
4. Type a space and `--dry-run`, then press **Return** (**Enter** on Windows).

What you typed looks something like this on a Mac:

```
brennan add /Users/sam/Music/Music/Media.localized/Music --to /Volumes/JB7STICK --dry-run
```

and like this on Windows:

```
brennan add "C:\Users\sam\Music\iTunes\iTunes Media\Music" --to E:\ --dry-run
```

A path with spaces in it needs quotes; dragging adds them for you. If your Mac asks
whether Terminal may access files on a removable volume, click **Allow**.

Brennan Toolkit reads the albums (this takes a moment for a big library) and shows
what it would do, without writing anything:

```
Drive: /Volumes/JB7STICK (7.6 GB free)

To add: 3 album folders, 33 tracks, about 718.6 MB
  Bjork   Homogenic  (10 tracks)  (converted to MP3 320k)
  Dido   No Angel  (13 tracks)
  Various   Ladykillers  (10 tracks)

Already on the drive (left as they are; see --existing):
  Garbage   Version 2.0

Not added:
  Ryuichi Sakamoto - 音楽図鑑: its name has no letters the JB7 can show (it shows plain A to Z): give it a romanised artist and album name in its tags

Dry run: nothing was written. Run again without --dry-run to add them.
```

- **To add** lists each album folder as it will appear on the drive, and says
  which are converted: "converted to MP3 320k" when every track is, or "3 tracks
  converted to MP3 320k" when only some are, or "2 tracks converted to MP3 320k,
  1 to CD-quality WAV" for a mix. "Converted to CD-quality WAV" on a WAV that's
  already CD quality means its tags are dropped: the sound is unchanged. If any are converted, the size
  starts with "about": a converted file's exact size isn't known until it's made.
  Brennan Toolkit checks there's room on the drive before it writes anything. As a
  rule of thumb, an 8 GB drive holds about 50 hours of MP3 at 320k, or about 13
  hours of WAV.
- **Already on the drive** lists albums the drive already holds. They're left as
  they are, unless you ask for them to be replaced
  ([Advanced](#replace-albums-already-on-the-drive)).
- **Not added** lists albums that can't go as they are, and why, by their names in
  your library.

If every album is already on the drive or can't go, you see **Nothing to add.**

### Add them

Run the same command without `--dry-run` (press the up arrow key to get it back,
then delete `--dry-run`):

```
brennan add /Users/sam/Music/Music/Media.localized/Music --to /Volumes/JB7STICK
```

It shows the same list, then asks:

```
Write 3 album folders to /Volumes/JB7STICK? [y/N]
```

Type `y` and press **Return** (**Enter** on Windows). Anything else, or just
Return, writes nothing. An album that needs converting is converted first, then
each track is listed as it's copied:

```
[1/3] Bjork   Homogenic
  converting 10 tracks to MP3 320k
  converted 1/10  02 Joga.flac
  converted 2/10  01 Hunter.flac
  …
  1/10  Hunter.mp3
  2/10  Joga.mp3
  …
Done: 3 album folders added (33 tracks, 702.3 MB) in 6 min.
Tidied up: removed 4 hidden items your computer left on the drive (such as .DS_Store and ._ files).
Eject the drive before unplugging it. Then, on the Brennan JB7: USB Functions > Restore Music.
```

Several tracks are converted at once, so they finish in any order; that's fine,
because they're always copied in play order.

The "Tidied up" line is normal. Once it has started writing (even if the run
then stops with an error), `add` removes the [hidden files](GLOSSARY.md)
computers leave anywhere in the drive's `hardfi/music` and at its top: `.DS_Store`
and `._` files from a Mac, `Thumbs.db` from Windows, the Mac's `.fseventsd` and
`.Spotlight-V100` folders, and the drive's Trash if it's empty. The JB7 doesn't
need them. Your music and anything else on the drive are left alone. A Mac guards
`.Spotlight-V100` and the Trash (`.Trashes`) while the drive is plugged in, so
these are sometimes left as they are, perhaps partly emptied, with no message.
That's harmless: the JB7 never looks at them.

Converting takes time: a few seconds a track. A whole library can take hours, so
try one album first. You can stop at any time and run the same command later:
albums already on the drive are skipped, and aren't converted again. There's also
a short pause between copied tracks, so an album of a dozen tracks takes a few
seconds longer than a plain copy.

To stop, hold **Control** and press **C** (on a Mac too: Control, not Command).
The album being converted or copied when you stop is removed from the USB drive
(your computer's copy is untouched), because a half-copied album could play out of
order. Albums finished before it stay, and if you were replacing an album, the old copy stays as it was.

## 3. Load them onto your JB7

1. If Brennan Toolkit said **Ejected: you can unplug the drive.**, unplug it.
   Otherwise eject it the usual way: on a Mac, click ⏏ next to it in Finder and
   wait for it to disappear; on Windows, right-click it in File Explorer, choose
   **Eject**, and wait for the "Safe to remove" message.

   On the command line, type `brennan eject` and the drive's location, for
   example `brennan eject /Volumes/JB7STICK` (on Windows `brennan eject E:\`, on
   Linux something like `brennan eject /media/sam/JB7STICK`), and wait for
   **Ejected: you can unplug the drive.** Or add `--eject` to the end of the
   `brennan add` command (the app's **Eject the drive when done** box does the
   same, and is ticked to begin with), and the drive is ejected for you once the
   albums are added:

   ```
   brennan add /Users/sam/Music/Music/Media.localized/Music --to /Volumes/JB7STICK --eject
   ```
2. Plug it into your JB7.
3. Push the large round knob on the front of the JB7 (or press **Menu** on the
   remote) to open the main menu. Turn the knob to **USB Functions** and push it,
   then turn to **Restore Music** and push it.

The JB7's USB connection is slow, so restoring takes a while, especially for WAV
albums, which are about four times the size of MP3s at 320k.

## What success looks like

The new albums appear on your JB7 with their tracks in the right order. To check,
find the artist on your JB7 and play the album's first couple of tracks. On the
drive, each album is a folder in `hardfi/music` named `Artist   Album`, holding the
tracks (and, if you added from Linux, a small file called `id` that describes the
album).

## If something goes wrong

The app shows these messages in its list or in a pop-up, and the command line in
the terminal. Where a fix differs, the app's way is given first.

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
  (delete the album's folder, never `hardfi` or `music`). If you're not sure an
  album has been restored, check it's on your JB7 first. On a Mac, deleting puts
  the folder in the drive's Trash, which frees no space until it's emptied: see
  "The drive's Trash holds … deleted files" below.
- **An album is under "Not added"**: the reason says why. An album whose names
  have no plain letters (such as Japanese or Russian) needs a romanised artist, album and
  track names in its tags, because the JB7 only shows plain A to Z.
- **"track left out: copy-protected"** beside an album: the album is added without
  its copy-protected tracks, which can't be added at all
  ([why](CHECK-YOUR-LIBRARY.md#deal-with-copy-protected-tracks)). Tracks that
  couldn't be read are left out the same way.
- **"couldn't convert this album, so nothing of it was written"**: one of the
  album's tracks couldn't be converted. The other albums are still added, and the
  ones that couldn't be are listed at the end. The rest of the message says why.
  The track is usually damaged: check it plays on your computer, and if not,
  replace it (rip or download it again), then click **Add to my JB7** again (or
  run the same command again).
  Albums already on the drive are skipped. If the message says the temporary
  folder hasn't enough space, see [Choose what tracks become](#choose-what-tracks-become).
- **"can't find ffmpeg and ffprobe"** or **"ffmpeg (…) won't run"**: Brennan
  Toolkit uses ffmpeg to read and convert music, and it comes with Brennan
  Toolkit. Download Brennan Toolkit again and keep everything together (on
  Windows, extract the whole zip, not just the program). To use an ffmpeg you
  installed yourself, click **Choose…** under **Advanced > ffmpeg** and pick
  the folder holding `ffmpeg` and `ffprobe`. On the command line, see
  [Check your music library](CHECK-YOUR-LIBRARY.md#if-something-goes-wrong).
- **"this ffmpeg can't convert as Brennan Toolkit needs"**: the copy of ffmpeg
  being used is too old, or can't make MP3s. Keep the `ffmpeg` that came with
  Brennan Toolkit in the same folder as `brennan`, and leave **Advanced >
  ffmpeg** empty in the app (on the command line, don't use `--ffmpeg`).
- **A track left out as "in a format that can't be converted"**: it's in a rare
  format, such as a voice recorder's. Convert it to FLAC or WAV with another
  program, and add it again.
- **A folder called `Brennan Toolkit unfinished album`** in `hardfi/music`: an add
  was cut off, for example by unplugging the drive. Delete it before Restore
  Music, or the JB7 will load it as an album. The next add removes it too.
- **"Error: … operation not permitted"** or **"permission denied"** (Mac):
  Brennan Toolkit isn't allowed to use the drive or folder. Open **System
  Settings → Privacy & Security → Full Disk Access**, and turn on **Brennan
  Toolkit** (or, for the command line, **Terminal**). If it isn't listed, click
  **+** and choose it (Terminal is in Applications → Utilities). Then quit it,
  open it again and try again.
- **"add --yes to write without being asked"** (command line only): Brennan
  Toolkit couldn't ask you,
  for example because it was run from a script. Add `--yes` if you're sure.
- **"is on the drive you're adding to"**: the folder you gave is the JB7 drive
  itself, or inside its `hardfi` folder. Add from the copy on your computer
  instead.
- **"another Brennan Toolkit window or command is using this drive"**: something
  else is already adding to it (perhaps another window still waiting for your
  answer to its question), or ejecting it. Find that window and let it finish, or
  stop it: click **No** or **Stop** in the app; in a terminal, answer `n` to its
  question, or hold **Control** and press **C**. Then try again.
- **"couldn't eject"**: your albums are safely on the drive, but don't unplug it
  yet. A window or program is still using the drive: a Finder or File Explorer
  window showing it, a music player playing from it, or a terminal window whose
  current folder is on the drive (type `cd` on its own and press Return to leave
  it). Close it, wait a few seconds, and eject it the usual way, in Finder or
  File Explorer (or run `brennan eject` again).
- **"Not ejected, because of the error below"**: you asked for the drive to be
  ejected (**Eject the drive when done**, or `--eject`), but
  something went wrong, so the drive was left for you to look at. Deal with the
  error, then eject the drive with `brennan eject` or the usual way before
  unplugging it.
- **"The drive's Trash holds … deleted files"**: your albums are fine. These are
  files you deleted from the drive in Finder on a Mac (for example old album
  folders, to make room). They're still on it, in its hidden Trash, taking up
  space. Not sure? Ignore it unless the drive is getting full. To free the space,
  plug the drive into a Mac, open the Trash in the Dock, select the files from
  this drive and choose **Delete Immediately**. (**Empty Trash** works too, but
  also empties your Mac's own Trash.) On Windows or Linux, show hidden files and
  delete the `.Trashes` folder at the drive's top. Brennan Toolkit never deletes
  these for you, in case you want them back.
- **The JB7 doesn't find the albums after Restore Music**: check they're inside
  `hardfi/music`, and see the warning above.
- **An album starts at track 2, and going back shows a "WAV" track 1 that's
  skipped at once**: an earlier version of Brennan Toolkit added it from a Mac or
  Windows PC with an `id` file the JB7 can't read. When you add music, such an
  album is listed under **Already on the drive** as "has an id file". Add it
  again with **Albums already there** set to **Replace them with the new copy**
  (`--existing replace`), then Restore Music. What the JB7 then does with the copy
  it already has hasn't been tried yet: if the old one is still there, delete it
  on the JB7.

## Advanced

### The app's choices on the command line

| In the app | On the command line |
|---|---|
| Its folders are | `--kind` |
| Tracks become | `--as` |
| MP3 quality | `--bitrate` |
| Album details (Linux only) | `--id-files` |
| Albums already there | `--existing` (the app has no `stop`) |
| Folder name ending | `--suffix` |
| Eject the drive when done | `--eject` |
| Advanced > Pause between tracks | `--pause` |
| Advanced > Start track names with their number | `--numbered` |
| Advanced > ffmpeg | `--ffmpeg` |

Only the command line has `--dry-run`, `--yes`, `--existing stop`, and several
folders at once. In the app, the list shown before **Yes** is the dry run: click
**No** and nothing is written.

### What the app remembers

The app keeps your choices, your music folder, your USB drive and, for a
B2-family player, its network share (each kept separately) in a file called
`settings.json`, in `~/Library/Application Support/Brennan Toolkit` on a Mac,
`%AppData%\Brennan Toolkit` on Windows, and `~/.config/Brennan Toolkit` on
Linux (or `$XDG_CONFIG_HOME/Brennan Toolkit`, if `XDG_CONFIG_HOME` is set). Delete it to go back to the
defaults. `brennan add` doesn't use it.

### Replace albums already on the drive

By default an album that's already on the drive is left alone. `--existing`
chooses otherwise. Not sure? Leave it at `skip`.

| `--existing` | What happens |
|---|---|
| `skip` (default) | The copy on the drive is left as it is. |
| `replace` | The album is written again, whole, and takes the old copy's place once it's complete. Use this after changing an album on your computer. The drive needs room for both copies while it's written. |
| `stop` | If any album is already on the drive, nothing is written at all. |

An album counts as already on the drive when there's a folder with the name it
would get (or that name with ` (2)` and so on after it, or with or without a
square-bracket ending such as `[DL]`) holding the same album:
its `id` file names the same artist and album or, without one, at least half its
tracks are there. A different album that happens to have the same folder name is
left alone, and the new one gets ` (2)` after its name. Two different endings,
such as `[CD]` and `[DL]`, count as two copies, so both are kept. A replaced album
keeps the folder name it already had.

Replacing only touches the drive: the albums on your computer are never changed.
An album is always written whole, because a single replaced track could end up in
the wrong place in the play order.

### How names are made

- Folders are named `Artist   Album`, with three spaces, and `Various   Album` for
  compilations. A disc of a multi-disc set gets ` CD1`, ` CD2` and so on. A
  VinylStudio folder name that ends in square brackets, such as `[DL]`, keeps
  them.
- Tracks are named as the JB7 names its own: `Title.mp3`, or
  `Track Artist   Title.mp3` on a compilation. Play order comes from the order
  they're copied (as far as we know), so they don't need numbers. `--numbered` gives `01 Title.mp3`
  instead, as older tools did.
- A track with no title tag is named from its file name, without any track
  number in front.
- A short title that's all capitals, all small letters or has no letters at all,
  such as `intro`, `ABBA` or `1979`, gets its track number in front
  (`03 intro.mp3`). Your computer would
  otherwise store it in a form the JB7 can't see
  ([why](HOW-THE-JB7-WORKS.md#names)).
- Letters with accents are written without them, and other special letters are
  spelled out: `Björk` becomes `Bjork`, `Straße` becomes `Strasse`. That's how the
  JB7's own CD database spells names. Symbols are spelled too: `+-=÷×` becomes
  `+-=-x`, `Live ½` becomes `Live 1-2`, and an album called just `÷` becomes
  `Divide`. Characters with no plain equivalent, such as
  Japanese, are left out of names (and shown as `?` in the `id` file, from Linux); an album or
  track whose name would be left with nothing isn't added. A name that's simply
  missing from the tags becomes `Unknown Artist`, `Unknown Album` or
  `Unknown Track`.
- Characters a FAT32 drive can't store (`" * / : < > ? \ |`) are left out of file
  names, and `_` becomes `-`.
- If two tracks, or two album folders, would get the same name (ignoring
  capitals), the second gets ` (2)`.
- Very long names are shortened to fit FAT32's limit of 255 characters, the title
  first.

### Add records you recorded with VinylFlow

VinylFlow puts each record in a folder of its own, such as
`Dido - No Angel`, with tracks named `A1-Here With Me.flac`. For **Your music**,
choose the folder that holds those album folders (the export folder you set in
VinylFlow's settings), or one album's folder, and leave **Its folders are** at
**Work it out for me**. Each album is listed by its artist and title, with no
**track order unknown** note, and is added in the record's order: side A, then
side B, and a double LP as one album. Either of VinylFlow's track numbering
settings works.

### Play order

Tracks are copied in this order: by disc, then by track number, then by file name.
Tracks with no number go after the numbered ones.

An album where some tracks have no number is marked **track order unknown** in
the app's list of albums, and **track order guessed** in the command line's
list: it's still added in this order, so check how it plays, or fix its track
numbers first if the order matters.

A record you've recorded plays in the order of its sides, when every track has
a [side position](GLOSSARY.md) (`A1`, `A2`, `B1`…), no two the same. It's read
from a `VINYLPOSITION` tag or a track number tag such as `A1`, as VinylFlow
writes them, or from file names that start with one, such as
`A1-Here With Me.flac`, `A1 - Here With Me.flac` or `A1. Here With Me.flac`
(read from file names alone, the sides must start at A and go no further than
L). Parts of a track count too: `B6.1` in a file name, and `B6.1`, `B6-1`,
`A1a` or `B4-a` in a tag. Tags win over file names. The tracks are added in that order (on a B2, B3,
B3+ or BB1 their names start `01`, `02`…), and the position is left out of
titles taken from file names. A double LP stays one album, sides A to D, rather
than one album for each record (a double CD is still two). A folder called
`Artist - Album`, whose tracks have no artist or album tags, takes its artist
and album from its name, if it's the folder you chose or directly inside it;
in an artist's folder (`Dido/Dido - No Angel`), the album is `No Angel`.

### The `id` file

**From a Mac or Windows PC, no `id` file is written, and you don't need to do
anything.** Brennan Toolkit tells you so before it starts. The JB7 can't read an
`id` file made there: it would show up as an extra track 1 called "WAV", which the
JB7 can't play, so the album's first song becomes track 2
([why](HOW-THE-JB7-WORKS.md#why-the-jb7-cant-read-an-id-file-made-on-a-mac-or-pc)).
An `id` file already in an album's folder isn't copied either. The JB7 still shows
each album's artist, album and track names: from the MP3s' tags, and from the
folder and file names Brennan Toolkit makes (shown on a JB7 for MP3 albums; not
yet tried with WAV albums). WAV albums, which carry no tags, lose their year and
genre, and any characters a file name can't hold, such as `?`. On a Mac or Windows
PC, `--id-files` has no effect. The rest of this section is about adding from
Linux, where the JB7 should be able to read the file (not yet tried on a JB7).

The JB7 shows each album's names from a small file called `id` in its folder
(which also holds the year and genre, though the JB7 doesn't show them). Each album gets an `id` file made from the tags in its tracks:
artist and album, year and genre (from the first track that has them) and the
titles of the tracks being copied, in the JB7's own format
([details](HOW-THE-JB7-WORKS.md#the-id-file)). Each disc of a multi-disc set gets
its own, with ` CD1`, ` CD2` after the album name.

From Linux, a single-disc album that already has an `id` file, such as one from a JB7 backup
or one you made with `brennan idfile` (or corrected by hand), keeps its details,
if the file has a line for each of the album's tracks (accents and curly quotes
are made plain for the JB7). If
some of the album's tracks can't be added, only the lines of the tracks that are
go with it. Otherwise a new one is made from the tags.

If your tags are missing or wrong (vinyl recordings often are), add
`--id-files musicbrainz` to look each album up in MusicBrainz, the free online
music database, instead. See
[Get the right album details on your JB7](ALBUM-DETAILS.md). Or use
`--id-files none` for no `id` file at all.

### Choose what tracks become

**Tracks become** in the app, or `--as` on the command line, says which tracks
are converted, and to what. Not sure? Leave it at **MP3 where needed** (`auto`):
MP3 at 320k sounds the same as the original to most people, takes a quarter of the
space of WAV, and so is quicker for the JB7 to copy in when you
[load it](#3-load-them-onto-your-jb7) with **Restore Music** (the JB7 reads the
drive slowly, so a big library as WAV can take many hours). Choose **Best sound**
(`best`) if you'd like your lossless tracks kept at full
[CD quality](GLOSSARY.md) and have the room and the patience: it changes only
those, and the rest is as with **MP3 where needed**. Not sure? Try one album with
**Best sound** first and see how long **Restore Music** takes.

| App | `--as` | MP3 tracks | CD-quality WAV tracks | Lossless (FLAC, Apple Lossless, AIFF, WavPack, Monkey's Audio, WMA Lossless, WAV that isn't CD quality) | Lossy (AAC, Ogg, Opus, WMA) |
|---|---|---|---|---|---|
| **MP3 where needed** | `auto` (default) | copied | copied (rewritten if tagged) | converted to MP3 | converted to MP3 |
| **Best sound** | `best` | copied | copied (rewritten if tagged) | converted to CD-quality WAV | converted to MP3 |
| **Smallest** | `mp3` | copied | converted to MP3, to save space | converted to MP3 | converted to MP3 |
| (command line only) | `wav` | copied | copied (rewritten if tagged) | converted to CD-quality WAV | converted to CD-quality WAV |

Tracks are judged by what's inside, not their names: an `.m4a` may hold AAC or
Apple Lossless. Lossless tracks at a higher resolution than CD (such as 24-bit,
96 kHz) are brought down to CD quality, as that's all the JB7 plays. WAVs carry
no tags or cover art: the JB7 names them from the folder and file names (and the
album's `id` file, when added from Linux)
([more](#what-converted-tracks-are-like)).

**Best sound** makes lossy tracks, such as AAC from the Music app, into MP3, not
WAV: as WAV they'd take about four times the space of a 320k MP3 (five times the
AAC) and sound no better, because what AAC left out can't be put back. `--as wav`
converts them to WAV anyway. Making an AAC into an MP3 loses a little more
quality; at 320k you're unlikely to hear it, but if you have the CD or a lossless
copy, add that instead. That's also why an AAC is converted at the
[bit rate](GLOSSARY.md) you choose (**MP3 quality**), not its own (often 256k or
less): a higher rate keeps the MP3 closest to it, though the MP3 is then larger
than the AAC. If space matters more, 256k is close to most AAC. When some tracks
will be noticeably bigger as MP3 than they are now, a **Note** under the list of
albums to add (in a dry run too) says how many, and suggests the MP3 quality
that keeps them about the same size.

`--bitrate` sets the quality of converted MP3s: `128k`, `160k`, `192k`, `224k`,
`256k` or `320k` (the default, and the best). It can't be used with `--as wav`. A
minute of music takes about 2.4 MB at 320k, 1.4 MB at 192k, and 10 MB as WAV. MP3s
you already have are copied as they are, whatever their bit rate.

Options can go anywhere after `brennan add`. Try them with a dry run first: the
list shows how each album will be converted, and how much space it needs.

```
brennan add /Users/sam/Music/Music/Media.localized/Music --to /Volumes/JB7STICK --as best --dry-run
brennan add /Users/sam/Music/Music/Media.localized/Music --to /Volumes/JB7STICK --bitrate 192k --dry-run
```

An album already on the drive is found by its name, not its format, so adding it
again with another `--as` or `--bitrate` leaves the copy on the drive as it is.
To change it, use `--existing replace`
([Replace albums already on the drive](#replace-albums-already-on-the-drive)).

#### What converted tracks are like

- **MP3**: at 44.1 kHz, stereo, with the tags of the original, and its cover art
  copied unchanged.
- **WAV**: exactly CD format, like the WAVs the JB7 makes itself. WAVs carry no
  tags, so the JB7 takes the names from the folder and file names (and the
  album's `id` file, when added from Linux).
  A track already at CD quality (such as a FLAC ripped from a CD) comes out as the
  same audio, bit for bit, as the CD (if the rip was accurate). A higher-quality
  recording (24-bit, 96 kHz) is brought down to CD quality, with
  [dither](GLOSSARY.md), which keeps quiet passages smooth.
- A CD-quality WAV you already have that carries extra information (tags, or a
  header the JB7 doesn't write) is rewritten in the JB7's own form, with the same
  audio bit for bit. This shows as "converted to CD-quality WAV" in the list.
- A mono recording plays at the same level from both speakers. Surround sound is
  mixed down to stereo. The volume isn't changed or levelled.
- Gapless albums (live albums, DJ mixes): MP3 adds a few milliseconds of silence
  at the start and end of each track, which may be heard as a tiny gap between
  tracks. WAV adds none. How the JB7 plays gapless albums hasn't been tested yet.

Each converted track is checked before it's copied: its format, and that it's as
long as the original. Tracks are converted into a temporary folder on your
computer, and the folder is deleted once the album is on the drive. To save time,
the next album is converted while one is copied, so up to two albums are there at
once. You need some free space on your computer: about 10 MB a minute of
music for WAV, 2.4 MB for MP3. Brennan Toolkit checks there's room first. To use
another disk, set `TMPDIR` (Mac and Linux) or `TEMP` (Windows) to a folder on it.

### Other options

| Option | What it does |
|---|---|
| `--yes`, `-y` | Don't ask before writing. |
| `--pause 0.5s` | How long to wait between tracks. `0` for no pause. |
| `--kind KIND` | How to read album names: `auto` (default), `itunes`, `vinylstudio` or `folder`, as for [checking a library](CHECK-YOUR-LIBRARY.md#choose-the-layout-yourself). |
| `--ffmpeg LOCATION` | Use another copy of ffmpeg and ffprobe. |
| `--eject` | When the albums are added, tidy up and eject the drive, ready to unplug. |
| `--suffix TEXT` | Add `TEXT` in square brackets to the end of each album's folder name, such as `--suffix DL` for `Moby   Play CD2 [DL]`, to mark downloads so you can tell them from CD rips on the drive. A VinylStudio folder whose name already ends in square brackets keeps its own. Only the folder name changes, not the album details in its `id` file. An album already on the drive is still found if you leave `--suffix` out next time. |

You can give several folders: `brennan add FOLDER1 FOLDER2 --to DRIVE`. The full
reference is in the [command-line reference](CLI.md#brennan-add-folder---to-drive).

### How the copy works

Brennan Toolkit writes each album into a new folder called
`Brennan Toolkit unfinished album`: its `id` file first (from Linux only), then
the tracks one at a time in play order. Each track is fully written to the drive before the next
begins. When the album is complete and checked, the folder is renamed to the
album's name, so an album only appears under its own name once it's whole. A Mac
adds a hidden `._` file beside every file it creates on the drive; Brennan Toolkit
deletes each one straight away, before the next track, so none end up between your
tracks.

---

[Back to the docs index](README.md)
