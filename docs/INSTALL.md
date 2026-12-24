# Install Brennan Toolkit

This page shows you how to download Brennan Toolkit, open it the first time, and
set up the `brennan` command for the terminal. There's one download for each
kind of computer, and nothing else to install: the tools it needs to convert
music come with it.

Words you don't know are in the [glossary](GLOSSARY.md).

## Before you start

- **A Mac with macOS 13 (Ventura) or later**, a **Windows PC** (64-bit, which
  almost all are), or a **Linux computer**, such as a Raspberry Pi running
  Raspberry Pi OS Bookworm, Debian 12 or Ubuntu 22.04, or newer.
- **About 100 MB of free space.**

## Download it

Go to the
[latest release](https://github.com/moon127/brennan-toolkit/releases/latest)
and, under **Assets**, click the file for your computer:

| Your computer | Download |
|---|---|
| Mac (Intel or Apple silicon) | `brennan-macos-universal.zip` |
| Windows PC | `brennan-windows-x64.zip` |
| Linux on a PC | `brennan-linux-x64.tar.gz` |
| Linux on a Raspberry Pi or other ARM computer | `brennan-linux-arm64.tar.gz` |

Not sure which Linux? On a Raspberry Pi choose `arm64`; otherwise `x64`.
Windows on an ARM PC isn't tested, but the Windows download may run there.

Leave the other files alone: the `.sha256` files are for
[checking the download](#check-the-download), and the `ffmpeg` source is there
for its licence.

## Install it on a Mac

1. Open your **Downloads** folder. Safari unzips the download for you; if you
   see `brennan-macos-universal.zip` instead, double-click it.
2. Open the `brennan-macos-universal` folder and drag **Brennan Toolkit** into
   your **Applications** folder.
3. Double-click **Brennan Toolkit** in Applications. The first time, your Mac
   says it can't check it for malware, because Brennan Toolkit isn't registered
   with Apple. Click **Done** (or **OK**). Don't click **Move to Trash**.
4. Open **System Settings → Privacy & Security**, scroll down to the message
   about Brennan Toolkit, and click **Open Anyway**. Enter your password if
   asked, then click **Open Anyway** again.

   On macOS 13 or 14 you can instead hold **Control**, click Brennan Toolkit,
   choose **Open**, then **Open** again.

**Success** looks like the Brennan Toolkit window, asking "What would you like to
do?", with **Add music to my JB7**. From then on it opens with a double-click, like any other app.

## Install it on Windows

1. Open your **Downloads** folder, right-click `brennan-windows-x64.zip` and
   choose **Extract All…**, then **Extract**. Don't run it from inside the zip:
   it can't find its converter there.
2. Windows makes a `brennan-windows-x64` folder with another
   `brennan-windows-x64` folder inside it. Move the inner one somewhere to keep
   it, such as your Documents folder. Keep everything in it together.
3. Double-click **Brennan Toolkit** (`Brennan Toolkit.exe`) in that folder, not
   **brennan**, the command-line version (Windows may hide the `.exe`). The
   first time, Windows may say "Windows protected your PC", because Brennan
   Toolkit is new and not from a registered publisher. Click **More info**, then
   **Run anyway**.

**Success** looks like the Brennan Toolkit window. To start it from the Start
menu, right-click `Brennan Toolkit.exe` and choose **Pin to Start**.

The folder also holds `brennan.exe`: that's the command-line version, for the
terminal. Double-clicking it opens a window that says so: press **Enter** to
close it.

## Install it on Linux

1. Unpack the download and move the folder somewhere to keep it, for example:

   ```
   tar -xzf ~/Downloads/brennan-linux-x64.tar.gz -C ~
   ```

   On a Raspberry Pi, the file and folder are `brennan-linux-arm64` instead,
   here and below. Keep everything in the folder together.
2. Start the app with `~/brennan-linux-x64/brennan` (`brennan-linux-arm64` on a
   Raspberry Pi). With no command after it, it opens the app's window.

**Success** looks like the Brennan Toolkit window. The window needs a desktop
session: over SSH, or on a computer with no desktop, use the
[commands](CLI.md) instead. There's no menu entry for it yet: start it from a
terminal, or add one with your desktop's menu editor.

## Use the `brennan` command in a terminal

Only the command-line pages need this: the app works without it. Some things,
such as [checking your library](CHECK-YOUR-LIBRARY.md) and
[finding mistakes in your tags](FIX-MY-MUSIC.md), are done with the `brennan`
command for now. Set it up once, so typing `brennan` works in any terminal
window:

- **Mac:** open **Terminal** (in Applications → Utilities) and paste this, then
  press **Return** and enter your Mac login password (nothing shows as you type
  it; `sudo` asks for it because `/usr/local/bin` belongs to the system):

  ```
  sudo mkdir -p /usr/local/bin && sudo ln -sf "/Applications/Brennan Toolkit.app/Contents/MacOS/brennan" /usr/local/bin/brennan
  ```

  Open a new Terminal window and type `brennan version` to check. If you moved
  Brennan Toolkit out of Applications, run it again with the new place.
- **Windows:** in the `brennan-windows-x64` folder, click the address bar, type
  `cmd` and press **Enter**. A Command Prompt opens there, and `brennan` works
  in it. Type `brennan version` to check. (In PowerShell, type `.\brennan`
  instead. To have `brennan` in every window, add the folder to your `Path`:
  search the Start menu for **Edit environment variables for your account**,
  select **Path**, click **Edit**, then **New**, and paste the folder's
  location.)
- **Linux:** link it into a folder on your `PATH`, then open a new terminal:

  ```
  mkdir -p ~/.local/bin && ln -sf ~/brennan-linux-x64/brennan ~/.local/bin/brennan
  ```

  If `~/.local/bin` didn't exist before, log out and back in first (your
  terminal adds it to `PATH` only if it's there when you log in). Then type
  `brennan version` to check.

Use a link (as above), not a copy: `brennan` finds its converter in its own
folder.

## Update to a new version

Download the new version as above and put it in place of the old one: on a Mac,
drag it into Applications and choose **Replace**; on Windows and Linux, replace
the old folder. Your settings are kept, and the `brennan` command set up above
keeps working. On a Mac you may need to click **Open Anyway** again.

`brennan version` shows the version you have.

## Uninstall it

Delete the app (Mac: drag **Brennan Toolkit** from Applications to the Bin) or
its folder (Windows, Linux), and the `brennan` link if you made one
(`sudo rm /usr/local/bin/brennan` on a Mac, `rm ~/.local/bin/brennan` on Linux).
Your music, and any USB drives you added to, aren't touched.

Your settings are kept in a `Brennan Toolkit` folder, in case you install it
again. To remove them too, delete that folder:

- Mac: `~/Library/Application Support/Brennan Toolkit`
- Windows: `%AppData%\Brennan Toolkit` (type it into File Explorer's address
  bar)
- Linux: `~/.config/Brennan Toolkit` (or under `$XDG_CONFIG_HOME`, if that's set)

This also deletes the record of tag fixes, so `brennan fix --undo` can't put
them back afterwards: put back any runs you want first.

## If something goes wrong

- **Mac: "Brennan Toolkit is damaged and can't be opened"**: the download was
  cut short or the app was copied in pieces. Delete it, download it again, and
  drag the whole app into Applications.
- **Mac: no Open Anyway button**: it appears only for about an hour after you
  first try to open the app. Double-click Brennan Toolkit again, then look in
  **Privacy & Security** straight away.
- **Mac: typing `brennan` in Terminal says it can't be opened, or `zsh: killed`**:
  open the app once with a double-click first, as in [Install it on a Mac](#install-it-on-a-mac),
  so your Mac allows it. `zsh: killed` also means the `brennan` program was
  copied out of the app: link it instead, as in
  [Use the `brennan` command](#use-the-brennan-command-in-a-terminal).
- **Windows: "Windows protected your PC" with no Run anyway button**: click
  **More info** first. If your PC is managed by work or school, it may not let
  you run new programs.
- **Windows or Linux: it says it can't find ffmpeg**: the program was moved out
  of its folder, or run from inside the zip. Keep `ffmpeg` and `ffprobe` beside
  it.
- **Linux: `error while loading shared libraries: libGL.so.1`** (or
  `libwayland-client.so.0`): a computer with no desktop may not have the
  graphics libraries it needs, even for commands. Install them, for example on
  Raspberry Pi OS or Debian: `sudo apt install libgl1 libwayland-client0`.
- **Linux: ``version `GLIBC_2.34' not found``** (or another `GLIBC_2.x`): your
  Linux is too old. You need Debian 12, Raspberry Pi OS Bookworm, Ubuntu 22.04
  or newer.

## Advanced

### Check the download

Each file has a `.sha256` file beside it with its SHA-256 checksum. To check the
file you downloaded, put both in one folder and run:

- Mac: `shasum -a 256 -c brennan-macos-universal.zip.sha256`
- Linux: `sha256sum -c brennan-linux-x64.tar.gz.sha256`
- Windows (PowerShell):
  `(Get-FileHash brennan-windows-x64.zip).Hash -eq (Get-Content brennan-windows-x64.zip.sha256).Split()[0]`

`OK` (or `True` on Windows) means the file is exactly the one that was built.

### Why the warnings

Brennan Toolkit is a free community project, and its builds aren't signed with
a paid Apple or Microsoft certificate, so both warn the first time. The builds
are made by GitHub Actions from the public source, and each one's checksum is
published with it. On a Mac, if you'd rather use the terminal than System
Settings, `xattr -dr com.apple.quarantine "/Applications/Brennan Toolkit.app"`
removes the download mark that causes the warning.

### Test builds

Every change that passes the tests is also published as a test build, the
[edge pre-release](https://github.com/moon127/brennan-toolkit/releases/tag/edge).
It has the newest features and the newest bugs: use the latest release unless
you want to try something not yet released.

---

[Back to the docs index](README.md)
