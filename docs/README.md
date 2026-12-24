# Brennan Toolkit documentation

Brennan Toolkit gets your music onto a Brennan JB7 in the format, folder layout and
play order the JB7 needs. It works from Apple Music/iTunes, VinylStudio or any
folder of albums. It can also put music on Brennan's later B2, B3, B3+ and BB1
players, from the command line for now (not yet tried on one of them): see
[Put music on your B2, B3, B3+ or BB1](ADD-MUSIC-B2.md).

Brennan Toolkit is a community project. It isn't made by, endorsed by or
affiliated with Brennan.

**[Download the latest release](https://github.com/moon127/brennan-toolkit/releases/latest)**,
then follow [Install Brennan Toolkit](INSTALL.md).

New here? Words you don't know are in the [glossary](GLOSSARY.md).

## Using it

**First time?** Install it, prepare a drive, then add albums: the first, second
and fourth guides below, in that order.

| Guide | What's in it |
|---|---|
| [Install Brennan Toolkit](INSTALL.md) | Download it for Mac, Windows or Linux, open it the first time, and set up the `brennan` command |
| [Prepare a USB drive for your JB7](PREPARE-A-DRIVE.md) | Check the drive is FAT32, and let the JB7 create the folders it needs |
| [Check your music library](CHECK-YOUR-LIBRARY.md) | Optional, from the command line: see what formats you have, which albums need a look, and which tracks are copy-protected, before adding anything |
| [Add albums to your JB7](ADD-MUSIC.md) | Use the app (or the command line) to copy albums onto a JB7 drive in the right layout and play order, ready for Restore Music |
| [Put music on your B2, B3, B3+ or BB1](ADD-MUSIC-B2.md) | From the command line, not yet tried on one of these players: copy albums onto a USB drive in the layout the player imports, try one album first, and change an album already on the player |
| [Get the right album details on your JB7](ALBUM-DETAILS.md) | Optional, when adding from Linux: look albums up in MusicBrainz, the free online music database, when their details are missing or wrong (often on vinyl recordings), so the JB7 shows the right names. On a Mac or Windows PC, fix your music's tags instead |
| [Find and fix mistakes in your music's tags](FIX-MY-MUSIC.md) | Optional: find albums marked as compilations that are one artist's, artists spelt two ways, missing track numbers and other tag mistakes, and fix many of them in FLAC, MP3, M4A and AIFF files, with a way to put them back |
| [Make your music library take less space](SHRINK-YOUR-LIBRARY.md) | Optional: convert WAVs and other lossless tracks on your computer to FLAC, with every copy checked, or to AAC or MP3 |
| [How the JB7 stores music](HOW-THE-JB7-WORKS.md) | The folders, names and files the JB7 expects on a USB drive, and why you can't just drag and drop |
| [Command-line reference](CLI.md) | Every `brennan` command and option, the exit codes and the JSON output |
| [Glossary](GLOSSARY.md) | JB7, audio and file-system terms, in a line each |

---

## For contributors

For people working on Brennan Toolkit itself, not for using it.

| Doc | What's in it |
|---|---|
| [Development](dev/DEVELOPMENT.md) | Setting up, building, running the tests and the coverage gate |
| [Code and docs review](dev/REVIEW.md) | The two-agent review every change gets |
| [Live tests](dev/LIVE-TESTS.md) | Checks that need a real JB7 or real drives, run by hand |
| [Releasing](dev/RELEASING.md) | Versions, releases and edge builds |
| [Our ffmpeg build](dev/FFMPEG.md) | The audio-only, LGPL-only ffmpeg we build and ship, and how to update it |

The requirements, design decisions and project status are in [`plan.md`](../plan.md).
The working rules for contributors are in [`CLAUDE.md`](../CLAUDE.md).
