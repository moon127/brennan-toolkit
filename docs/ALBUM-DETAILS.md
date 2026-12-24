# Get the right album details on your JB7

Your JB7 shows each album's artist and title, and the name of every track. It
can read them from a small file called `id` in the album's folder, which also
holds the year and genre (the JB7 stores those but doesn't show them or let you
search by them). When
you add albums from Linux, Brennan Toolkit makes that file for you, from the
details stored in your music files (their **tags**).

**On a Mac or Windows PC you can skip this page.** Your JB7 names each album from
your music's tags and the folder and file names Brennan Toolkit makes. To improve
those names, fix the tags in your music (in the Music app or a tag editor) before
you add it. The JB7 can't read an `id` file written from a Mac or PC
([why](HOW-THE-JB7-WORKS.md#why-the-jb7-cant-read-an-id-file-made-on-a-mac-or-pc)),
so Brennan Toolkit doesn't copy one: files you make with `brennan idfile` there
stay with your albums on your computer, and go onto the JB7 only when you add from
Linux.

The rest of this page is for adding albums from **Linux**, where the JB7 should
be able to read the file (not yet tried on a JB7).

This page shows how to get better details when your tags are missing or wrong.
For example, a vinyl recording from VinylStudio may have tracks called
"Track 1", or no year or genre. Brennan Toolkit can look such albums up in
**MusicBrainz**, the free online music database. This page covers:

- making the `id` files ahead of time, on your computer, so you can check them first;
- looking albums up as you add them;
- choosing the right album when there's more than one;
- what to do when an album isn't found, or the wrong one is.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **A Linux computer** to add the albums from. You can make `id` files on any
  computer, but only Linux puts them on the JB7.
- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)), and a
  terminal window. If typing `brennan` doesn't work, see
  [Use the `brennan` command in a terminal](INSTALL.md#use-the-brennan-command-in-a-terminal).
- **An internet connection**, to look albums up in MusicBrainz. You don't need
  an account, and only names are sent (see [Advanced](#what-is-sent-to-musicbrainz)).
  Using the tags works offline.
- **Your albums in folders**, one folder per album: named `Artist/Album` (as the
  Music app does), or `Artist   Album` with three spaces (as VinylStudio does), or
  with the artist and album in the tags. MusicBrainz is searched by artist and
  album name. A release is used by itself only when the name, artist and number of
  tracks all match; otherwise you choose.

**Not sure which to use?** If your albums came from the Music app, iTunes or a
CD-ripping program, their tags are probably good: you don't need this page. If
they're vinyl recordings, or the JB7 shows the wrong names, use MusicBrainz.

**Not sure which way?** Make the `id` files ahead of time (next section): you
see every album's details before anything goes on the JB7, and they're kept with
your albums for next time. Looking albums up as you add them is quicker when you
trust the matches.

## Make the `id` files ahead of time

Each `id` file goes into the album's own folder, beside its tracks, and
`brennan add` copies it to the JB7 with the album, every time you add it from
Linux. From a Mac or Windows PC it stays on your computer and isn't copied. Only
this one small file is added: your tracks, and their tags, aren't changed.

1. See what would be written, without writing anything. Type
   `brennan idfile --source musicbrainz --dry-run` and a space, then drag the
   album's folder from your file manager (such as Files) into the terminal
   window, and press **Enter**. It looks something like this:

   ```
   brennan idfile --source musicbrainz --dry-run "/home/sam/Music/VinylStudio/Dido   No Angel"
   ```

   Try one album first. You can also give an artist's folder or your whole
   library, but you may be asked about many albums. If an album has no single
   match, you're asked to choose, even on a dry run (see
   [Choose the right album](#choose-the-right-album)).

2. Read what comes back. Each album shows the `id` file it would get:

   ```
   Dido   No Angel: would write an id file from MusicBrainz (No Angel, Dido, 1999, Downtempo):
       | Dido / No Angel
       | 1999
       | Downtempo
       | Here With Me
       | Hunter
       | Don't Think of Me
       …
   ```

   Check that the track names are real titles, not `Track 1`. If they aren't,
   the release has a different number of tracks from your album: choose another
   (see [If something goes wrong](#if-something-goes-wrong)).

3. If it looks right, run the same command without `--dry-run`. MusicBrainz is
   asked again and your answers aren't remembered, so choose the same releases as
   before. Each album says `id file written`.

Leave out `--source musicbrainz` to make the files from the tags instead, for
albums whose tags are already right.

## Look albums up as you add them

Add `--id-files musicbrainz` when you add albums:

```
brennan add "/home/sam/Music/VinylStudio" --to /media/sam/JB7STICK --id-files musicbrainz
```

After you say yes to adding, each album is looked up before anything is written.
An album with one clear match is done straight away:

```
Dido   No Angel: id file from MusicBrainz (No Angel, Dido, 1999, Downtempo)
```

Otherwise you're asked to choose (see [Choose the right album](#choose-the-right-album)).
An album that can't be looked up, or where you choose nothing, keeps the details
from its tags, so adding goes on either way. With `--yes`, nothing is asked: an
album without one clear match keeps its tags.

A dry run (`--dry-run`) doesn't look anything up. The details found go onto the
JB7 only, not into the album's folder. To check them first, and keep them for
next time, make the `id` files ahead of time instead.

## Choose the right album

MusicBrainz often lists several releases of one album: the CD, the vinyl, a
remaster, each country's edition. When no single release clearly matches (or you
use `--ask`), you're shown a list:

```
Which release is "No Angel" by Dido (13 tracks)?
   1  No Angel, Dido, 2000, CD, 13 tracks
   2  No Angel, Dido, 1999, CD, 13 tracks
   3  No Angel, Dido, 2001, 12" Vinyl, 12 tracks
   0  None of these
Choose 1 to 3, or 0 for none [1]:
```

Type the number and press **Enter**. The releases with your album's name and
number of tracks come first. Pressing Enter alone takes the number in square
brackets at the end of the question. It shows `[1]` when the first release
matches your album's name and number of tracks, and `[0]` (none of these) when
nothing does.

**Not sure?** Pick one with the same number of tracks as your album: the track
names will then line up with your files. If several have the same number, any of
them will do; the earliest year is usually the original. Don't pick a vinyl
edition just because your copy is vinyl: what counts is the number of tracks.

If you choose **0**, you can search for the artist instead:

```
Search MusicBrainz for an artist, to find "No Angel" by Dido (13 tracks)
Artist [Dido] (Enter to use it, - to stop):
```

Press Enter to search for the name in brackets, type another name, or type `-`
to stop. For a compilation, no name is offered: type one, or press Enter to stop.
Then you choose the artist from a list (for example
`Dido (English singer‐songwriter, GB)`; Enter takes the first), and then the
album from that artist's albums and EPs, oldest first, in the same way as above.
If the artist isn't found, or has no albums, you go straight to the last
question.

If you still choose nothing, `idfile` asks one last question:

```
Nothing chosen for "No Angel" by Dido (13 tracks). Use its own tags instead (with year 1970 and genre Unknown where they have none)? [Y/n]
```

1970 and Unknown just fill any gaps in the tags. Not sure? Press Enter (yes):
you can always delete the `id` file and try again later. Type `n`, and that album
gets no `id` file for now. `add` doesn't ask this: the album gets its tags, as
usual.

When no one is at the keyboard (in a script, or with input redirected), `idfile`
writes the `id` files it can match by itself and lists the rest as
`no id file written: MusicBrainz has no single match`. These aren't errors.
Run `idfile` again in a terminal window to choose for them, or leave them to get
their tags when you add them.

## What success looks like

On the computer, each album says `id file written, from MusicBrainz (…)` (with
`with the year from its tags` when MusicBrainz had none), and the
last line is `Done:`, with the number of files written. Once you've added the
albums from Linux and done [Restore Music](ADD-MUSIC.md#3-load-them-onto-your-jb7)
on the JB7, it should show the artist and album from the `id` file, and each
track's name in order. An `id` file made with `brennan idfile` stays in the
album's folder on your computer, so the next time you add the album, the same
details go with it.

## If something goes wrong

- **The wrong album, or wrong track names, on the JB7**: make the details again,
  then replace the album on the drive and restore it again.
  - If you used `brennan idfile`, delete the file called just `id` (no
    extension, beside the tracks) in the album's folder on your computer. Then
    run `brennan idfile --source musicbrainz --ask` on that folder: `--ask` shows
    the list even when one release matched by itself, so you can choose another.
  - If you used `add --id-files musicbrainz`, no `id` file was kept on your
    computer: make one with `brennan idfile --source musicbrainz --ask` as above.
  - Or correct the `id` file by hand in a text editor: the first line is
    `Artist / Album`, then the year, the genre, and one line per track, in order.
    Keep the year and genre lines even if they're empty, and save it as UTF-8 text.
    Accents and curly quotes are fine: they're made plain for the JB7.
  - Then add the album again with `--existing replace`, for example
    `brennan add "/home/sam/Music/VinylStudio/Dido   No Angel" --to /media/sam/JB7STICK --existing replace`,
    and do Restore Music on the JB7 again.
- **`already has an id file, so it's kept`**: the album has one, from an earlier
  run or a JB7 backup. To make a new one, delete the file called just `id` in the
  album's folder, then run `brennan idfile` again.
- **`already has an id file, but brennan add won't use it`**: the message says
  why. Usually it has the wrong number of lines: the album's tracks have changed
  since it was made, or a line was deleted when it was edited (the empty year and
  genre lines must stay). `add` makes one from the tags instead. Correct it, or
  delete it and make a new one.
- **`has an id file, but holds 2 discs in one folder`**: `add` makes an `id` file
  for each disc from the tags, and doesn't use this one.
- **`no id file written: MusicBrainz has no single match`**: run the command in a
  terminal window, where you can choose, rather than from a script.
- **`MusicBrainz can't be reached`** or **`MusicBrainz is busy`**: the internet
  connection is down, or MusicBrainz has more requests than it can answer. `idfile`
  stops (the files already written are kept), and `add` gives the remaining
  albums their tags. Wait a few minutes and run it again: albums that already
  have an `id` file are skipped.
- **`couldn't look it up on MusicBrainz`**: something else went wrong with that
  album; the others carry on. Run it again later.
- **An album isn't found**: extra words in the album's name, such as
  `(Remastered)` or `[Vinyl]`, can stop a match. Choose **0** and search for the
  artist, then choose from their albums.
- **`holds 2 discs in one folder, which can't share one id file`**: on the JB7,
  each disc is a separate album folder with its own `id` file. Use
  `brennan add --id-files musicbrainz` to look the album up as you add it, and
  each disc gets the right tracks.
- **`is on a JB7 drive`**: `idfile` works on your computer, not on the JB7
  drive. Make the `id` files in your music library, then add the albums.
- **Names show `?`**: the JB7 shows plain letters only, so letters such as `é`
  become `e`, and others that can't be spelled in plain letters become `?`.
  Where MusicBrainz has a name only in such letters (a Japanese artist, say), the
  album's own name from its tags is used instead.

## Advanced

### How an album is matched

MusicBrainz is searched for the album's title and artist. The title is searched
as a whole phrase, and the first 25 results are looked at. A release is used
without asking when:

- its title and artist are the same as the album's (ignoring case, spacing, curly
  quotes and dashes, and other ways of writing the same letter; a compilation
  matches a release credited to Various Artists), and
- it has the same number of tracks: in total, or disc by disc for a multi-disc
  album, or that disc's own for a folder that is one disc of a set (`… CD2`).
  Tracks that can't go onto the JB7 (copy-protected ones, say) still count, so
  each track still gets its own title.

The match must be the only one, or several that are all editions of one album
with the same tracks. In that case the earliest is used. `--ask` shows the list
anyway.

An album with no artist or title in its tags or folder names (shown as
`Unknown Artist` or `Unknown Album`) is never matched without asking. Only names
and track counts are used: MusicBrainz IDs already in your tags (from MusicBrainz
Picard, say), CD disc IDs, barcodes and audio fingerprints aren't.

### Where each detail comes from

| Line | From MusicBrainz | From the tags |
|---|---|---|
| Artist and album | The release's artist and title; `Various` for a compilation | The album artist and album, or the folder names |
| Year | The year the album first came out, else this release's, else your files' year | The first track with a year |
| Genre | The genre with the most votes, from MusicBrainz's genres for the album, then the tags MusicBrainz users gave it, else your files' genre; non-genres such as "compilation" or "live", and names that aren't plain letters, are skipped | The first track with a genre |
| Tracks | The release's track titles (`Track Artist / Title` on a compilation) | Each track's title, or its file name |

If neither has a year or genre, that line is left empty, as the JB7 itself does.

If the release you choose has a different number of tracks from your album, the
artist, album, year and genre still come from MusicBrainz, but the track names
come from your files, so each line still names the right track. The same goes
for a folder holding several discs' tracks whose numbers start again on each
disc, as the order across the discs isn't known.

### What is sent to MusicBrainz

Only names and MusicBrainz's own IDs: the album's title and artist, any artist
name you type, the MusicBrainz IDs of the artist and release used, and Brennan
Toolkit's name, version and web page. Nothing else about your files leaves your
computer, and no account is needed.

### Using MusicBrainz politely

Brennan Toolkit asks MusicBrainz a little less than once a second, as MusicBrainz
asks of every program, and says who it is when it does. When MusicBrainz is busy,
it waits and tries again, up to about 45 seconds in all, before giving up. Each
album usually takes two requests, so looking up a large library takes a few
seconds an album.

All the options are in the [command-line reference](CLI.md#brennan-idfile-folder).

---

[Back to the documentation index](README.md)
