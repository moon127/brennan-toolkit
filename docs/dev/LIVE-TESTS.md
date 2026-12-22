# Live tests

These checks need a real JB7, a real USB drive, or an operating system CI can't
cover. They're run by hand, by the owner. Record the date and result next to each
one, and note anything odd.

## On the JB7

| # | Steps | Expect |
|---|---|---|
| L-1 | Back up a few albums from the JB7 to an empty FAT32 stick, including a single-artist album | `hardfi/music/Artist   Album/` folders. Note the track file names on the single-artist album |
| L-2 | On a computer, copy an album **one file at a time, in track order, with no pause** into the JB7-made `hardfi/music/` on that stick. Restore or import it on the JB7 and play it | Tracks play in copy order. If they don't, repeat with a 0.5 s pause between files |
| L-3 | Put an `id` file written by a computer (no long-name entry) in an album folder, restore it, and check the album details on the JB7 | The JB7 shows the album name, year and genre from the `id` file |
| L-4 | On Linux, mount a fresh FAT32 stick **with the default options**, create `hardfi/music/Artist   Album/` with a track, and restore it on the JB7 | Does the JB7 accept it? Linux's default `shortname=mixed` writes long-name entries for lowercase names, unlike macOS and Windows |
| L-6 | Note the album count on the JB7. Restore Music from a drive holding one album the JB7 doesn't have | The count goes up by one; nothing already on the JB7 is gone (restore adds, doesn't replace) |
| L-7 | With a drive holding albums in `hardfi/music`, choose USB Functions → Play USB, and try the remote's USB and HDD+USB buttons | Record what plays, in what order, and which names show (the `id` file's or the file names) |
| L-9 | Follow `docs/PREPARE-A-DRIVE.md` step 2 with a fresh FAT32 stick, then again on a JB7 with no music | Check and correct the page: what the display shows during a backup and once it has stopped; whether Stop works on the front panel, the remote, or both, and how long to hold it; that deleting the partial album folder is harmless; and what an empty JB7 does (folders made or not) |

## The edge downloads

| # | Steps | Expect |
|---|---|---|
| L-8 | Download each file from the `edge` pre-release in a browser (so it's quarantined) and open it: the macOS app on Apple silicon and, if possible, an Intel Mac on macOS 13; the Windows app; the Linux build on a desktop | Each opens after the documented first-launch steps (macOS: refused, then System Settings → Privacy & Security → Open Anyway; Windows: More info → Run anyway). `brennan version` shows the commit in the release notes. Then run `brennan scan` on a music folder with no other ffmpeg installed (macOS: run `Brennan Toolkit.app/Contents/MacOS/brennan`): it reads the files with the bundled ffprobe, with no extra security prompt. On macOS, check that `Contents/MacOS/brennan` runs from Terminal after Open Anyway; if it's killed, the docs need an `xattr -dr com.apple.quarantine` step. On Windows, note any Defender warning about `ffmpeg.exe` |

## On Windows

| # | Steps | Expect |
|---|---|---|
| L-5 | On Windows: double-click `Brennan Toolkit.exe`; drag a folder onto it; double-click `brennan.exe`. In Command Prompt and PowerShell, run `brennan version`, then `brennan bogus` followed by `echo %ERRORLEVEL%` (PowerShell: `$LASTEXITCODE`) | The app opens with no console window both times. `brennan.exe` shows a console saying to open `Brennan Toolkit.exe`, and closes on Return. `brennan version` prints the version before the prompt returns; `brennan bogus` prints an error and the exit code is 1 |

## Already verified

| Date | What | Result |
|---|---|---|
| 2026-12-22 | Read a JB7-made backup stick (read-only) | Layout `hardfi/music/`, `id` format, CD-format WAVs, raw directory entries. Recorded in `plan.md` §2.0 and §2.0.1 |

---

[Back to the docs index](../README.md)
