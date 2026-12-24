# Find and fix mistakes in your music's tags

Your JB7 shows the artist, album and track names stored inside your music files
(their **tags**). Over the years a library collects mistakes: an album marked as a
compilation when it's one artist's, so it's filed under "Various Artists"; an
artist spelt two ways, so their albums are split; missing track numbers, so the
play order is a guess. Every device you copy to repeats them.

This page shows you how to have Brennan Toolkit find those mistakes, album by
album, with why each one looks wrong. On its own it only reads your files. For
many of the mistakes it can also propose a fix and, if you say yes, make it for
you in FLAC and MP3 files, with a way to put everything back. Or you fix the tags
in the program you keep your music in. Either way, you then add the albums again.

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
  an Apple Music or iTunes library, a VinylStudio export, or any folder of albums.
- **A way to change tags**, for the fixes Brennan Toolkit can't make: the Music
  app or iTunes, or a [tag editor](GLOSSARY.md) such as Mp3tag (Windows, Mac) or
  Kid3 (Mac, Windows, Linux).
- **To have fixes made for you** (optional): FLAC or MP3 files in a folder you
  look after yourself, not the Music app's or iTunes's folder.

## Fix your music with the app

Open Brennan Toolkit and click **Fix my music**. The screen has three parts:

![The Fix my music screen: your music folder, looking albums up, and the backup folder](images/app-fix.png)

1. **Your music**: click **Choose…** and pick your music folder (or one album's
   or one artist's folder, to try it out).
2. **Look albums up online**: leave it at **No: just check the tags
   (recommended)** the first time. Looking up asks MusicBrainz or Discogs about
   each album with a problem that has FLAC or MP3 files, which takes up to about
   7 seconds an album (the app fetches looked-up cover art then too)
   ([Advanced](#advanced)). For Discogs, paste your Discogs token into the box
   that appears.
3. **Backup**: click **Choose…** and pick a new, empty folder on another drive
   (or one outside your music folder). Before a file is changed, a copy of it as
   it was goes there. It's optional: you can put the changes back without it.
   **No backup** clears it. Leave **Advanced** (where ffmpeg is) alone.

Click **Check my music**. Brennan Toolkit reads the folder (the bar at the top
counts its files), then lists each album with a likely mistake, why, and any fix
it proposes, as in [Read the list](#read-the-list). Nothing has been changed yet.

- **Review the fixes** at the bottom right: there are fixes it can make. Click
  it to choose which.
- **Done**: there's nothing it can change here. Either nothing looks wrong, or
  the end of the list says why the fixes can't be made (for example
  `3 files can't be changed here: …` for M4A files, or that this is the Music
  app's own folder). Fix those tags in the program you keep your music in.

### Choose the fixes to make

![The review: a whole kind of fix ticked at once, and one fix with its two changes](images/app-fix-review.png)

Only fixes it can make (in FLAC and MP3 files) are listed, and nothing is ticked
at first. Each fix shows the album's folder, what the fix does, and a box for each
tag it changes, with that tag's changes beside it (for titles and track numbers,
the first three, then how many more): the left of the arrow is what the tag says
now, the right is what it will say, and `(none)` means the tag is removed.

- Tick a fix to make it. Its tag boxes start ticked: untick one to leave that
  tag alone. A fix marked *This changes tags that are set already* replaces tags
  you have: check each line. A
  cover art line says which picture: one from the album's folder, by name, or
  the one found online.
- **Tick a whole kind at once** ticks every fix of one kind, for example every
  album marked as a compilation that's really one artist's.
- Read each fix before you tick it. A fix that guesses from file names, or from
  your other albums, can be wrong. **Not sure?** Tick only the ones you're sure
  of. You can check again later.

**Back** goes to the Fix my music screen, where **Review the fixes** brings you
back with your ticks as they were. The bottom of the screen counts the files to
change. Click **Make the changes…**, read what it says, and click **Make the
changes** again. (If the backup folder can't be used, it says why first, and your
ticks are kept: choose another one.) Each file
is listed if it can't be changed, and at the end:

- **Finished.** and `Changed 14 files in 1 album.`: that's success.
- **Finished, but some files couldn't be changed**: the list says which, and why.
  They're as they were; the rest are changed.

Click **Done** to go back, then add the fixed albums to your JB7 again, as in
[Read the list](#read-the-list).

To stop part way, click **Stop**. The files already changed stay changed, and the
file being changed is either finished or left as it was.

### Put the changes back in the app

Click **Put back a run…** on the Fix my music screen. Each run is listed, newest
first, with when it was, the folder (the end of its name, if it's long), and how
many files it changed. Choose one
and click **Put it back**. Each file's tags go back to how they were before that
run, and it says `Put back 14 files.` when it's done. See
[Put the changes back](#put-the-changes-back) for what can stop a file being put
back.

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
| **No cover art** | No track has a picture inside it. The Music app keeps cover art in its own database, so it may still show art that isn't in the files, and other players won't see it | The JB7 doesn't show cover art, so this can wait. To have it in other players, add the art to the tracks (in the Music app, on the **Artwork** tab) |

A partial album (a few songs from it) isn't reported for its gaps: that's
normal, not a mistake.

Under an album, a `Proposed:` line is a fix Brennan Toolkit can make for you:
see [Have the fixes made for you](#have-the-fixes-made-for-you).

**Success** is a shorter list next time, until it says nothing looks wrong. When
you've fixed some albums, add those albums to your JB7 again, then do Restore
Music on the JB7:

- If you fixed track numbers or titles, set **Albums already there** to
  **Replace them with the new copy** (`--existing replace` on the command line; see
  [how](ADD-MUSIC.md#replace-albums-already-on-the-drive)).
- If you changed an album's artist, or unticked **Compilation**, its folder on
  the drive gets a new name (`Simon & Garfunkel   Greatest Hits` instead of
  `Various   Greatest Hits`), so it goes on as a new album. Delete the old copy
  from the drive, and from the JB7.

### Have the fixes made for you

**Is your music in the Music app or iTunes?** Then skip this section: make the
fixes in the Music app (select the tracks, then **Get Info**). The Music app keeps
its own copy of the tags, so changing the files behind its back would leave it
showing the old ones. This section is for FLAC and MP3 files in a folder you look
after yourself, such as a VinylStudio export or a folder of downloads. Not sure
which formats you have? [Check your music library](CHECK-YOUR-LIBRARY.md) lists
them, or look at the end of the file names (`.flac`, `.mp3`).

For FLAC and MP3 files, Brennan Toolkit can make the proposed fixes itself. It
changes only the tags: the sound is copied exactly, and checked, before the new
file takes the old one's place. Every run is written down, so you can
[put it back](#put-the-changes-back).

1. Type `brennan fix --apply --backup ` (with a space at the end).
2. Make a new, empty folder for the backup copies (for example **Before fix** on
   a USB drive or another disk), drag it into the terminal, then type a space.
   **Not sure?** Use a new folder on another drive. It mustn't be inside your
   music folder, and it needs room for a copy of every album being changed. Each
   run gets its own folder inside it, named by the date and time.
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

The backup is optional, but recommended the first time: you can put a run back
without it, because Brennan Toolkit keeps a note of every tag it changed. The
backup is a second safety net, a full copy of each file as it was. To skip it,
leave out `--backup` and its folder: `brennan fix --apply "/Users/sam/Music/My albums"`.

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

Then add those albums to your JB7 again, as
[above](#read-the-list).

Some files can't be changed here, and are said so before you're asked:

- **M4A files** (from the Music app or iTunes): change them in the Music app.
- **WAV files**: they have no standard tags. Convert them to FLAC first
  ([how](SHRINK-YOUR-LIBRARY.md)).
- **Other kinds** (AIFF, Ogg and others), copy-protected tracks, and files named
  FLAC or MP3 that are really something else: change them in a tag editor.

A folder on a JB7 drive isn't changed at all: fix the tags on your computer, then
add the albums again.

Your music file is replaced by a corrected copy, so a few things about the file
itself (not the music) aren't kept: the dates it was created and last changed (so
backup and sync programs will see it as changed), and any extended attributes,
such as coloured Finder tags and Finder comments on a Mac. Its permissions, the
sound and all the other tags are kept.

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
and paste it, rather than typing the name. Or use the run's number in the list,
`brennan fix --undo 1`, but check it first with `--runs`: number 1 is always the
newest run.

Putting back finds the files where they were: if you've moved or renamed the
folder since, move it back first. A file whose tags were changed again since (by
you, or another program) is left alone, and said so: putting it back would undo
that change too. The backup copies aren't used or removed: delete them when
you're happy.

## If something goes wrong

- **`… is on a JB7 drive, and fix doesn't change the tags there`**: changing a
  file on the drive would change the order the JB7 plays the album in. Fix the
  tags on your computer, then add the albums again.
- **`… looks like the Music app's (or iTunes's) own folder`**: fix those tags in
  the Music app (select the tracks, then **Get Info**).
- **`… files can't be changed here: …`**: the reason follows. See the list in
  [Have the fixes made for you](#have-the-fixes-made-for-you).
- **`couldn't change …: …`**: the reason follows, for example it has two
  different artist tags and only one can be set, or the new copy failed its check.
  Fix it in a tag editor. The other files are still changed as you asked, and at
  the end it says how many couldn't be: that's all the error means.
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
- **`add --yes to make the proposed changes without being asked`**: there's no
  keyboard to answer at (a script, or input piped in). Run it in a terminal, or
  add `--yes` to make every proposed fix.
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

**Look albums up online.** `--lookup` also looks up each album with problems
on MusicBrainz, a free online music database, and proposes its tags from the
release that fits: the year, titles, track numbers, cover art and more. A release
is used only when it's surely the same album: the same title and artist, the same
number of tracks on each disc, and every track whose length both know (at
least half of them) the same length to within 3 seconds. Up to 5 releases are
tried, and the first that fits is used. Otherwise the list says what was found
and why it wasn't used. Each album takes up to about 7 seconds, as MusicBrainz
asks for no more than one question a second, so try it first on one album: drag
in a single album's folder instead of your whole music folder. `--only` limits
it to some kinds of problem: only albums with those problems are looked up, and
only their tags are changed (`--only no-year` sets only the year). For example:

```
brennan fix --lookup --only no-year "/Users/sam/Music/My albums"
```

`--lookup=discogs` looks up on Discogs instead, which knows more vinyl
pressings. It needs your Discogs personal access token: make one in your Discogs
account under **Settings → Developers**, then set it before running `brennan`:
`export BRENNAN_DISCOGS_TOKEN=yourtoken` on a Mac or Linux;
`set BRENNAN_DISCOGS_TOKEN=yourtoken` in Command Prompt on Windows (no quotes);
or `$env:BRENNAN_DISCOGS_TOKEN = "yourtoken"` in PowerShell. If you've pasted
your token into the app, the command line uses that one when
`BRENNAN_DISCOGS_TOKEN` isn't set. The token is sent only to Discogs, and never
shown. On the command line, looked-up cover art is fetched only with
`--apply` (so it's shown only then: not in the list without `--apply`, nor in
`--json`), and kept in a `Fix covers` folder in the settings folder. A looked-up
fix can replace cover art already in the files: read it before you say yes. A folder
picture of the album's own is used before a looked-up one. With `--yes`, a
looked-up fix only fills in empty tags: one that would change tags already set is
left out, so you see it first.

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
at that moment is either changed or as it was, never half-changed.

**What's kept.** Only the tags a fix names are changed: every other tag (ratings,
MusicBrainz IDs, sort names, lyrics), the other pictures, and the sound itself are
copied as they were. The new copy is checked (the sound byte for byte and played
back the same, the tags read back) before it replaces the file, so a file is never
left half-changed. An MP3's old ID3v1 tag, which only very old players read, isn't
updated. On a Mac or Linux, a file with more than one name (a hard link) isn't
changed, as changing it would part the names. Windows doesn't say, so there it's
changed and the other name keeps the old copy. Putting a run back makes a new copy
too: the tags come back byte for byte, the dates don't.

**Where runs are kept.** In a `Fix log` folder inside the settings folder
(`~/Library/Application Support/Brennan Toolkit` on a Mac, `%AppData%\Brennan
Toolkit` on Windows, `~/.config/Brennan Toolkit` on Linux, or under `$XDG_CONFIG_HOME` if that's set): one folder per run,
named by when it started, holding what each file was before. Backups go into a
folder of the run's own inside the backup folder, by their place in your music
folder.

**For scripts.** `--json` prints the problems, and the fixes proposed
(including ones `--apply` can't make, and without looked-up cover art), as JSON. The command-line reference has
[the details](CLI.md#brennan-fix-folder).

---

[Back to the docs index](README.md)
