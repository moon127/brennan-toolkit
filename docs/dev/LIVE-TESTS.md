# Live tests

These checks need a real JB7, a real USB drive, or an operating system CI can't
cover. They're run by hand, by the owner. Record the date and result next to each
one, and note anything odd.

## On the JB7

Use the **travel unit** for anything marked *(travel)*: those tests put files on
the JB7 that it may not handle well. Use a stick that holds nothing else.

A suggested running order, each step building on the last: L-9 (a JB7-made stick),
L-2, L-3, L-10, L-11, L-13, L-12, L-6, then L-7 and L-4. For L-2 to L-13, pick an
album whose track order isn't alphabetical (Dido's *No Angel*: "Here With Me",
"Hunter", "Don't Think Of Me", …), so a wrong order is easy to hear. For the
commands, run `brennan` from the edge download (macOS:
`"/Applications/Brennan Toolkit.app/Contents/MacOS/brennan"`).

| # | Steps | Expect |
|---|---|---|
| L-1 | Back up a few albums from the JB7 to an empty FAT32 stick, including a single-artist album | `hardfi/music/Artist   Album/` folders. Note the track file names on the single-artist album |
| L-9 | Follow `docs/PREPARE-A-DRIVE.md` step 2 with a fresh FAT32 stick, then again on a JB7 with no music | Check and correct the page: what the display shows during a backup and once it has stopped; whether Stop works on the front panel, the remote, or both, and how long to hold it; that deleting the partial album folder is harmless; and what an empty JB7 does (folders made or not) |
| L-2 | `brennan add ALBUM --to STICK --pause 0`, then Restore Music on the JB7 and play the album. Repeat with another album and the default pause | Tracks play in copy order (the `1/13`, `2/13`… order `add` printed) both times. If so, the pause isn't needed and its default becomes 0. If not, note which tracks moved |
| L-3 | Check the album from L-2 on the JB7's display: artist, album, year, genre. (`add` writes the `id` file from the tags; on a Mac or Windows it gets no long-name entry) | The JB7 shows the names, year and genre from the `id` file. If it shows only file names, the JB7 can't read an `id` file without a long name |
| L-10 | Add an album with a track whose title is short and all one case (`intro`, `ABBA`, `1979`): `add` names it `NN intro.mp3`. *(travel)* Then, by hand, copy one more file named `intro.mp3` into that album's folder on the stick, and restore again | The `NN intro.mp3` track plays and shows. The hand-copied `intro.mp3` is expected to be missing or nameless on the JB7, which confirms the long-name rule (plan §2.0) |
| L-11 | Add an album with accents in its tags (an artist like Björk or Sigur Rós) | It shows as `Bjork` / `Sigur Ros` and plays. *(travel, optional)* A hand-copied `Café.mp3`: record what the JB7 shows |
| L-13 | Start `brennan add` on two or more albums and press Ctrl-C partway through the second | `add` says the unfinished album was removed. On the stick: the first album complete, no folder for the second. Restore: only the first appears |
| L-12 | Change a tag on an album already on the stick, then `brennan add ALBUM --to STICK --existing replace`, and restore it on the JB7, which already has the album | The stick's copy is rewritten; it plays in order. Record what the JB7 does with an album it already has: a second copy, a replacement, or nothing |
| L-14 | Add an album converted from FLAC or Apple Lossless (default MP3 320k, with cover art), and one with `--as wav`, then restore | Both play in order with the right names. The MP3s' embedded cover art causes no trouble |
| L-15 | Add a gapless album (a live album or DJ mix) as MP3 and as WAV | Record whether the JB7 leaves gaps between tracks, for each |
| L-16 | *(travel)* Hand-copy a CD-quality WAV with a `LIST` chunk (as many rippers write) into an album and restore | Record whether the JB7 plays it. Brennan Toolkit rewrites these with the plain header anyway; this says whether that's needed |
| L-17 | Add a vinyl album with untagged tracks using `--id-files musicbrainz`, and a compilation the same way; restore both. Then add the first again (default `--existing skip`) | The JB7 shows MusicBrainz's artist, album, year, genre and track titles (`Various` and `Track Artist / Title` on the compilation). The second add says the album is already on the drive, with no `(2)` copy |
| L-6 | Note the album count on the JB7. Restore Music from a drive holding one album the JB7 doesn't have | The count goes up by one; nothing already on the JB7 is gone (restore adds, doesn't replace) |
| L-7 | With a drive holding albums in `hardfi/music`, choose USB Functions → Play USB, and try the remote's USB and HDD+USB buttons | Record what plays, in what order, and which names show (the `id` file's or the file names) |
| L-4 | On Linux, mount a fresh FAT32 stick **with the default options**, create `hardfi/music/Artist   Album/` with a track, and restore it on the JB7. *(travel)* | Does the JB7 accept it? Linux's default `shortname=mixed` writes long-name entries for lowercase names, unlike macOS and Windows. (`brennan add` warns that the folders carry dates: expected here) |

## On the BB1 (Phase 8, once the `b2` profile is built)

The owner's BB1 has no music on it, and there's no USB CD drive to rip with, so
these tests import music Brennan Toolkit writes, then export it back to learn the
player's own layout. Use sticks that hold nothing else, made FAT32 (MBR) by the
BB1 itself if it offers to. Pick test albums whose track order isn't alphabetical,
plus one compilation, one two-disc album, one with `_` and accents in its names,
and tracks in FLAC (16-bit and 24-bit/96 kHz), MP3, AAC and Apple Lossless M4A,
and WAV.

| # | Steps | Expect |
|---|---|---|
| L-B1 | `brennan add ALBUMS --device b2 --to STICK`, then *USB Functions → Import* on the BB1 (and *Browse USB*) | Every album appears with the right artist and album, tracks in number order with their titles, the compilation under `Various Artists` with each track's artist, both discs, `_` and accents shown as written, `cover.jpg` shown (if the BB1 shows art). Every format plays, 24-bit FLAC included. Record anything shown differently, and whether year or genre show at all. **Do it twice**: once with the stick's `b2Export/music` made by `add` on the Mac, once on Linux, and include an artist whose folder name is short and all lower case (`air`). macOS and Windows write such names with no FAT long-name entry, which the JB7 can't see (D55); if the BB1 can't either, the Mac stick shows nothing (or not `air`) and the Linux one works. Note the size the cover shows at. **Then a GPT stick** (erased on the Mac with the GUID scheme): `add` warns; record whether the BB1 reads it anyway (D68) |
| L-B2 | On the BB1: *Export to USB* onto a second, empty stick. Then `ls -laR` the stick on the computer (names only) and send it | The real `b2Export` layout, compared with what `add` wrote: folder and file names, `cover.jpg`, any files the BB1 adds (database, `playlist/`, `toc`). This becomes the `b2` layout fixture once the owner OKs it |
| L-B3 | Run L-B1's `add` again onto the same stick (nothing changed), and Import again. Then change one album's title tag, `add` it, and Import | The first: nothing new on the BB1. The second: a second copy of that album (Import is by name), as the docs say. Delete it on the BB1 and Import again: the renamed one comes in |
| L-B4 | A stick from `brennan add` with the JB7 profile (the default): on the BB1, look for a JB7 restore (*USB Functions → JB7 Functions → Restore*, or *Restore JB7 Backup*) | Record whether the BB1 can restore a JB7 drive, and how those albums show (names from the `id` files?) |
| L-B5 | NAS mode: turn it on, then connect from the Mac (Finder → Go → Connect to Server, and the Network sidebar) and from Linux. Record the share's address, protocol, login and folders. Copy one album folder from L-B1's stick into it, at the level that looks right; then see whether the BB1 shows it, with or without *Scan Disk*. Then start copying a large album and turn Wi-Fi off half-way | The details B2-10 needs: where albums go, whether they appear by themselves, and what a cut-off copy leaves on the BB1 (a partial album, a stray file, or nothing) |
| L-B6 | With NAS mode on, connect from the Mac to `music` (and, if possible, Windows and Linux). Connect using the address the BB1 shows at the bottom left of its display (the owner, 2026-12-24). Add one album with the app's *over the network* choice, then the same with `brennan add --to /Volumes/music --device b2-share`; watch the share's top while it writes; then *Scan Disk*. Then start a large album and stop it (Stop in the app, Ctrl-C), and again by turning Wi-Fi off half-way. Add the first album again with *Replace* after changing a title tag. Also: an album with accents in its names, added twice (found as already there?); the free space shown through Linux's Files (gvfs); Windows 10/11 connecting at all; whether NAS mode stays on after a restart, and how to turn it off; *Scan Disk* during an add (the hidden folder listed? an artist with no albums?); how long the end's tidying takes on a big library | Each album appears after the scan with cover and order. Only a hidden `.Brennan Toolkit unfinished album` shows at the top while writing, and nothing of it afterwards; no `._` files left; a stopped album leaves nothing (after Wi-Fi drops, perhaps the hidden folder, which the next add removes). The replaced album shows the new title after a scan |

## The edge downloads

| # | Steps | Expect |
|---|---|---|
| L-8 | Download each file from the `edge` pre-release in a browser (so it's quarantined) and open it: the macOS app on Apple silicon and, if possible, an Intel Mac on macOS 13; the Windows app; the Linux build on a desktop | Each opens after the documented first-launch steps (macOS: refused, then System Settings → Privacy & Security → Open Anyway; Windows: More info → Run anyway). `brennan version` shows the commit in the release notes. Then run `brennan scan` on a music folder with no other ffmpeg installed (macOS: run `Brennan Toolkit.app/Contents/MacOS/brennan`): it reads the files with the bundled ffprobe, with no extra security prompt. On macOS, check that `Contents/MacOS/brennan` runs from Terminal after Open Anyway; if it's killed, the docs need an `xattr -dr com.apple.quarantine` step. On Windows, note any Defender warning about `ffmpeg.exe` |

## On Windows

| # | Steps | Expect |
|---|---|---|
| L-5 | On Windows: double-click `Brennan Toolkit.exe`; drag a folder onto it; double-click `brennan.exe`. In Command Prompt and PowerShell, run `brennan version`, then `brennan bogus` followed by `echo %ERRORLEVEL%` (PowerShell: `$LASTEXITCODE`) | The app opens with no console window both times. `brennan.exe` shows a console saying to open `Brennan Toolkit.exe`, and closes on Return. `brennan version` prints the version before the prompt returns; `brennan bogus` prints an error and the exit code is 1 |

## Ejecting

| # | Steps | Expect |
|---|---|---|
| L-18 | On Linux (a desktop, with udisks) and on Windows: put a `.DS_Store` and a `._x` file in a JB7 stick's `hardfi/music`, run `brennan eject DRIVE`. Then again with a file-manager window open inside the drive. Then `brennan add ALBUM --to DRIVE --eject` | The junk files go and the music stays; the drive ejects and can be unplugged (Linux: powered off, or at least unmounted). With the window open: Linux and macOS say why and exit `1`; record what Windows does (it may close the window and eject, or fail after 15 seconds). On Windows, also try a non-English Windows if one is to hand (the Eject verb's name may be translated), and record whether the eject finishes before PowerShell exits |
| L-19 | Later, once L-2, L-3 and L-6 pass. Belt and braces today: tracks are copied in play order **and** the `id` file lists them in order (owner, 2026-12-23: the slow ordered copy came first, the `id` file was worked out later; keep both for now). Write an album **out of order** (e.g. copy its tracks in reverse by hand into a fresh folder, with `add`'s `id` file first), Restore Music, and play it. *(travel)* | If it plays in the `id` file's order, the `id` file alone sets the order, and the ordered copy (and any pause) could go. If it plays in copy order, the ordered copy is what matters, and stays |

## Already verified

| Date | What | Result |
|---|---|---|
| 2026-12-24 | **L-B1** on the owner's BB1 (software "BB1 May 26 2026"), from a FAT32/MBR stick (an old, slow one) filled by `brennan add --device b2` on macOS (0.3.0-dev, D71's fix): Western Stars (13 FLAC, `05 Sleepy Joe's Café`), Tom Petty's Greatest Hits (19 AAC `.m4a`), a one-track MP3 album (`r kelly`), and Radio One's Live Lounge, two compilations whose album tags carry `[Disc 1]` and `[Disc 2]`. *Browse USB A* lists the drive's top, hidden folders included (`.Spotlight-V100`, `b2Export`), then Import | **Passes.** Every album imported; tracks in number order with their titles from the tags (no `NN`); `é` shown as written; `cover.jpg` shown full size while playing; FLAC, AAC and MP3 play. Import **copies** the music: with the stick out, the BB1 reported 73 tracks, 5 albums, 0 on USB (`getWebInfo`). While the stick was in, an album on both showed twice in *Browse Artists* ("Source: Internal + USB"). Not covered: a two-disc album under one title, `_` in names, a short all-lower-case folder (no long name), 24-bit FLAC, Apple Lossless, WAV, a Linux-made stick, a GPT stick, year and genre |
| 2026-12-24 | **L-B2**: the BB1's *Backup to USB A* onto the erased stick, listed on the Mac | **The BB1 writes our layout**: `b2Export/music/Artist/Album/NN Title.ext` and `cover.jpg`, compilations under `Various Artists` as `NN Artist - Title.m4a`, AAC and FLAC kept as they are, plus `b2Export/playlists/` (seven files named after colours). Album folders take the album tag as it is (`Radio One's Live Lounge [Disc 1]`), as `add` names them. **The first backup left 19 tracks empty (0 bytes)** and a 0-byte `temp`, though the BB1 said "All Done"; its own copies were whole (read over NAS), and a second backup onto that stick skipped every name already there, empty or not. A third, onto the stick erased again, was whole: all 75 files the same size as the BB1's own. Likely the slow stick |
| 2026-12-24 | **L-B5** (part): NAS mode (*Settings → Maintenance → Start NAS*). Read-only from the Mac | SMB only (Samba 4.6.11; ports 445 and 139; nothing else but SSH and the web page), share `music`, login `root` / `brennan` (published by Brennan's users; guest refused). Layout `Artist/Album/NN Title.ext` and `cover.jpg`, as under `b2Export/music`, plus an empty `My Albums`. Then a copy in: Belinda Carlisle's *A Place On Earth: The Greatest Hits* (one album title, two discs, 28 AAC), written by `add --device b2` to a disk image and copied file by file into `music/` from macOS. It **appears only after *Scan Disk***, plays from the BB1 (*Source: Internal*) with its cover, and shows as **two albums**, `A Place On Earth The Greatest Hits (Disc 1)` and `(Disc 2)`: the album name is **the folder's** (no colon, disc added), not the tag's. macOS's SMB client left a `._` file beside every file and folder copied (AppleDouble, even with `COPYFILE_DISABLE` and `cp -X`; this Samba has no streams), removed by hand. After the scan, the BB1's own empty `My Albums` folder (there since 16 Dec) shows as an artist, `My Albums [0]`. The BB1's screen is very slow while copying (a single-core Pi Zero, the owner says). Not done yet: a cut-off copy. The BB1's web page also uploads music (`b2cgi.fcgi?upload&artist=…`, one file at a time, into `Artist/Album`, `.flac .mp3 .wav .m4a`, `.jpg`/`.png` as `coverart`), checks a file is there first (`fileExists`) and starts a *Scan Disk*: undocumented by Brennan |
| 2026-12-23 | **L-3** on a JB7, from the restore above: Western Stars (MP3s, `id` file written by `add` on macOS) | **Fails, as §2.0 predicted**: its first track shows "HDD 2/14" (13 tracks); back from it is "1/14 WAV", skipped at once: the JB7 takes our `id` file (no long name) for an unplayable track. The JB7's own Ladykillers starts at 1/23. Names showed from the MP3 tags and file names. → D55: no `id` files from macOS or Windows |
| 2026-12-23 | **L-6** on a JB7: Restore Music from a JB7-made stick to which `brennan add` (macOS app, 0.1.0-dev 22ec1b7) had added 11 albums, 140 tracks, 1.15 GB, all MP3 (copies, conversions to 320k, and a CD-quality WAV rip converted by choice), after the one album already on the JB7 (Ladykillers) was deleted from the stick. The stick also held a stale `MYDB` | Passes: the JB7 copied 140 tracks (its USB source showed 140), and afterwards held **12 albums, 174 songs** (140 MP3), Ladykillers still there. Restore adds; it doesn't replace. The JB7 shows a per-track percentage, not overall progress. Timing not captured (start about 7:40 pm; finished by 8:29 pm, so under about 50 minutes, at least ~0.4 MB/s); whether `MYDB` was read or copied isn't known. Still to check: L-2 (play order) and L-3 (names, year, genre from the `id` files) on these albums |
| 2026-12-23 | `brennan eject` on a FAT32 disk image on macOS, with `.DS_Store` files in `hardfi/music` | Removed; macOS's own `._` partners went with them; ejected; read back, only the music was left |
| 2026-12-22 | Read a JB7-made backup stick (read-only) | Layout `hardfi/music/`, `id` format, CD-format WAVs, raw directory entries. Recorded in `plan.md` §2.0 and §2.0.1 |
| 2026-12-22 | `brennan add` onto a FAT32 disk image on macOS, then read the raw directory entries | `id` first, then the tracks in play order with no `._` entries between them (each is deleted before the next track, and its slot reused); every track has a long-name entry; `intro` became `03 intro.mp3`; the `id` file has no long-name entry (L-3). Recorded in D31 |

---

[Back to the docs index](../README.md)
