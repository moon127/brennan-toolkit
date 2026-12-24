//go:build !darwin

package ui

import (
	"errors"

	"github.com/ncruces/zenity"
)

// pickFolder is the system's own folder dialog, through zenity (D28).
func pickFolder(title, start string) (string, error) {
	path, err := zenity.SelectFile(folderOptions(title, start)...)
	if errors.Is(err, zenity.ErrCanceled) {
		return "", nil
	}
	return path, err
}

// folderOptions are the folder dialog's options: its title, folders only,
// and where it starts.
func folderOptions(title, start string) []zenity.Option {
	opts := []zenity.Option{zenity.Title(title), zenity.Directory()}
	if start != "" {
		opts = append(opts, zenity.Filename(start))
	}
	return opts
}
