# Prepare a USB drive for your JB7

This page shows you how to get a USB drive ready so the JB7 can restore music from
it. You do this once per drive. Words you don't know are in the
[glossary](GLOSSARY.md).

## Before you start

- A USB stick or drive you can use just for the JB7. Up to 2 TB; an 8–64 GB stick
  is plenty to start with.
- Your JB7, switched on, with its USB socket within reach.
- A computer (Mac, Windows or Linux) to check the drive.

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
([why](HOW-THE-JB7-WORKS.md#why-the-jb7-ignores-computer-made-hardfi-folders)). The
simplest way to get them is to let the JB7 back up a few tracks to the drive.

> Backing up copies music **from** the JB7 to the drive. Nothing on the JB7 is
> deleted or changed.

1. Plug the drive into the JB7's USB socket.
2. Use the JB7's USB backup menu to back up a few tracks to the drive.
   *(The exact menu steps will be added here soon.)*
3. Wait for it to finish. The JB7 has a slow USB connection, so even a few tracks
   can take several minutes.

## What success looks like

Plug the drive into your computer. You'll see a `hardfi` folder with `music` and
`playlists` inside, and the albums the JB7 backed up inside `music`.

The drive is now ready. You can add albums inside `hardfi/music`, and Brennan
Toolkit will do this for you once it's ready.

## If something goes wrong

- **The JB7 doesn't see the drive.** Check it's FAT32 (step 1). Some large USB hard
  drives draw more power than the JB7's socket provides; try a USB stick, or a
  powered USB hub.
- **There's no `hardfi` folder after the backup.** The backup may not have
  finished. Plug the drive back into the JB7 and try again.
- **Albums you added by hand don't appear on the JB7.** Make sure they're inside
  the `hardfi/music` folder the JB7 made, not a `hardfi` folder you created
  yourself.

---

[Back to the docs index](README.md)
