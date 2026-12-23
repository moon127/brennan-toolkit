# Get the right album details on your JB7

Your JB7 shows each album's artist, title, year and genre, and the name of every
track. It reads them from a small file called `id` in the album's folder. Brennan
Toolkit makes that file for you each time you add an album, from the details
stored in your music files (their **tags**).

This page shows how to get better details when your tags are missing or wrong.
For example, a vinyl recording from VinylStudio may have tracks called
"Track 1" or no year or genre. In that case Brennan Toolkit can look the album up
in **MusicBrainz**, the free online music database. It covers this:

- looking albums up as you add them;
- making the `id` files ahead of time, on your computer, so you can check them first;
- what to do when an album isn't found, or the wrong one is.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer, and a terminal window. If typing
  `brennan` doesn't work, see
  [Check your music library](CHECK-YOUR-LIBRARY.md#check-a-folder).
- **An internet connection**, to look albums up in MusicBrainz. Using the tags
  works offline.
- **Your albums in folders**, with the artist and album name in the folder names
  or the tags, so they can be found. MusicBrainz is searched by artist and album
  name, and an album matches when it has the same number of tracks.

**Not sure which to use?** If your albums came from the Music app, iTunes or a
CD-ripping program, their tags are probably good: you don't need this page. If
they're vinyl recordings, or the JB7 shows the wrong names, use MusicBrainz.

## Look albums up as you add them

Add `--id-files musicbrainz` when you add albums:

```
brennan add "/Users/sam/Music/VinylStudio" --to /Volumes/JB7STICK --id-files musicbrainz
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

The details found this way go onto the JB7 only. To keep them on your computer
too, so the same details go with the album every time you add it, make the `id`
files ahead of time instead.

## Make the `id` files ahead of time

To check the details before they go on the JB7, make the `id` files on your
computer first. Each goes into the album's own folder, next to its tracks, and
`brennan add` copies it to the JB7 with the album, every time you add it.

1. See what would be written, without writing anything:

   ```
   brennan idfile --source musicbrainz --dry-run "/Users/sam/Music/VinylStudio/Dido   No Angel"
   ```

   You can give one album's folder, an artist's folder or your whole library.
   On Windows, the path looks like `C:\Users\sam\Music\VinylStudio`.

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

3. If it looks right, run the same command without `--dry-run`. Each album says
   `id file written`.

Leave out `--source musicbrainz` to make the files from the tags instead.

## Choose the right album

MusicBrainz often lists several releases of one album: the CD, the vinyl, a
remaster, each country's edition. When more than one could be yours, you're
shown a list:

```
Which release is "No Angel" by Dido (13 tracks)?
   1  No Angel, Dido, 2000, CD, 13 tracks
   2  No Angel, Dido, 1999, CD, 13 tracks
   3  No Angel, Dido, 2001, 12" Vinyl, 12 tracks
   0  None of these
Choose 1 to 3, or 0 for none [1]:
```

Type the number and press Enter. The releases with your album's name and
number of tracks come first. Pressing Enter alone takes the number in brackets:
`[1]` when the first one fits your album, or `[0]`, none, when nothing does. Not sure? Pick one with the same number of tracks as
your album: the track names will line up with your files.

If you choose **0**, you can search for the artist, then choose from their
albums. Press Enter to search for the name shown, type another name, or type `-`
to stop.

If you still choose nothing, `idfile` asks whether to use the album's own tags
instead, with year 1970 and genre Unknown where the tags have none. Say no, and it
writes nothing for that album. `add` doesn't ask: the album gets its tags, as
usual.

When no one is at the keyboard (in a script, say), an album without one clear
match is skipped by `idfile`, and gets its tags when you `add` it.

## What success looks like

Once the album is restored on the JB7, it shows the artist, album, year and genre
from the `id` file, and each track's name in order. An `id` file made with
`brennan idfile` stays in the album's folder on your computer, so the next time
you add the album, the same details go with it.

## If something goes wrong

- **`already has an id file, so it's kept`**: the album has one, from an earlier
  run or a JB7 backup. To make a new one, delete the file called `id` in the
  album's folder, then run `brennan idfile` again.
- **The wrong album, or wrong track names, on the JB7**: delete the album's `id`
  file on your computer, make it again choosing another release, then add the
  album again with `--existing replace`.
- **`no id file written: MusicBrainz has no single match`**: run the command in a
  terminal window, where you can choose, rather than from a script.
- **`MusicBrainz can't be reached`** or **`MusicBrainz is busy`**: the internet
  connection is down, or MusicBrainz has more requests than it can answer. `idfile`
  stops (the files already written are kept), and `add` gives the remaining
  albums their tags. Wait a few minutes and run it again: albums that already
  have an `id` file are skipped.
- **`couldn't look it up on MusicBrainz`**: something else went wrong with that
  album; the others carry on. Run it again later.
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

MusicBrainz is searched for the album's title and artist. A release is used without asking when:

- its title and artist are the same as the album's (ignoring case, spacing and
  curly quotes; a compilation matches Various Artists), and
- it has the same number of tracks: in total, or disc by disc for a multi-disc
  album, or that disc's own for a folder that is one disc of a set (`… CD2`).
  Tracks that can't go onto the JB7 (copy-protected ones, say) still count, so
  each track still gets its own title.

An album with no artist or title in its tags or folder names (shown as
`Unknown Artist` or `Unknown Album`) is never matched without asking.

The match must be the only one, or several that are all editions of one album
with the same tracks. In that case the earliest is used.

### Where each detail comes from

| Line | From MusicBrainz | From the tags |
|---|---|---|
| Artist and album | The release's artist and title; `Various` for a compilation | The album artist and album, or the folder names |
| Year | The year the album first came out, else this release's | The first track with a year |
| Genre | The genre with the most votes, from the album's curated genres, then its tags; non-genres such as "compilation" or "live", and names that aren't plain letters, are skipped | The first track with a genre |
| Tracks | The release's track titles (`Track Artist / Title` on a compilation) | Each track's title, or its file name |

If the release you choose has a different number of tracks from your album, the
artist, album, year and genre still come from MusicBrainz, but the track names
come from your files, so each line still names the right track. The same goes
for a folder holding several discs' tracks whose numbers start again on each
disc, as the order across the discs isn't known.

### Using MusicBrainz politely

Brennan Toolkit asks MusicBrainz at most once a second, as MusicBrainz asks of
every program, and says who it is when it does. When MusicBrainz is busy, it waits
and tries again a few times, about half a minute in all, before giving up. Each
album takes at least two requests, so looking up a large library takes a few
seconds an album.

All the options are in the [command-line reference](CLI.md#brennan-idfile-folder).

---

[Back to the documentation index](README.md)
