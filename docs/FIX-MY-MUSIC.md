# Find and fix mistakes in your music's tags

Your JB7 shows the artist, album and track names stored inside your music files
(their **tags**). Over the years a library collects mistakes: an album marked as a
compilation when it's one artist's, so it's filed under "Various Artists"; an
artist spelt two ways, so their albums are split; missing track numbers, so the
play order is a guess. Every device you copy to repeats them.

This page shows you how to have Brennan Toolkit find those mistakes, album by
album, with why each one looks wrong. On its own it only reads your files. For
many of the mistakes it can also propose a fix and, if you say yes, make it for
you in FLAC, MP3, M4A and AIFF files, with a way to put everything back. Or you fix the tags
in the program you keep your music in. If your music is in the Music app or
iTunes, it finds the mistakes, but you fix them in the Music app: it doesn't change
the Music app's own files. Either way, you then add the albums again.
You can do it in the Brennan Toolkit app (the **Fix my music** button) or with
the `brennan fix` command.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)).
- **A terminal window**, only if you use the command line instead of the app.
  - Mac: open **Terminal** (in Applications → Utilities).
  - Windows: open **Command Prompt**
    ([how](INSTALL.md#use-the-brennan-command-in-a-terminal)), and use
    `brennan.exe`, not `Brennan Toolkit.exe`, which is the app.
  - Linux: open your terminal.

  If typing `brennan` doesn't work, see
  [Use the `brennan` command in a terminal](INSTALL.md#use-the-brennan-command-in-a-terminal).
- **Your music folder on your computer**: the one you keep your music in, not a
  JB7 backup, since that's where the fixes go. Not sure where it is? See
  [Check your music library](CHECK-YOUR-LIBRARY.md#before-you-start). It can be
  an Apple Music or iTunes library, a VinylStudio or VinylFlow export, or any folder of albums.
- **A way to change tags**, for the fixes Brennan Toolkit can't make: the Music
  app or iTunes, or a [tag editor](GLOSSARY.md) such as Mp3tag (Windows, Mac) or
  Kid3 (Mac, Windows, Linux).
- **To have fixes made for you** (optional): your music as FLAC, MP3, M4A or AIFF files, in
  a folder you look after yourself (for example a VinylStudio or VinylFlow export). Music you
  bought or ripped in the Music app or iTunes doesn't count: it's in the Music
  app's own folder, so fix those tags in the Music app. Not sure which you have? Just check your music:
  if it can't make fixes there, it says why.
- **Somewhere for a backup copy** (optional, but a good idea the first time):
  another drive, such as a USB stick or external drive, or a folder outside your
  music folder, with room for a copy of the albums being changed.

## Fix your music with the app

Open Brennan Toolkit and click **Fix my music**. The screen has three parts:

![The Fix my music screen: your music folder, looking albums up, and the backup folder](images/app-fix.png)

1. **Your music**: click **Choose…** and pick your music folder. **Not sure? Try
   one album's folder first**: it's quick, and you'll see what the fixes look
   like.
2. **Look albums up online**: leave it at **No: just check the tags
   (recommended)** the first time. Looking up asks MusicBrainz or Discogs about
   each album with a problem that has files whose tags can be changed, which takes up to about
   7 seconds an album (the app fetches looked-up cover art then too). It needs an
   internet connection, and only the album's details are sent, never your music.
   If you do want to look albums up, choose **On MusicBrainz**: it needs no
   account. For Discogs, choose **On Discogs**, then paste your Discogs
   [personal access token](GLOSSARY.md) into the box that appears (make one on
   discogs.com, under **Settings → Developers**). See
   [Look albums up online](#look-albums-up-online) for what a lookup proposes.
3. **Backup**: it starts at **No backup**. The backup is optional: without it
   you can still put the changes back, because Brennan Toolkit keeps a note of
   every tag it changes. A backup is a second safety net, a full copy of each
   file as it was. **Not sure? Choose a backup folder**: click **Choose…** and
   pick a new, empty folder, on another drive if you have one, or anywhere
   outside your music folder (for example **Before fix** in your Documents
   folder). A folder that isn't there yet is made. Each run gets its own folder
   inside it. **No backup** clears the folder you chose. Leave **Advanced**
   (where ffmpeg is) alone.

Brennan Toolkit remembers your music folder and backup folder for next time.
**Look albums up online** always starts at **No**. A Discogs token is saved, as
plain text, in the settings file (in the
[settings folder](GLOSSARY.md#settings-folder)) once you've checked with it, and
the command line can use it too: keep that file private.

Click **Check my music**. Brennan Toolkit reads the folder (the bar at the top
counts its files), then lists each album with a likely mistake, why, and any fix
it proposes, as in [Read the list](#read-the-list). Nothing has been changed yet.
When it's finished, the button at the bottom right of the list says one of two
things:

- **Review the fixes**: there are fixes it can make. Click it to choose which.
- **Done**: there's nothing it can change here. Either nothing looks wrong, or
  the end of the list says why the fixes can't be made (for example
  `3 files can't be changed here: …` for WAV files, or that this is the Music
  app's own folder, or on a player's drive or network share). Fix those tags in the program you keep your music in.

Lookups taking too long? Click **Stop**: nothing is changed, and the list keeps
what was found so far, with the rest marked `Not looked up`.

### Choose the fixes to make

![The review: a whole kind of fix ticked at once, and one fix with its two changes](images/app-fix-review.png)

Only fixes it can make (in FLAC, MP3, M4A and AIFF files) are listed, and nothing is ticked
at first (the picture shows one kind ticked, to show what that does). Each fix
shows the album's folder, what the fix does, and a box for each tag it changes,
with that tag's changes beside it (for titles and track numbers, the first
three, then how many more): the left of the arrow is what the tag says now, the
right is what it will say, and `(none)` means the tag is removed.

- Tick a fix to make it. Its tag boxes start ticked: untick one to leave that
  tag alone. A fix marked *This changes tags that are set already* replaces tags
  you have: check each line. A cover art line says which picture: one from the
  album's folder, by name, or the one found online.
- Under **Tick a whole kind at once**, each box ticks every fix of one kind (with
  how many there are), for example every album marked as a compilation that's
  really one artist's.
- A looked-up fix that ends *it may not be this album, so check each change*
  isn't ticked by the boxes above: tick it yourself once you've read it. You'll
  see these for vinyl rips (see [Look albums up online](#look-albums-up-online)).
  If in doubt, untick every tag box but the ones you're sure of. For a vinyl
  rip, that's usually the year, and only if it matches your copy.
- **Not sure?** Start with **Marked as a compilation, but one artist's**, which
  changes where the album is filed on your JB7, then track numbers, which change
  the order an album plays in. Missing years and cover art can wait: the JB7
  shows neither (a B2, B3, B3+ or BB1 shows cover art). Read each fix first: one that guesses from file names, or from
  your other albums, can be wrong. You can check again later.

**Back** goes to the Fix my music screen, where **Review the fixes** brings you
back with your ticks as they were (until you check again or make the changes:
then check again to see what's left). The bottom of the screen counts the files
to change.

Click **Make the changes…**. A box says how many files will change and where the
backup copies go. Click **Make the changes** to go ahead, or **Not now** to go
back to your ticks. If the backup folder can't be used (it's inside your music
folder, or on a player's drive or network share, or can't be made), it says why first: click **Back**,
choose another backup folder, then **Review the fixes**. Your ticks are kept.

Each file is listed if it can't be changed, and at the end:

- **Finished.** and `Changed 14 files in 1 album.`: that's success.
- **Finished, but some files couldn't be changed**: the list says which, and why.
  They're as they were; the rest are changed.

To stop part way, click **Stop** while it's working. The files already changed
stay changed (and can be put back like any other run), and the file being
changed is either finished or left as it was.

### Put the fixed albums on your JB7

Click **Done** to go back. Then put the fixed albums on your JB7 again with
**Add music to my JB7** ([how](ADD-MUSIC.md)), and do **Restore Music** on the
JB7:

- If a fix changed track numbers, titles or the year, set **Albums already
  there** to **Replace them with the new copy**
  ([how](ADD-MUSIC.md#replace-albums-already-on-the-drive)).
- If a fix changed the album's artist, or took off "compilation", the album goes
  on under a new folder name (for example `Dido   Life for Rent` instead of
  `Various   Life for Rent`), as a new album. Delete the old copy: on the drive,
  delete the old album's folder inside `hardfi/music` (never the `hardfi` or
  `music` folders themselves), and delete the old album on the JB7 too (see
  your JB7 manual). On a Mac, empty the drive's Trash afterwards to free the
  space.

To make more fixes, click **Check my music** again: the fixes you didn't make
are listed again.

### Put the changes back in the app

Each time you click **Make the changes**, that's one [run](GLOSSARY.md). To undo
one, click **Put back a run…** on the Fix my music screen. The runs are listed
newest first, with when, the folder (the end of its name, if it's long) and how
many files and albums it changed. The newest is already chosen; runs already put
back aren't listed. Click **Put it back**. Each file's tags go back to how they
were before that run, and it says `Put back 14 files.` when it's done.

- Put the folder back where it was first, if you've moved or renamed it since:
  the files are found where they were.
- A file you (or another program) changed again since is left alone, and the list
  says so: putting it back would undo that change too.
- If you stop part way, choose the same run again later to put back the rest.
- Then add the albums to your JB7 again, as above. If the fix had changed an
  album's artist or compilation, putting it back renames its folder on the drive
  back too: delete the fixed copy from the drive and the JB7.

The backup copies aren't used or removed: delete them when you're happy.

## Fix your music from the command line

### Find the mistakes

1. In the terminal, type `brennan fix` and a space. Don't press Return yet.
2. Drag your music folder from Finder or File Explorer into the terminal window.
   Its full path appears after what you typed.
3. Press **Return** (**Enter** on Windows).

If your Mac asks whether Terminal may access files in a folder, click **Allow**.

It looks something like this:

```
brennan fix "/Users/sam/Music/Music/Media.localized/Music"
```

On Windows:

```
brennan fix "C:\Users\sam\Music\iTunes\iTunes Media\Music"
```

As with checking your library, every file is opened, so a big library takes a
few minutes. To stop, hold **Control** and press **C** (on a Mac too: Control,
not Command).

If nothing looks wrong, it says so:

```
Checked 500 albums: nothing looks wrong.
```

### Read the list

Each album with something to look at is listed with its folder, then one line
per problem:

```
Various Artists – Greatest Hits
  Compilations/Greatest Hits
  - Marked as a compilation, but one artist's: it's marked "part of a compilation", but every track is by Simon & Garfunkel, so it's filed under Various Artists instead of the artist
  - No year: none of its tracks has a year
    Proposed: Make it an album by “Simon & Garfunkel”, not a compilation
```

At the end, a count of each kind of problem:

```
Checked 500 albums: 460 albums to look at.
  Marked as a compilation, but one artist's      10 albums
  Artist spelt more than one way                 20 albums
  Track numbers missing, repeated or with gaps   80 albums
  No year                                        180 albums
  No cover art                                   450 albums
  ...

Nothing was changed. Fix the tags in the program you keep your music in, then add the albums again.
```

If some fixes were proposed, the last lines say instead:

```
Nothing was changed. To make the proposed fixes, add --apply: you'll be asked about each one.
The rest need fixing in the program you keep your music in.
```

If the folder is the Music app's or iTunes's own, as in the examples above, it
says instead:

```
Nothing was changed. This is the Music app's (or iTunes's) own folder: make these fixes there
(select the tracks, then Get Info), as it keeps its own copy of the tags.
```

The `Proposed:` lines are still shown, as a guide to what to change there.

A `Proposed:` line comes after an album's problems, and can fix any one of them
(here, the compilation, not the missing year). "Add --apply" means: type the same
command again with `--apply` after `brennan fix` (see
[Have the fixes made for you](#have-the-fixes-made-for-you)).

Don't worry if most albums are listed: missing cover art and years are common,
and the JB7 shows neither. **Not sure where to start?** Fix the first three
kinds below: they change where albums are filed and the order they play. To
list only those:

```
brennan fix --only one-artist-compilation,artist-spelling,track-numbers "/Users/sam/Music/Music/Media.localized/Music"
```

On Windows:

```
brennan fix --only one-artist-compilation,artist-spelling,track-numbers "C:\Users\sam\Music\iTunes\iTunes Media\Music"
```

In the Music app, select an album and choose **Get Info** to change all its
tracks at once: most fixes are on the **Details** tab, and cover art on the
**Artwork** tab. Select a single track to change just that one.

| Problem | What it means | How to fix it |
|---|---|---|
| **Marked as a compilation, but one artist's** | The album is tagged "part of a compilation" but every track is by one artist, so it's shown under "Various Artists" | Untick **Compilation** (in the Music app: **Get Info → Details**, "Album is a compilation of songs by various artists") |
| **Artist spelt more than one way** | The same artist spelt differently ("The Beatles", "Beatles"; "Simon & Garfunkel", "Simon and Garfunkel"), in one album or across your library, so their albums are split up. The usual spelling is the one most tracks use, and the line names it: `"Beatles" here; "The Beatles" on 40 tracks elsewhere` | Change the artist to the usual spelling, on the **Details** tab |
| **Track numbers missing, repeated or with gaps** | With no track-number tags, the play order comes only from the file names (right only if they start with the number), or is a guess; or two tracks claim the same place. Repeated numbers on a double album usually mean its disc numbers are missing | Set each track's number (and disc number) |
| **Several artists, no album artist** | The tracks are by different artists, with nothing saying whose album it is, so it may be split into one album per artist | Set **Album Artist** on every track (the main artist, or "Various Artists"), or mark it as a compilation |
| **Tracks disagree on the album's title** or **album artist** | Some tracks spell the album or album artist differently, or leave it blank, so it may show as two albums | Make them the same on every track |
| **Disc numbers missing or disagreeing** | Some tracks have a disc number and others don't, they give a different number of discs, or the tracks are in `CD1`, `CD2` folders with no disc numbers | Set the disc number on every track |
| **No tags at all** | Common in WAV recordings: names can only be guessed from the folder and file names | Tag them with a tag editor such as Mp3tag or Kid3 (the Music app keeps WAV tags in its own library, not in the files). If you don't play them in the Music app, you can [convert them to FLAC](SHRINK-YOUR-LIBRARY.md) first, which holds tags better |
| **Track titles only in the file names** | Titles come from the file names, which may be cut short or lose characters | Set the titles |
| **No year** | No track says when the album came out | The JB7 doesn't show the year, so this can wait. Set it for other players and apps, if you like |
| **No cover art** | No track has a picture inside it. The Music app keeps cover art in its own database, so it may still show art that isn't in the files, and other players won't see it | The JB7 doesn't show cover art, so this can wait. A B2, B3, B3+ or BB1 does: Brennan Toolkit can use a picture in the album's folder instead. To have it in other players, add the art to the tracks (in the Music app, on the **Artwork** tab) |

A partial album (a few songs from it) isn't reported for its gaps: that's
normal, not a mistake.

Under an album, a `Proposed:` line is a fix Brennan Toolkit can make for you:
see [Have the fixes made for you](#have-the-fixes-made-for-you).

**Success** is a shorter list next time, until it says nothing looks wrong. When
you've fixed some albums, add those albums to your JB7 again, then
[load them onto your JB7](ADD-MUSIC.md#3-load-them-onto-your-jb7) with
**Restore Music**:

- If you fixed track numbers or titles, set **Albums already there** to
  **Replace them with the new copy** (`--existing replace` on the command line; see
  [how](ADD-MUSIC.md#replace-albums-already-on-the-drive)).
- If you changed an album's artist, or unticked **Compilation**, its folder on
  the drive gets a new name (`Simon & Garfunkel   Greatest Hits` instead of
  `Various   Greatest Hits`), so it goes on as a new album. Delete the old copy:
  on the drive, delete the old album's folder inside `hardfi/music` (never the
  `hardfi` or `music` folders themselves), and delete the old album on the JB7
  too (see your JB7 manual).

### Have the fixes made for you

**Is your music in the Music app or iTunes?** If it's in the Music app's own
folder (the usual case for music bought or ripped there), skip this section and
make the fixes in the Music app (select the tracks, then **Get Info**): it keeps
its own copy of the tags, so changing the files behind its back would leave it
showing the old ones. If the Music app only plays the files from a folder of
yours, you can fix them here, then select those tracks in the Music app and
choose **Get Info** so it shows the new tags. This section is for FLAC, MP3, M4A and AIFF files in a folder you look
after yourself, such as a VinylStudio or VinylFlow export or a folder of downloads.
A record tagged by side, as VinylFlow tags it (`A1`, `A2`…), keeps those tags:
the fixes never renumber it. Not sure
which formats you have? [Check your music library](CHECK-YOUR-LIBRARY.md) lists
them, or look at the end of the file names (`.flac`, `.mp3`, `.m4a`, `.aif` or `.aiff`).

For FLAC, MP3, M4A and AIFF files, Brennan Toolkit can make the proposed fixes itself. It
changes only the tags: the sound is copied exactly, and checked, before the new
file takes the old one's place. Every [run](GLOSSARY.md) (each time you use
`--apply`) is written down, so you can [put it back](#put-the-changes-back).

The backup is optional, but recommended the first time: you can put a run back
without it, because Brennan Toolkit keeps a note of every tag it changed. The
backup is a second safety net, a full copy of each file as it was. To skip it,
leave out `--backup` and its folder: `brennan fix --apply "/Users/sam/Music/My albums"`.

1. Type `brennan fix --apply --backup ` (with a space at the end).
2. Make a new, empty folder for the backup copies (for example **Before fix** on
   a USB drive or another disk), drag it into the terminal, then type a space.
   **Not sure?** Use a new folder on another drive. No other drive? A new folder
   in your Documents folder will do (for example **Documents/Before fix**), as
   long as it's not inside your music folder. It needs room for a copy of every
   album being changed. If you type a folder that isn't there yet, it's made.
   Each run gets its own folder inside it, named by the date and time.
3. Drag your music folder in after it, and press **Return** (**Enter** on Windows).

It looks something like this on a Mac, where a drive called Spare is under
`/Volumes/`:

```
brennan fix --apply --backup "/Volumes/Spare/Before fix" "/Users/sam/Music/My albums"
```

On Windows:

```
brennan fix --apply --backup "E:\Before fix" "C:\Users\sam\Music\My albums"
```

The list of mistakes comes first, as before. Then each fix starts with the
album's folder in your music folder, then what it does and changes, and you're
asked about it:

```
Compilations/Greatest Hits
  Make it an album by “Simon & Garfunkel”, not a compilation
    compilation: “1” → (none) (14 tracks)
    album artist: “Various Artists” → “Simon & Garfunkel” (14 tracks)
Make this change (1 of 12)? [y]es, [n]o, [a]ll the rest, [s]top asking [y/N/a/s]:
```

Read each change before you answer. The left of the arrow is what the tag says
now, the right is what it will say, and `(none)` means the tag is removed. A fix
that guesses from file names or from your other albums can be wrong: if it
doesn't look right, answer `n` and fix that album by hand. **Not sure?** Answer
`y` only to the ones you're sure of. You can run it again later.

Type a letter and press Return:

- `y`: yes, make this one.
- `n`, or just Return: no, leave it.
- `a`: yes to this one and every one after it.
- `s`: stop asking. You'll then be asked whether to make the ones you said yes
  to.

Before anything is changed, you're asked once more:

```
Change the tags of 14 files, as you said yes to? [y/N]:
```

Type `y` to go ahead, or `n` (or just Return) to change nothing.

**Success** looks like this:

```
Changed 14 files in 1 album.
The originals were copied to /Volumes/Spare/Before fix/2026-12-24 10.15.00 first.
To put them back as they were: brennan fix --undo latest
```

Then add those albums to your JB7 again (see **Success** under
[Read the list](#read-the-list)).

Some files can't be changed here, and are said so before you're asked:

- **WAV files**: they have no standard tags. Convert them to FLAC first
  ([how](SHRINK-YOUR-LIBRARY.md)).
- **Other kinds** (Ogg, WMA and others), copy-protected tracks, and files whose
  name says one kind but that are really another: change them in a tag editor.
- **The Music app's own folder** isn't changed at all: the Music app keeps its
  own copy of the tags. Change them in the Music app (select the tracks, then
  **Get Info**).

**If the Music app also plays these files** (you added a folder of yours to it
without copying), it won't notice the changes made here. Fix them in the Music
app instead, or after fixing them here, select the tracks there and choose
**Get Info** so it reads them again.

A folder on a JB7 drive, or on a B2, B3, B3+ or BB1 (a USB drive for one, or
the player's own music over your network), isn't changed at all: fix the tags on
your computer, then add the albums again. A NAS's share called `music` can't
be told from a player's, so it's refused too: fix the music on a share of another
name, or on the computer itself. Putting back an earlier run is still allowed on
a network share.

Your music file is replaced by a corrected copy, so a few things about the file
itself (not the music) aren't kept: the dates it was created and last changed (so
backup and sync programs will see it as changed), and any extended attributes,
such as coloured Finder tags and Finder comments on a Mac. Its permissions, the
sound and all the other tags are kept. Players, and the copies Brennan Toolkit
makes for your JB7, use the new tags.

### Put the changes back

To put back the newest run that hasn't been put back yet:

```
brennan fix --undo latest
```

You don't need to drag in any folder: the run remembers where it was. It says
which run it found (when, which folder, how many files), and asks before
changing anything:

```
The run of 24 Dec 2026 10:15:00 in /Users/sam/Music/My albums changed 14 files in 1 album.
Put those files' tags back as they were? [y/N]:
```

Type `y` to put them back. When it's done it says `Put back 14 files.` Running
it again would put back the run before that, so read which run it names before
you answer.

If you already added the fixed albums to your JB7, add them again (with
**Replace them with the new copy**) so the JB7 matches. If the fix changed an
album's artist or compilation, putting it back changes its folder name on the
drive back too: delete the fixed copy from the drive and the JB7, as in
[Read the list](#read-the-list).

To see every run, newest first:

```
brennan fix --runs
```

```
1. 24 Dec 2026 10:15:00  /Users/sam/Music/My albums
   14 files changed in 1 album
   To put it back: brennan fix --undo "2026-12-24 10.15.00"
```

Copy the command after `To put it back:`, from `brennan` to the closing quote,
and paste it, rather than typing the name. To copy, select it, then press
Command-C on a Mac, Ctrl+Shift+C on Linux, or Enter in Windows Command Prompt
(Ctrl+C in Windows Terminal); to paste, press Command-V, Ctrl+Shift+V, or
right-click in Command Prompt. Or use the run's number in the list,
`brennan fix --undo 1`, but check it first with `--runs`: number 1 is always the
newest run.

Putting back finds the files where they were: if you've moved or renamed the
folder since, move it back first. A file whose tags were changed again since (by
you, or another program) is left alone, and said so: putting it back would undo
that change too. The backup copies aren't used or removed: delete them when
you're happy.

## If something goes wrong

- **`… is on a JB7 drive`** (from the app, or `brennan fix --apply`): changing a
  file on the drive would change the order the JB7 plays the album in. Fix the
  tags on your computer, then add the albums again.
- **`… looks like the Music app's (or iTunes's) own folder`**: fix those tags in
  the Music app (select the tracks, then **Get Info**).
- **`… files can't be changed here: …`**: the reason follows. See the list in
  [Have the fixes made for you](#have-the-fixes-made-for-you).
- **`couldn't change …: …`**: the reason follows, for example it has two
  different artist tags and only one can be set, or the new copy failed its check.
  Fix it in a tag editor. The other files are still changed as you asked, and the
  run ends with `2 files couldn't be changed, and are as they were (see above).`
  and `Error: 2 files couldn't be changed`: the error only counts those files.
- **`Left … as it was: can't change its tags: …`**: the file is read-only, is a
  link to another file, or has more than one name (a hard link). Make it
  writable, or change the file the link points to, and run the fix again. This
  doesn't count as an error.
- **`the backup folder … can't be made`**: check the drive is plugged in and that
  you can save files in that folder.
- **`the backup folder … can't be inside …, or hold it`**: choose a folder
  outside your music folder, ideally on another drive.
- **`the backup folder … is on a JB7 drive`**: choose a folder on the computer or
  another drive.
- **`Left … as it was: the tags have changed since they were checked, so check
  again`**: the file's tags were changed (by you or another program) after
  Brennan Toolkit checked them, so it left the file alone rather than overwrite
  that change. Check again, and review the fixes again.
- **`… is on a JB7 drive, and fixes aren't put back there`**: the run's folder is
  now a JB7 drive. Fix the tags on your computer, then add the albums again.
- **`couldn't put back …: its tags have changed since`**: the file was changed
  again after the run. If you still want it as it was and you made a backup, find
  the file in the backup folder (inside the folder named by the run's date and
  time, at the same place as in your music folder), and copy it over the changed
  one. Otherwise set the tags back by hand in a tag editor.
- **`add --yes to …`** (with `--apply` or `--undo`): there's no keyboard to
  answer at (a script, or input piped in). Run it in an ordinary terminal window
  instead, so you can answer. (`--yes` makes every proposed fix, or puts the run
  back, without asking: only for scripts, see Advanced.)
- **`Lookups stopped: MusicBrainz can't be reached (is the computer online?), so
  12 albums weren't looked up`** (or `… is busy: try again in a few minutes`): the
  rest of the check carries on without them. Look them up again later. When
  MusicBrainz is busy, it says `MusicBrainz is busy: still trying…` and keeps
  trying for up to about 45 seconds each time it asks. If it's still busy, it notes `Passed over: MusicBrainz was busy, so look it up again later` under
  that album and goes on to the next; it stops only when it's busy for three
  albums in a row. Busy often? MusicBrainz turns many requests away when lots of
  people are using it: try again at a quieter time of day, or use Discogs.
- **`looking up on Discogs needs your Discogs personal access token …`**: paste
  your token into the app, or set `BRENNAN_DISCOGS_TOKEN` in the same terminal
  window (see [Look albums up online](#look-albums-up-online)).
- **`the Discogs token in … isn't one`** or **`Discogs didn't accept the token in
  …`**: copy the token again from **Settings → Developers** on discogs.com, with
  no quotes or spaces.
- **`write --lookup=discogs, with an =`**: you typed a space instead of `=`.
- **The Music app still shows the old details after you fix the files with
  another program**: the Music app keeps its own copy of the tags. Fix them in
  the Music app instead, or select the tracks there and choose **Get Info** so it
  reads the files again.
- **A WAV album you fixed in the Music app is still listed**: the Music app
  keeps WAV tags in its own library, not in the files. Fix WAV albums with a tag
  editor such as Mp3tag or Kid3 instead.
- **An album you fixed is still listed**: check every track, not just the first.
  Most problems come from one or two tracks that differ.
- **`Couldn't open …`**: a folder couldn't be read, so its albums weren't
  checked. Check you're allowed to open it.

## Advanced

**Only some kinds.** `--only` lists just the kinds you name, separated by
commas, using their short names: `no-tags`, `one-artist-compilation`,
`no-album-artist`, `album-title-differs`, `album-artist-differs`,
`artist-spelling`, `track-numbers`, `disc-numbers`, `no-year`, `no-cover-art`
and `no-titles`. For example:

```
brennan fix --only one-artist-compilation,artist-spelling ~/Music
```

**How albums are found.** As for [checking your library](CHECK-YOUR-LIBRARY.md):
each folder of tracks is an album, and `--kind` says how its names are read.
Folders called `CD1`, `CD2` and so on are discs of one album: if their tracks
have no disc-number tags, that's what's reported. Tracks that can't be read
aren't checked; the list ends by saying how many there were, and `brennan scan`
shows which.

### Look albums up online

Brennan Toolkit can also look up each album with problems online, and propose
its tags from the [release](GLOSSARY.md) that fits: the year, titles, track
numbers, cover art and more. It needs an internet connection; only the album's
details (its title, artist and track lengths) are sent, never your music.
**Not sure which?** Use MusicBrainz, a free online music database that needs no
account. Try Discogs, which knows more vinyl pressings, for albums MusicBrainz
didn't find.

In the app, choose it under **Look albums up online**. On the command line, add
`--lookup`. This only lists what it found, as `Proposed:` lines: to make the
changes, run it again with `--apply` added (it looks them up again):

```
brennan fix --lookup --apply --only no-year "/Users/sam/Music/My albums"
```

A release is surely the same album when it has the same title and artist, the
same number of tracks on each disc, and every track whose length both know (at
least half of them) the same length to within 3 seconds. Up to 5 releases are
tried: the first that fits is used, or, if none does, the nearest one, for you
to check.

**Ripped from vinyl?** Your tracks start and stop where you split them, so their
lengths rarely match the album's listing online. Brennan Toolkit still offers
the fixes, but marks each one *it may not be this album, so check each change*,
and the list says `Found on MusicBrainz, but not sure it's this one, so check
its fixes before making them`. That happens when a release has the same title,
artist and number of tracks, but not enough of their lengths match (or the
release doesn't list them).

A track whose length doesn't match keeps its own title, artist and number, as it
may be another song (some editions change the order). It can still get the
album's year, genre and cover. Check the year above all: another edition's year
can differ. If you know your copy's year (it's often on the label or sleeve),
untick the year when it doesn't match. In the app, tick these fixes one by one:
the boxes that tick a whole kind of fix leave them out. On the command line,
`--yes` leaves them out.

Otherwise the list says what was found and why it wasn't used: `Found on
MusicBrainz, but not sure it's this one, so nothing is proposed: …` (another
title or artist, or another number of tracks), or `Not found on MusicBrainz`.
Fix those by hand, or try Discogs.

Each album found gets up to two fixes:

- `Fill in what's missing from MusicBrainz's “…”` only fills in empty tags.
- `Change what differs to MusicBrainz's “…”` changes tags you have to the
  release's spelling. It can change titles and names you've set yourself, and
  replace cover art already in the files. Read it before you say yes.

**Not sure?** Say yes only to the "Fill in" ones, and for one marked *it may
not be this album*, only if the year is right for your copy.

**How long it takes.** Each album takes up to about 8 seconds, as MusicBrainz
asks for no more than one question a second, so 500 albums can take over an
hour (longer when it's busy). It
says how long at the start:

```
Looking up 180 albums on MusicBrainz: up to about 24 minutes, as it's asked about a question a second.
```

So try it first on one album: drag in a single album's folder instead of your
whole music folder. `--only` limits it to some kinds of problem: only albums with
those problems are looked up, and only their tags are changed (`--only no-year`
sets only the year).

**Your Discogs token.** Discogs needs your Discogs personal access token, which
is free with a Discogs account: on discogs.com, go to **Settings → Developers**
and click to generate a new token, then copy it. Keep it to yourself, like a
password: Brennan Toolkit sends it only to Discogs and never shows it.

- In the app, choose **On Discogs: needs your Discogs token** and paste it into
  the box that appears. It's saved in the settings file for next time.
- On the command line, in the same terminal window you'll run `brennan` in, type
  one of these, with your token in place of `yourtoken`:
  - Mac or Linux: `export BRENNAN_DISCOGS_TOKEN=yourtoken`
  - Windows Command Prompt: `set BRENNAN_DISCOGS_TOKEN=yourtoken` (no quotes)
  - Windows PowerShell (its lines start with `PS`):
    `$env:BRENNAN_DISCOGS_TOKEN = "yourtoken"`

  It lasts until you close that window, so set it again in a new one. Then use
  `--lookup=discogs` (with the `=`). If you've saved a token in the app, the
  command line uses that one when `BRENNAN_DISCOGS_TOKEN` isn't set.

**Cover art.** On the command line, looked-up cover art is fetched only with
`--apply` (so it's shown only then: not in the list without `--apply`, nor in
`--json`); the app fetches it when it checks. It's kept in a `Fix covers` folder
in the [settings folder](GLOSSARY.md#settings-folder). The next time you look
albums up, any not used for 30 days are removed (the files they went into have
their own copy). If the album's folder
already has a picture of the cover (such as `cover.jpg` or `folder.jpg`), that's
used instead of one found online. With `--yes`, a looked-up fix only fills in
empty tags: one that would change tags already set is left out, so you see it
first.

**Two fixes for one tag.** If two fixes you said yes to set the same tag
differently, it says so (`1 tag set by two of the changes you chose: the later
one's value is used.`), and the later one's value is used. Looked-up fixes come
after the others.

### More options

**Without being asked.** `--yes` makes every proposed fix without asking, and
with `--undo` puts the run back without asking. It's needed when no one is at the
keyboard (in a script). Don't use it on your library the first time: you won't
see what each fix changes. `--only` works with `--apply` too, so only those kinds of
fix are offered.

**Options together.** `--apply`, `--json`, `--runs` and `--undo` can't be used
together. `--backup` needs `--apply`, and `--yes` needs `--apply` or `--undo`.
Answers can be whole words too (`yes`, `no`, `all`, `stop`; `q` or `quit` also
stop).

**Stopping part way.** If you stop a run with Ctrl-C, the files already changed
stay changed, and the run can be put back like any other. The file being changed
at that moment is either changed or as it was, never half-changed. Stopping while
albums are being looked up (Ctrl-C, or **Stop** in the app) changes nothing: the
list still shows what was found so far, with the rest marked `Not looked up`,
and ends `Lookups stopped: you stopped them, so 12 albums weren't looked up.`

**What's kept.** Only the tags a fix names are changed: every other tag (ratings,
MusicBrainz IDs, sort names, lyrics), the other pictures (an M4A file keeps only
cover pictures, so a new cover replaces the old one), and the sound itself are copied as
they were. The new copy is checked (the sound byte for byte and played
back the same, the tags read back) before it replaces the file, so a file is never
left half-changed. An MP3 with an old-style tag at its end (ID3v1, as many MP3s from around 2000
have) gets a modern tag holding the old tag's title, artist, album, year, track
number, genre and comment as well as the fix, so nothing you had goes missing. The old tag itself keeps its old values: only very old
players read it. A file with a small damaged patch in its sound (most often an
old MP3) isn't harmed either: the fix doesn't touch the sound, and checks that
the new copy plays exactly like the old one, damage included. A file too damaged
to check is left as it was, and the report says `its sound can't be decoded to
check it`. In an AIFF file the tags go in its ID3 tag; an older title kept in the
file's own `NAME` part is left as it was (ffmpeg, and so your JB7 copies, read
the ID3 tag over it). On a Mac or Linux, a file with more than one name (a hard link) isn't
changed, as changing it would part the names. Windows doesn't say, so there it's
changed and the other name keeps the old copy. Putting a run back makes a new copy
too: the tags come back byte for byte, the dates don't.

**Where runs are kept.** In a `Fix log` folder inside the settings folder
(`~/Library/Application Support/Brennan Toolkit` on a Mac, `%AppData%\Brennan
Toolkit` on Windows, `~/.config/Brennan Toolkit` on Linux, or `$XDG_CONFIG_HOME/Brennan Toolkit` if
`XDG_CONFIG_HOME` is set): one folder per run,
named by when it started, holding what each file was before. Backups go into a
folder of the run's own inside the backup folder, by their place in your music
folder.

**For scripts.** `--json` prints the problems, and the fixes proposed
(including ones `--apply` can't make, and without looked-up cover art), as JSON. The command-line reference has
[the details](CLI.md#brennan-fix-folder).

---

[Back to the docs index](README.md)
