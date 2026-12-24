# Put music on your B2, B3, B3+ or BB1

This page shows you how to put albums from your computer onto a USB drive, ready
for a Brennan B2, B3, B3+ or BB1 to import. Brennan Toolkit writes each album in
the folder layout these players make themselves when they export their music, and
names each track with its number so it plays in the right order. Then the
player's USB import copies the albums onto its own disk.

> **Not yet tried on one of these players.** Brennan Toolkit follows Brennan's
> own guides to the USB import, but it hasn't been tested on a real player yet.
> Try one album first, as below, before adding the rest. For now this is done
> from the command line: the app still adds to a JB7 only.

Adding only reads the music on your computer: it never changes, moves or deletes
it. Everything it writes goes onto the USB drive.

These players play **FLAC**, **MP3**, **WAV** and **M4A** (the Music app's and
iTunes' AAC and Apple Lossless files). Brennan Toolkit handles the rest:

- FLAC, MP3, M4A and CD-quality WAV files are copied as they are. (A WAV with
  tags in it is rewritten without them, with the sound unchanged.)
- Other [lossless](GLOSSARY.md) music (AIFF, WavPack, Monkey's Audio, WMA
  Lossless, WAV that isn't CD quality) becomes FLAC, with the sound exactly the
  same.
- Ogg, Opus and WMA files become MP3, at the best quality (320k).
- Copy-protected tracks can't be converted, so they're left out
  ([why](CHECK-YOUR-LIBRARY.md#deal-with-copy-protected-tracks)).

Not sure what to choose? You don't need to choose anything: these are the
defaults.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **Brennan Toolkit** on your computer, with the `brennan` command set up
  ([how to install it](INSTALL.md#use-the-brennan-command-in-a-terminal)).
- **A USB drive of 2 TB or less, formatted as FAT32** with the Master Boot
  Record (MBR) scheme, with room for your albums. (On a Mac, Disk Utility asks
  for the scheme when you erase the whole drive.) An empty one is
  best. Use a different drive from any JB7 backup: Brennan advise against mixing
  the two, and Brennan Toolkit won't start a `b2Export` folder on a drive that
  holds one. A drive your player has already exported its music to is fine:
  your albums go beside the player's, which are left as they are. FAT16 drives
  work too. To check or
  format a drive, see
  [Check the drive is FAT32](PREPARE-A-DRIVE.md#1-check-the-drive-is-fat32) (the
  rest of that page is for the JB7); your player can also format a drive itself.
- **The albums you want to add**, in a folder on your computer: one album's
  folder, an artist's folder, or your whole library.

## Try one album first

1. Plug the USB drive into your computer, and find its name: on a Mac it's in
   `/Volumes` (such as `/Volumes/STICK`); on Windows it's a letter (such as
   `E:\`); on Linux it's usually in `/media/` followed by your user name.
2. See what would be written, without writing anything. In a terminal, type
   `brennan add` and a space, then drag the album's folder from Finder (or File
   Explorer) into the terminal window, which types its path for you. Then type
   ` --to`, the drive, and ` --device b2 --dry-run`, and press Enter. It looks
   like this on a Mac:

   ```
   brennan add "/Users/sam/Music/Dido/No Angel" --to /Volumes/STICK --device b2 --dry-run
   ```

   and like this on Windows:

   ```
   brennan add "C:\Users\sam\Music\Dido\No Angel" --to E:\ --device b2 --dry-run
   ```

   A path with spaces in it needs quotes; dragging adds them for you. Use
   `--device b2` whichever of the four players you have (`b3`, `b3+` and `bb1`
   work too). If your Mac asks whether Terminal may access files on a removable
   volume, click **Allow**.

   It lists the album as it will go onto the drive, `Dido/No Angel`, and what
   will be converted.
3. Run the same command without `--dry-run`, and add `--eject` so the drive is
   ready to unplug at the end. It shows the plan again and asks before writing:
   type `y` and press Enter.
4. When it says `Ejected: you can unplug the drive.`, plug the drive into your
   player: into **USB C** on a B2, or **USB A** on a B3 or BB1.
5. On the player, import the music. Choose **Import** or **Browse**, not
   **Restore**, which is for JB7 backups.
   - On a B2: **USB Functions > Import USB C**.
   - On a B3 or BB1: **USB Functions > Browse USB A**, turn the knob to the
     drive's `b2Export` folder, then press **Next** to start the import.

**It worked if** the album appears on the player under its artist, with the
tracks in order and their names right. Then add the rest of your albums the same
way, with your library's folder in place of the album's. Leave the first album on
the drive: albums already there are left as they are (the plan lists them under
`Already on the drive`), and the player skips albums it already has.

Please tell us how it went, whether it worked or not, by
[opening an issue](https://github.com/moon127/brennan-toolkit/issues): say which
player you have. It helps everyone with one.

## If something goes wrong

- **The album doesn't appear on the player.** Check the drive is FAT32, and that
  it has a `b2Export` folder at its top with `music` inside it. If it does,
  please [tell us](https://github.com/moon127/brennan-toolkit/issues), with your
  player's name: it's the first thing a real player will show us.
- **`add` says the drive holds a JB7 backup.** It has a `hardfi` folder. Use
  another drive for your player.
- **`add` says that's a folder on the drive, not the drive itself.** Give the
  drive's own name or letter after `--to`, as in step 1, not a folder on it.
- **A hi-res album won't play.** FLAC and M4A files are copied as they are,
  whatever their quality (24-bit, 96 or 192 kHz). If your player won't play one,
  add it again with `--as mp3 --existing replace`, then delete the album on the
  player and import again.
- **Adding stopped part-way** (you pressed Ctrl-C, or the drive was unplugged).
  The album it was writing isn't in `b2Export/music` yet, so the player won't
  import half of it. Run the same command again: it carries on with the albums
  that aren't there.
- **Something's wrong with everything you added.** Nothing on the player changes
  until you import. If the drive was empty before, delete its `b2Export` folder
  on your computer, and the drive is as it was. If it held an export from your
  player, delete only the album folders you added, inside `b2Export/music`, so
  you keep the player's own.

## Change an album that's already on the player

The player's import copies only what it hasn't got yet, going by the folder and
file names. So if you change an album (fix its tags, or add it as MP3 instead of
FLAC) and import again, the player keeps its old copy, or ends up with two.

1. On the player, delete the album.
2. On your computer, add the album again with `--existing replace`, which writes
   the new copy in place of the old one on the drive.
3. Import on the player again.

## Advanced

**What's on the drive.** Albums go in `b2Export/music`, one folder for the
artist and one inside it for the album:

```
b2Export/music/Dido/No Angel/01 Here With Me.flac
b2Export/music/Various Artists/Now 1/01 Dido - White Flag.mp3
b2Export/music/The Beatles/The Beatles (Disc 2)/01 Birthday.flac
```

- A compilation goes under `Various Artists`, and each track's name carries its
  artist, as the player reads names, not tags.
- Each disc of a multi-disc album gets its own folder.
- Tracks are numbered 01, 02 and so on in play order, even where the tags skip
  a number (001 on for a disc of 100 tracks or more).
- Names are kept to 175 characters, Brennan's limit. Characters a FAT drive
  can't hold (such as `/`, `?` and `:`) are left out; accents and `_` are kept.
- Brennan Toolkit makes the `b2Export` and `music` folders when it writes the
  first album.
- A `--suffix` is added to the album's folder name, so the player shows it as
  part of the album's name.

**Formats.** `--as` says what tracks become:

- `best`, the default, as described at the top of this page. 32-bit and
  floating-point WAVs can't be kept exactly as FLAC, so they become CD-quality
  WAV.
- `mp3` makes everything MP3 except MP3s, to save space on a small drive.
- `auto` and `wav` keep FLAC, MP3 and M4A as they are, like `best`, but make
  the rest MP3 (`auto`) or CD-quality WAV (`wav`).

**Options that are for the JB7 only.** `--pause` and `--id-files` are refused
with `--device b2`. `--numbered` changes nothing, as tracks are always numbered.

**Ejecting later.** `brennan eject DRIVE --device b2` tidies away the hidden
files your computer leaves on the drive, and ejects it.

Every detail is in the
[command-line reference](CLI.md#for-a-b2-b3-b3-or-bb1).

---

[Back to the docs index](README.md)
