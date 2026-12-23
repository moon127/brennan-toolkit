package ui

import "github.com/ncruces/zenity"

// folderIcon is macOS's own folder icon.
const folderIcon = "/System/Library/CoreServices/CoreTypes.bundle/Contents/Resources/GenericFolderIcon.icns"

// pickerOptions makes the folder dialog's helper (osascript) a normal app,
// which zenity does only when given an icon. Without it the dialog can't
// take focus properly: its sidebar ignores clicks, and the Mac can be left
// with no app able to take focus (D46).
func pickerOptions() []zenity.Option { return []zenity.Option{zenity.WindowIcon(folderIcon)} }
