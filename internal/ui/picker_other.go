//go:build !darwin

package ui

import "github.com/ncruces/zenity"

// pickerOptions: only macOS's dialog needs any (see picker_darwin.go).
func pickerOptions() []zenity.Option { return nil }
