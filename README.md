<img src="assets/icon.png" width="128" alt="Brennan Toolkit's icon">

# Brennan Toolkit

Get your music onto a **Brennan JB7** in the right format, folder layout and play
order: from Apple Music/iTunes, VinylStudio, VinylFlow or any folder of albums. It can also put
music on Brennan's later **B2, B3, B3+ and BB1** players
from a USB drive ([how](docs/ADD-MUSIC-B2.md); tested on the BB1) or, new and
not yet tested, straight over your home network. One download for Windows,
macOS or Linux, with nothing else to install.

Pick your albums in the app (or from the command line), plug in a USB drive, and
Brennan Toolkit converts and copies them so they play in the right order and show
the right artist, album and track names. Then it clears off the hidden files your
computer left (the JB7 doesn't need them), and can eject the drive for you. Adding
from Linux, it can also write the JB7's album details file, looking the details up
in MusicBrainz, the free online music database, when your tags are missing or
wrong.

Before you add anything, it can check your library: which formats you have, which
albums need a look, and which tracks are copy-protected. And it can free up space on
your computer, turning WAVs into FLAC with every copy checked to sound exactly the
same.

It can also [find the mistakes](docs/FIX-MY-MUSIC.md) a
library collects over the years, such as an album filed under "Various Artists"
that's one artist's, or an artist spelt two ways, and fix many of them for you
in FLAC, MP3, M4A and AIFF files, with a way to put them back.

![The Brennan Toolkit app: choose your music, tick albums, pick your JB7 drive, then Add to my JB7](docs/images/app-add.png)

**[Download the latest release](https://github.com/moon127/brennan-toolkit/releases/latest)**
for Mac, Windows or Linux, and see [how to install it](docs/INSTALL.md). Then
[prepare a USB drive for your JB7](docs/PREPARE-A-DRIVE.md) and
[add your albums](docs/ADD-MUSIC.md).

[![CI](https://github.com/moon127/brennan-toolkit/actions/workflows/edge.yml/badge.svg?branch=main)](https://github.com/moon127/brennan-toolkit/actions/workflows/edge.yml)

- [Documentation](docs/README.md)
- [Building from source](docs/dev/DEVELOPMENT.md), and the [project plan](plan.md) for contributors

**Unofficial.** Brennan Toolkit is a community project. It isn't made by, endorsed
by or affiliated with Brennan. "Brennan", "JB7", "B2", "B3", "B3+" and "BB1" are used
only to say which players it works with.

## Licence

MIT, see [LICENSE](LICENSE).
