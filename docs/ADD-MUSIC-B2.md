# Put music on your B2, B3, B3+ or BB1

This page shows you how to put albums from your computer onto a USB drive, ready
for a Brennan B2, B3, B3+ or BB1 to import. Brennan Toolkit writes each album in
the folder layout these players make themselves when they export their music, and
names each track with its number so it plays in the right order. Then the
player's USB import copies the albums onto its own disk. No USB drive? You can
also [add albums over your network](#add-albums-over-your-network), straight onto
the player.

> **Tested on a BB1** (with its May 2026 software). A BB1 imported albums from
> Brennan Toolkit with their covers, track order and names. The B2, B3 and B3+
> run the same software but haven't been tried yet: on one of those,
> [try one album first](#try-one-album-first) before adding the rest.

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

- **Brennan Toolkit** on your computer ([how to install it](INSTALL.md)). To use
  the command line instead of the app, set up the `brennan` command too
  ([how](INSTALL.md#use-the-brennan-command-in-a-terminal)).
- **A USB drive of 2 TB or less, formatted as FAT32**, with room for your
  albums. An empty one is best. Not sure? Let your player format it, or see
  [Check the drive is FAT32](PREPARE-A-DRIVE.md#1-check-the-drive-is-fat32) (the
  rest of that page is for the JB7). More about drives is under
  [Advanced](#advanced).
- **Not the drive you keep a JB7 backup on.** Brennan advise against mixing the
  two, so use another drive.
- **The albums you want to add**, in a folder on your computer: one album's
  folder, an artist's folder, or your whole library.

## Try one album first

### 1. Plug the drive into your computer

Plug the USB drive in. On a Mac it shows in Finder's sidebar; on Windows it gets
a letter (such as `E:`).

### 2. Add one album with the app

Open Brennan Toolkit and click the **Add music** button (it says *JB7* until
you choose your player, then **Add music to my B2, B3, B3+ or BB1**).

![The Add music screen with a B2, B3, B3+ or BB1 chosen as the player](images/app-add-b2.png)

1. **Your player**, at the top: choose **Brennan B2, B3, B3+ or BB1: USB drive
   (tested on the BB1)**. The app remembers it for next time.
2. **1. Your music**: click **Choose…** and select the folder your albums are
   in. The app reads it and lists its albums on the right (if it doesn't, click
   **Look at the music**). Leave **Its folders are** as **Work it out for me**.
3. **2. Albums**: click **Select none**, then tick one album.
4. **3. Options**: not sure? Leave them as they are. **Tracks become** is
   **Best sound**, which keeps lossless music lossless. The app remembers
   options from earlier runs, so check that **Albums already there** says
   **Leave them as they are (recommended)** and **Folder name ending** is empty.
   Under **Advanced** there's only the ffmpeg folder for these players: the
   JB7's pause and numbering options aren't needed.
5. **4. Your player's drive**: click **Choose…** and pick the USB drive itself
   (on a Mac, in **Locations**).
6. Leave **Eject the drive when done** ticked, and click **Add to my player**.
   The app lists what it will add, and asks: click **Yes**.

When it says `Ejected: you can unplug the drive.`, unplug the drive.

### Or: use the command line

In a terminal, type `brennan add` and a space, then drag the album's folder from
Finder (or File Explorer) into the terminal window, which types its path for
you. Then type ` --to`, the drive, and ` --device b2 --dry-run`, and press Enter.
It looks like this on a Mac:

```
brennan add "/Users/sam/Music/Dido/No Angel" --to /Volumes/STICK --device b2 --dry-run
```

and like this on Windows:

```
brennan add "C:\Users\sam\Music\Dido\No Angel" --to E:\ --device b2 --dry-run
```

A path with spaces in it needs quotes; dragging adds them for you. On Linux, the
drive is usually in `/media/` followed by your user name. Use `--device b2`
whichever of the four players you have (`b3`, `b3+` and `bb1` work too). If your
Mac asks whether Terminal may access files on a removable volume, click
**Allow**.

It lists the album as it will go onto the drive, `Dido/No Angel`, and what will
be converted, without writing anything. Then run the same command without
`--dry-run`, and add `--eject` so the drive is ready to unplug at the end. It
asks before writing: type `y` and press Enter.

### 3. Import it on the player

1. Plug the drive into your player: into **USB C** on a B2, or **USB A** on a B3
   or BB1.
2. Import the music. Choose **Import** or **Browse**, not **Restore**, which is
   for JB7 backups.
   - On a B2: **USB Functions > Import USB C**.
   - On a B3 or BB1: **USB Functions > Browse USB A**, turn the knob to the
     drive's `b2Export` folder (it's called that on all these players), then
     press **Next** to start the import.

**It worked if** the album appears on the player under its artist, with the
tracks in order and their names right. Then add the rest of your albums the same
way: in the app, tick them all; on the command line, give your library's folder
in place of the album's. Leave the first album on
the drive: albums already there are left as they are (the list of what will be
added shows them under `Already on the drive`), and the player skips albums it already has.

Please tell us how it went, whether it worked or not, by
[opening an issue](https://github.com/moon127/brennan-toolkit/issues): say which
player you have. It helps everyone with one.

## Add albums over your network

> **New, and not yet tried on a player.** Adding over the network follows what
> a BB1 showed when albums were copied to it this way, but Brennan Toolkit hasn't
> yet been run against a real player like this. Add one album first, and check it
> on the player before adding the rest.

Your player can share its music folder on your home network, so Brennan Toolkit
can write albums straight onto it, with no USB drive and no import. Copying
over a home network can be slow, and the player's screen responds slowly while
albums are being copied.

**Before you start:**

- the player and your computer on the same network (the player on Wi-Fi or a
  network cable);
- the player's network address, a number such as `192.168.1.50`. A BB1 shows
  it at the bottom left of its display. On another player, your router's list of
  connected devices shows it.

1. **Turn on the player's NAS mode**: on the player, choose **Settings & Tools >
   Maintenance > Start NAS** (on a B2, **Settings > Maintenance > Start NAS**).
   It says `NAS mode started`. You only need to do it once: NAS mode stays on
   until you turn it off in the same menu (Brennan say a B2 or B3 restarts to
   turn it on).
2. **Connect to it from your computer.**
   - On a Mac: in Finder, choose **Go > Connect to Server**, type `smb://`, the
     player's address and `/music` (such as `smb://192.168.1.50/music`), and
     click **Connect**. Choose **Registered User**, with the name `root` and the
     password `brennan` (Brennan give these for the B2 and B3, and the BB1 uses
     them too).
   - On Windows: in File Explorer's address bar, type `\\`, the address and
     `\music` (such as `\\192.168.1.50\music`), and press Enter. Or click
     **Network** on the left and wait for the player to appear (as
     `BRENNANB2` or `BRENNANB3`, for example), then open it. Give the same name
     and password.
   - On Linux: in Files, choose **Other Locations** and connect to
     `smb://192.168.1.50/music` the same way.

   You'll see a folder for each artist on the player, and an empty one called
   `My Albums`.
3. **Add albums with the app**, as in [step 2 above](#2-add-one-album-with-the-app),
   with two differences: for **Your player**, choose **Brennan B2, B3, B3+ or
   BB1: over the network (new, not yet tested)**; and for **4. Your player's
   network share**, click **Choose…** and pick the `music` share (on a Mac, it's
   under **Locations**, as `music`). There's nothing to eject.

   ![The Add music screen with a B2, B3, B3+ or BB1 over the network chosen as the player](images/app-add-b2-share.png)

   On the command line, give the share and `--device b2-share`:

   ```
   brennan add "/Users/sam/Music/Dido/No Angel" --to /Volumes/music --device b2-share
   ```

   On Windows, give the share as `\\192.168.1.50\music`, or as the letter it was
   given if you mapped it to one.
4. **On the player, choose Settings & Tools > Maintenance > Scan Disk** (on a
   B2, **Scan Disk** is under **Settings**). The albums appear
   only after the scan. Don't start one while albums are still being added.

**It worked if** the album appears on the player under its artist after the
scan, with its cover and tracks in order. Brennan Toolkit writes each album into
a hidden folder first, and moves it into place only once it's whole, so if your
network drops part-way, the player gets no half album: add again to finish. (The
hidden folder may be left on the player until then: the next add removes it.)

The player also lists its empty `My Albums` folder as an artist, `My Albums [0]`,
after a scan. That's the player's own folder: leave it.

To change an album already on the player, add it again with **Albums already
there** set to **Replace them with the new copy**, then restart the player and
scan again (Brennan's advice after music on the player is deleted or renamed,
which replacing does): there's no need to delete it on the player first. Take care: this deletes the player's own
copy of the album, even one it copied from a CD itself, and writes yours in its
place. The list of what will be added says `deletes the player's own copy` beside
each one.

## If something goes wrong

- **"That isn't a network share".** You chose the "over the network" player, but
  a folder on your computer or a USB drive. Connect to the player first (see
  [Add albums over your network](#add-albums-over-your-network)), then choose its
  `music` share. For a USB drive, choose the "USB drive" player instead.
- **"That isn't the player's music share".** You chose another network share,
  such as one on another computer or a NAS. Choose the player's share, which is
  called `music`.
- **"Not connected" or "is the … music share connected?"** The player's share
  isn't connected now: after the player or your computer has been switched off
  or asleep, turn on NAS mode again and connect to it again (steps 1 and 2 of
  [Add albums over your network](#add-albums-over-your-network)).
- **"That's a folder on the share, not the share itself".** Choose the `music`
  share itself, not an artist's folder in it: the player lists the folders at the
  top of the share as artists.
- **"That's a network share, not a USB drive".** You chose the "USB drive"
  player, but the player's network share: choose the "over the network" player.
- **The player lists `.Spotlight-V100` or `.fseventsd` beside `b2Export`.** A
  Mac makes these hidden folders on every drive it uses, and won't let them be
  removed while the drive is plugged into it. They're harmless: turn the knob
  past them to `b2Export`.
- **An album shows twice on the player while the drive is plugged into it.**
  It's on the player and on the drive, and the player lists both. Unplug the
  drive and it shows once: the import copied the music onto the player.
- **An artist called *My Albums* with no albums appears.** It may show after a
  **Scan Disk**: it's an empty folder the player makes itself, not something
  Brennan Toolkit added. You can ignore it.
- **The album doesn't appear on the player.** Check the drive is FAT32, and that
  it has a `b2Export` folder at its top with `music` inside it. If it does,
  please [tell us](https://github.com/moon127/brennan-toolkit/issues), with your
  player's name.
- **An album shows no cover.** When the album was added, the progress said why
  (`no cover: …`). Put the album's cover in its folder on your computer as a
  JPEG named `cover.jpg`: open the picture (in Preview on a Mac, or Paint on
  Windows), choose **Export** or **Save As**, pick JPEG, and name it `cover`.
  Then follow
  [Change an album that's already on the player](#change-an-album-thats-already-on-the-player).
- **Brennan Toolkit warns that the drive is over 2 TB, or set up with the
  GUID (GPT) scheme.** These players read drives of 2 TB or less, set up with
  the Master Boot Record (MBR) scheme. The albums are still added: if your
  player finds them, nothing needs doing. If it doesn't:
  - **Over 2 TB:** use a drive of 2 TB or less.
  - **GUID (GPT):** format the drive again with the Master Boot Record scheme.
    **Formatting erases everything on the drive**, including any music your
    player exported to it: copy off anything you want to keep first. Let your
    player format it (on Windows, that's the way), or on a Mac use Disk
    Utility:
    1. Choose **View > Show All Devices**, and select the drive's top line
       (its maker's name), not the name indented below it.
    2. Click **Erase**. Give it a name of up to 11 letters, such as `MUSIC`.
    3. For **Format**, choose **MS-DOS (FAT)**. For **Scheme**, choose
       **Master Boot Record** (it starts as GUID Partition Map).
    4. Click **Erase**, then add your albums again.
- **Brennan Toolkit says the drive holds a JB7 backup.** It has a `hardfi` folder. Use
  another drive for your player.
- **Brennan Toolkit says that's a folder on the drive, not the drive itself.**
  Choose the drive itself (or give its own name or letter after `--to`), not a
  folder on it.
- **A hi-res album won't play.** FLAC and M4A files are copied as they are,
  whatever their quality (24-bit, 96 or 192 kHz). If your player won't play one,
  add it again with **Tracks become** set to **Smallest: everything MP3** and
  **Albums already there** set to **Replace them with the new copy** (on the
  command line, `--as mp3 --existing replace`), then delete the album on the
  player and import again. In the app, set those two back afterwards (**Best
  sound** and **Leave them as they are**): it remembers them.
- **Adding stopped part-way** (you clicked **Stop** or pressed Ctrl-C, or the drive
  was unplugged).
  The album it was writing isn't in `b2Export/music` yet, so the player won't
  import half of it. Add the same albums again (in the app, click **Add to my
  player** again; on the command line, run the same command): it carries on with
  the albums that aren't there.
- **Something's wrong with everything you added.** Nothing on the player changes
  until you import. If the drive was empty before, plug it into your computer
  and delete the `b2Export` folder on it, and the drive is as it was. If it held an export from your
  player, delete only the album folders you added, inside `b2Export/music`, so
  you keep the player's own.

## Change an album that's already on the player

The player's import copies only what it hasn't got yet, going by the folder and
file names. So if you change an album (fix its tags, or add it as MP3 instead of
FLAC) and import again, the player keeps its old copy, or ends up with two.

1. On the player, delete the album.
2. On your computer, add the album again with **Albums already there** set to
   **Replace them with the new copy** (on the command line, `--existing
   replace`), which writes
   the new copy in place of the old one on the drive.
3. Import on the player again.

In the app, set **Albums already there** back to **Leave them as they are**
afterwards: it remembers the choice.

## Advanced

**The drive.** It must be FAT32 (FAT16 works too), 2 TB or less, with the
Master Boot Record (MBR) scheme. (On a Mac, Disk Utility asks for the scheme
when you erase the whole drive.) Your player can format a drive itself. A drive
your player has already exported its music to is fine: your albums go beside
the player's, which are left as they are. Brennan Toolkit won't start a
`b2Export` folder on a drive that holds a JB7 backup (a `hardfi` folder). It
warns, before writing, about a drive over 2 TB or set up with the GUID (GPT)
scheme; when it can't tell a drive's scheme, it says nothing.

**What's on the drive.** Albums go in `b2Export/music`, one folder for the
artist and one inside it for the album:

```
b2Export/music/Dido/No Angel/01 Here With Me.flac
b2Export/music/Dido/No Angel/cover.jpg
b2Export/music/Various Artists/Now 1/01 Dido - White Flag.mp3
b2Export/music/The Beatles/The Beatles (Disc 2)/01 Birthday.flac
```

- A compilation goes under `Various Artists`, and each track's name carries its
  artist, as the player's own backup names them.
- Each disc of a multi-disc album gets its own folder. The player names albums
  by their folders, so each disc shows as an album of its own, such as
  `The Beatles (Disc 2)`. That's expected: these players can't show a
  multi-disc album as one album. Characters a USB drive can't use in folder
  names, such as `:` and `?`, are left out, so the player shows the name
  without them.
- `cover.jpg` is the album's cover, for the player to show. Most albums need
  nothing from you: Brennan Toolkit finds the album's cover and makes it the
  right size. Brennan asks for a JPEG not much bigger than 500 × 500 pixels, so
  a plain JPEG that size or smaller is copied as it is, and a bigger one is made
  smaller to fit within 500 × 500, keeping its shape, and saved as a JPEG (on
  the drive only: your own files aren't changed). A PNG is saved as a JPEG too
  (a see-through one onto white), and so is a JPEG that isn't plain (such as a
  progressive one) or that a phone saved turned on its side, so it shows the
  right way up. Brennan Toolkit uses:
  - a JPEG or PNG picture (`.jpg`, `.jpeg` or `.png`) in the album's folder
    (for an album split into disc folders, the disc's folder first). One named
    `cover`, `folder` or `front` (any case) comes first; any other comes next.
    Pictures whose name contains a word such as back, CD, disc, booklet, inlay
    or tray are skipped, and so is any picture over 4 MB. If the wrong picture
    shows, rename the one you want `cover.jpg`;
  - or else the picture built into the tracks (the one your music app shows):
    the first that can be used (a JPEG or PNG of 4 MB or less), in a FLAC,
    MP3, M4A or AIFF file.

  An album with no such picture gets no `cover.jpg`, and the progress says why
  (`no cover: …`). A picture too big to make smaller (over about 6000 × 6000
  pixels) is passed over too. To give it one, save its
  cover as a JPEG or PNG named `cover.jpg` or `cover.png` in the album's folder
  (a picture saved from a web page may be another kind, such as WebP: open it
  and save or export it as JPEG), then follow
  [Change an album that's already on the player](#change-an-album-thats-already-on-the-player).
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

**Your player's own backup.** You don't need a backup to add music, but if you
back your player up to a USB drive (on a BB1, **Backup to USB A**), check the
backup on your computer before you rely on it. Look for track files with no
size: in Finder's list view their **Size** shows *Zero bytes*, and in File
Explorer *0 KB*. A BB1 once said *All Done* with some tracks left empty, and a
leftover empty file named `temp`, on an old, slow drive: use a newer, faster
drive if you can. To back up again, erase the drive first (the player skips
files already on it, even empty ones): see the erase steps under
[If something goes wrong](#if-something-goes-wrong). Erasing removes everything
on the drive, including the old backup and any albums you added but haven't
imported yet, so copy off anything you want to keep.

**Ejecting later.** `brennan eject DRIVE --device b2` tidies away the hidden
files your computer leaves on the drive, and ejects it.

Every detail is in the
[command-line reference](CLI.md#for-a-b2-b3-b3-or-bb1).

---

[Back to the docs index](README.md)
