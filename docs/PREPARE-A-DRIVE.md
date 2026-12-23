# Prepare a USB drive for your JB7

This page shows you how to get a USB drive ready for your JB7, so that the JB7 can
copy music from it onto its own disk (the JB7 calls this **restoring**). You do
this once per drive. Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- A USB stick or drive you can use just for the JB7. Up to 2 TB; an 8–64 GB stick
  is plenty to start with. Other files on it are fine.
- Your JB7, switched on, with its USB socket within reach. It needs at least one
  album on it, because the folders are made by backing up music (see step 2).
- A computer (Mac, Windows or Linux) to check the drive.

Whenever you unplug the drive from your computer, **eject it first** (on a Mac,
click ⏏ next to it in Finder; on Windows, right-click it in File Explorer and
choose **Eject**). Once the JB7 has made its folders on the drive, Brennan Toolkit
can eject it for you too ([how](ADD-MUSIC.md#3-load-them-onto-your-jb7)), and
clears off the hidden files your computer left on it first.

## 1. Check the drive is FAT32

The JB7 only reads drives formatted **FAT32**.

**On a Mac:**

1. Plug in the drive. It appears in Finder's sidebar.
2. Select it, then choose **File → Get Info**.
3. Look at **Format**. It should say **MS-DOS (FAT32)**.

**On Windows:**

1. Plug in the drive and open **File Explorer**.
2. Right-click the drive and choose **Properties**.
3. Look at **File system**. It should say **FAT32**.

If it says **exFAT**, **NTFS** or **APFS**, the drive needs reformatting as FAT32.
On a Mac: open **Disk Utility**, select the drive, choose **Erase**, and pick the
format **MS-DOS (FAT)**.

> **Reformatting erases everything on the drive.** Copy off anything you want to
> keep first.

On Windows, the built-in tools won't format drives larger than 32 GB as FAT32. If
your drive is bigger, use a Mac, or a free FAT32 formatting tool.

## 2. Let the JB7 make its folders

The JB7 only recognises its `hardfi` and `music` folders if it made them itself.
You can't create them on a Mac or Windows computer
([why](HOW-THE-JB7-WORKS.md#why-the-jb7-ignores-computer-made-hardfi-folders)). If
the drive already has a `hardfi` folder that a computer made, delete it first so
the JB7 can make its own.

The quickest way to get the folders is to start a backup on the JB7 and stop it as
soon as it begins.

> Backing up copies music **from** the JB7 to the drive. Nothing on the JB7 is
> deleted or changed, and the backup only adds to the drive. Stopping a backup
> partway is safe for both the JB7 and the drive.

1. Eject the drive from your computer and plug it into the JB7's USB socket.
2. Push the large round knob on the front of the JB7 (or press **Menu** on the
   remote) to open the main menu. Turn the knob to **USB Functions** and push it,
   then turn to **Backup Music** and push it.
3. Watch the display. As soon as it shows the first track being backed up, the
   folders have been made: **press and hold Stop** for about two seconds, until
   the display shows the backup has stopped.
4. Wait for that before you unplug the drive.

**Missed the moment? No problem.** Hold Stop whenever you notice. The only cost is
a few extra tracks on the drive.

A full backup copies your whole library and can take many hours over the JB7's
slow USB connection, so there's no need to let it run. If you'd like a full backup
anyway, make sure the drive has room for your whole library and leave it running:
it's safe to stop and start again later, and it carries on where it left off.

## What success looks like

Plug the drive into your computer. You'll see a `hardfi` folder with `music` and
`playlists` inside. `music` holds one album folder, probably with only a track or
two in it: that's the backup you stopped. **Delete that album folder** (only that
folder, inside `music`): otherwise adding the same album later finds it already
on the drive and skips it, and Restore Music would load the part-copied album.
Never delete `hardfi` or `music`.

The drive is now ready. Albums go inside `hardfi/music`:
[Add albums to your JB7](ADD-MUSIC.md) shows how.

## If something goes wrong

- **The JB7 doesn't see the drive.** Check it's FAT32 (step 1). Some large USB hard
  drives draw more power than the JB7's socket provides; try a USB stick, or a
  powered USB hub.
- **There's no `hardfi` folder on the drive.** The backup may have been stopped
  before the first track began. Plug the drive back into the JB7, start Backup
  Music again, and wait until the display shows a track being backed up before
  holding Stop. If your JB7 has no music on it yet, load a CD first.
- **Albums you added by hand don't appear on the JB7.** Make sure they're inside
  the `hardfi/music` folder the JB7 made, not a `hardfi` folder you created
  yourself.

## Advanced

### Telling a JB7-made folder from a computer-made one

The JB7 doesn't put dates on the files and folders it writes: in our tests they
showed up as 1 January 1970 on a computer. So a `hardfi` folder dated today was
probably made by a computer, and the JB7 will ignore it.

---

[Back to the docs index](README.md)
