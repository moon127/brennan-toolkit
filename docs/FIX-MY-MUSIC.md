# Find mistakes in your music's tags

Your JB7 shows the artist, album and track names stored inside your music files
(their **tags**). Over the years a library collects mistakes: an album marked as a
compilation when it's one artist's, so it's filed under "Various Artists"; an
artist spelt two ways, so their albums are split; missing track numbers, so the
play order is a guess. Every device you copy to repeats them.

This page shows you how to have Brennan Toolkit find those mistakes, album by
album, with why each one looks wrong. It only reads your files: it changes
nothing. You then fix the tags in the program you keep your music in, once, and
add the albums again.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)).
- **A terminal window**: finding mistakes is done with the `brennan` command for
  now.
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
- **A way to change tags**, for the fixes: the Music app or iTunes, or a
  [tag editor](GLOSSARY.md) such as Mp3tag (Windows, Mac) or Kid3 (Mac, Windows,
  Linux).

## Find the mistakes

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

## Read the list

Each album with something to look at is listed with its folder, then one line
per problem:

```
Various Artists – Greatest Hits
  Compilations/Greatest Hits
  - Marked as a compilation, but one artist's: it's marked "part of a compilation", but every track is by Simon & Garfunkel, so it's filed under Various Artists instead of the artist
  - No year: none of its tracks has a year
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

## If something goes wrong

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

**For scripts.** `--json` prints the problems as JSON. The command-line
reference has [the details](CLI.md#brennan-fix-folder).

---

[Back to the docs index](README.md)
