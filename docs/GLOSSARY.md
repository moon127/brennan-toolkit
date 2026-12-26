# Glossary

Terms used in these docs, in a line each.

| Term | Meaning |
|---|---|
| **`~`** | Short for your home folder on a Mac or Linux: `~/Music` is `/Users/sam/Music` on a Mac. |
| **64-bit** | How most computers made in the last 15 years work; `x64` is the 64-bit version of the usual PC processor. |
| **8.3 name** | The old DOS-style short name FAT32 keeps for every file and folder: up to 8 characters plus a 3-character extension, stored in capitals, alongside any long name. |
| **AAC** | A lossy audio format used by Apple Music and iTunes, usually in `.m4a` files. The JB7 can't play it. |
| **ALAC** | Apple Lossless: a lossless format, also in `.m4a` files. The JB7 can't play it. |
| **Album artist** | A tag naming whose album it is, the same on every track. It matters most when the tracks are by different artists (a guest on one song, say): players use it to keep the album together. |
| **Album details file** | What the app calls the `id` file (see **`id` file** below). |
| **Album folder** | On the JB7, a folder named `Artist   Album` (three spaces between them) holding one album's tracks. |
| **Apple Music** | Both Apple's music app on a Mac (which replaced iTunes) and Apple's music subscription. Songs downloaded with the subscription are copy-protected. |
| **Apple silicon** | The chips in Macs made since late 2020 (M1, M2 and later). Older Macs have Intel chips. The Mac download works on both. |
| **ARM** | A kind of processor used in Raspberry Pis, phones and Apple silicon Macs; `arm64` is its 64-bit version. |
| **`b2Export`** | The folder a B2, B3, B3+ or BB1 makes on a USB drive when it exports its music (`b2Export/music/Artist/Album`), and reads back with its USB import. Brennan Toolkit writes the same layout. |
| **Back up (on the JB7)** | The JB7 copies music from its internal disk to a USB drive. Nothing on the JB7 is deleted. |
| **Backup folder (for fixes)** | A folder where Brennan Toolkit copies each file before changing its tags (chosen under **Backup** in the app's Fix my music screen, or with `brennan fix --apply --backup`), so you have the original whatever happens. Put it outside your music folder, ideally on another drive. |
| **Bit depth** | How finely each sample of the sound is measured: 16-bit for a CD, often 24-bit for vinyl recordings. |
| **Bit rate** | How much data a second of a lossy file uses, e.g. 320k (kilobits a second). Higher means better quality and bigger files. |
| **Brennan B2, B3, B3+, BB1** | Brennan's later players, which run the same software. They play FLAC and M4A as well as MP3 and WAV, read albums from Artist and Album folders, and take track order from numbered names. Brennan Toolkit writes for them ([how](ADD-MUSIC-B2.md)); it has been tested on the BB1. |
| **Brennan's CD database (`MYDB`)** | Brennan's file of CD track listings, which the JB7 uses to name the CDs it rips. Brennan publishes updates twice a year. (Not the same as the online CDDB service.) |
| **CBR** | Constant bit rate: every second of an MP3 uses the same amount of data. Brennan Toolkit makes CBR MP3s. |
| **CD quality** | 16-bit, 44.1 kHz stereo: the sound of an audio CD. The JB7 plays WAV only at CD quality; other WAVs (for example 24-bit or 96 kHz vinyl recordings, or mono) are converted when they're added: to MP3, or to CD-quality WAV if you choose. |
| **Checksum (SHA-256)** | A long number worked out from a file's contents. If your download's checksum matches the published one, the file is exactly the one that was built. |
| **Codec** | The method a file's sound is stored with, such as MP3, AAC or FLAC. A file's extension doesn't always say: an `.m4a` file can hold AAC or ALAC. |
| **Compilation** | An album with tracks by different artists, also called Various Artists (VA). The JB7 writes these as `Various   Album`. A tag in each track (the Music app's "Album is a compilation of songs by various artists") marks an album as one. |
| **Convert** | Make a new copy of a track in another format (for example FLAC to MP3), for the USB drive. The original is left as it is. |
| **Copy-protected** | Music with DRM (see **DRM**), which only plays in Apple's apps: iTunes Store songs bought before 2009 (`.m4p` files) and Apple Music downloads. Brennan Toolkit can't convert or copy it. |
| **Cover art** | The album's picture, stored inside each track's file. |
| **CSV** | A plain text file of rows and columns, which any spreadsheet program opens. |
| **Directory entry** | The record a file system keeps for each file or folder in a folder. The JB7 plays tracks in the order of these entries. |
| **Discogs** | A large online database of releases, made by its users, strong on vinyl pressings. Looking up there needs a free account and its personal access token. |
| **Dither** | A tiny amount of noise added when a recording is brought down to 16 bits, so quiet passages fade smoothly instead of breaking up. |
| **DRM** | Copy protection on some music from Apple: older iTunes Store purchases and Apple Music subscription downloads (`.m4p` files). Protected tracks can't be converted. |
| **Dry run** | Running a command to see what it would do, without changing anything (`--dry-run`). |
| **Eject** | Telling your computer you're about to unplug a drive, so it finishes writing first. Unplugging without ejecting can damage what was just copied. Brennan Toolkit can do it for you: in the app, tick **Eject the drive when done** when adding albums; on the command line, `brennan eject`, or `--eject` when adding albums. |
| **Environment variable** | A setting typed in a terminal window, which programs started from that window can read, such as `BRENNAN_DISCOGS_TOKEN`. It lasts until the window is closed. |
| **EP** | A short release, usually four to six tracks. |
| **exFAT** | A newer file system many large USB drives come with. The JB7 can't read it. |
| **FAT32** | The file system the JB7 needs on a USB drive. Drives up to 2 TB. |
| **ffmpeg, ffprobe** | Free programs for reading and converting audio. Brennan Toolkit uses ffprobe to read your files and ffmpeg to convert them. |
| **File system** | The way a drive organises its files. FAT32, exFAT, NTFS and APFS are file systems. |
| **Fix log** | The folder where Brennan Toolkit notes what each file's tags were before a run changed them, so the run can be put back (**Put back a run…** in the app, or `brennan fix --undo`). It's in the [settings folder](#settings-folder). |
| **FLAC** | A lossless, compressed audio format. Good for keeping your master copies; the JB7 can't play it. |
| **Format (a drive)** | Set up a drive with a file system. **Formatting erases everything on the drive.** |
| **GPT (GUID partition scheme)** | A newer way of setting out a drive's partitions, used by Macs and big drives. The B2, B3, B3+ and BB1 need **MBR** instead. |
| **Hard link** | A second name for the same file, in another folder. Changing the file through one name would leave the other with the old copy, so on a Mac or Linux `brennan fix` doesn't change such files. |
| **`hardfi`** | The folder at the top of a JB7 USB drive. It must be created by the JB7 itself. |
| **Hidden files** | Files a computer leaves on a drive for itself: `.DS_Store` and `._` files from a Mac, `Thumbs.db` from Windows. Their names start with a dot (or Windows hides them), so you don't normally see them. Brennan Toolkit removes them from a JB7 drive. |
| **`id` file** | A small text file in each album folder listing the artist, album, year, genre and track titles. The JB7 reads it to show the album's names (it doesn't show the year or genre). Brennan Toolkit makes it when you add albums from Linux; from a Mac or Windows PC the JB7 can't read one, so none is made. |
| **ID3** | The tags inside an MP3 file (and inside AIFF files too). A small old kind, ID3v1, is also kept at the end of some MP3s for very old players. |
| **JB7 backup** | A USB drive the JB7 has backed music up to: a `hardfi` folder holding a folder per album. |
| **JSON** | A text format for data that programs read, used by `brennan scan --json`. |
| **LAME** | The MP3 encoder inside ffmpeg that Brennan Toolkit uses. |
| **Link (symlink)** | A small file that points at another, so the program can be run from somewhere else while staying in its own folder. |
| **Long name (LFN)** | The full file or folder name FAT32 stores alongside the 8.3 name. The JB7 only recognises names stored this way. |
| **Lossless** | A format that keeps every bit of the original sound (WAV, FLAC, ALAC). |
| **Lossy** | A format that saves space by discarding sound you're unlikely to hear (MP3, AAC). |
| **`.m4a`** | The file extension Apple uses for both AAC and ALAC audio. |
| **Master library** | Your music collection on your computer, ideally lossless, from which copies for the JB7 are made. |
| **MBR (Master Boot Record)** | The older way of setting out a drive's partitions, used by most USB sticks. The B2, B3, B3+ and BB1 read drives set up this way. |
| **MP3** | The lossy format the JB7 plays (as well as WAV). |
| **MusicBrainz** | A free online database of music, kept by volunteers, which Brennan Toolkit can look albums up in for their details: for their `id` files when adding from Linux, and with `brennan fix --lookup`. Free to use, with no account. |
| **NAS mode** | A setting on the B2, B3, B3+ and BB1 (*Start NAS*, under *Settings & Tools > Maintenance*, or *Settings > Maintenance* on a B2) that shares the player's music folder on your home network, so a computer can add albums straight onto it ([how](ADD-MUSIC-B2.md#add-albums-over-your-network)). |
| **Network share** | A folder on another device that your computer opens over the network, as if it were a drive. In NAS mode, the B2, B3, B3+ and BB1 offer one called `music`. |
| **NTFS** | The file system Windows uses for its own disks. The JB7 can't read it. |
| **Option** | Extra words after a command that change what it does, such as `--dry-run`. They start with `--`. |
| **Original** | The file you started with, as opposed to the copy converted from it. Brennan Toolkit deletes an original only when you ask it to, and only once the copy is checked. |
| **Path** | The address of a file or folder, such as `/Users/sam/Music` on a Mac or `C:\Users\sam\Music` on Windows. |
| **`PATH`** | The list of folders a terminal looks in for commands, so you can type `brennan` instead of its full path. (Called `Path` on Windows.) |
| **PCM** | Plain, uncompressed digital audio: what's inside a WAV file. |
| **Personal access token** | A long string of letters and digits a website gives you in place of your password, for a program to use. Discogs makes one under **Settings → Developers**. |
| **Play order** | The order an album's tracks play in. On the JB7 it comes, as far as we know, from the order the files were copied into the album folder. |
| **Proposed fix** | A change to an album's tags that Brennan Toolkit's Fix my music (or `brennan fix`) suggests (from your own tags and file names or, with `--lookup`, from MusicBrainz or Discogs), and makes if you say yes (FLAC, MP3, M4A and AIFF files). |
| **Release (of Brennan Toolkit)** | A finished version you can download, such as 0.1.0. |
| **Release (on MusicBrainz or Discogs)** | On MusicBrainz or Discogs, one edition of an album: the 2000 UK CD, the 2001 vinyl, a remaster. One album can have dozens. |
| **Restore (on the JB7)** | The JB7 copies music from a USB drive onto its internal disk. |
| **Rip** | Copy the tracks from an audio CD into files. |
| **Run (of fixes)** | One go of making tag fixes: each time you click **Make the changes** in the app, or use `brennan fix --apply`. Each is written down, so it can be put back as a whole (**Put back a run…**, or `brennan fix --undo`). Each is named by the date and time it started. |
| **Sample rate** | How many times a second the sound is measured: 44.1 kHz (44,100) for a CD. |
| **Settings folder** | Where Brennan Toolkit keeps its settings, its fix log and looked-up cover art: `~/Library/Application Support/Brennan Toolkit` on a Mac, `%AppData%\Brennan Toolkit` on Windows, `~/.config/Brennan Toolkit` (or `$XDG_CONFIG_HOME/Brennan Toolkit`) on Linux. |
| **Side position** | Where a track is on a record: its side and its place on that side, such as `A1`, `A2`, `B1`, or `C1` on a double LP's second record. Programs that record vinyl, such as VinylFlow, use it in file names and tags. |
| **SSH** | A way to use another computer's terminal over the network, for example a Raspberry Pi with no screen. |
| **`sudo`** | On a Mac or Linux, runs one command as the system's administrator: it asks for your login password. |
| **Tag editor** | A program for changing the tags in music files, such as Mp3tag (Windows, Mac) or Kid3 (Mac, Windows, Linux). The Music app and iTunes can change tags too, with Get Info. |
| **Tags** | The details stored inside a music file: title, artist, album, track number and so on. You can see them in your music app (in the Music app: select a track, then Get Info). Some files, such as WAV recordings, have few or none. |
| **Terminal** | A window where you type commands: Terminal on a Mac, Command Prompt or PowerShell on Windows. |
| **VinylFlow** | A program that splits a recording of a record into tracks, named from Discogs by side, such as `Artist - Album/A1-Title.flac`. |
| **VinylStudio** | A program for recording vinyl and tapes into music files, one folder per album. |
| **Vorbis comments** | The tags inside a FLAC file: plain `NAME=value` lines. |
| **WAV** | Uncompressed audio. The JB7 plays WAV at CD quality, which takes about four times the space of 320k MP3 (about 10 MB a minute). |

---

[Back to the docs index](README.md)
