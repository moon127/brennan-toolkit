package settings

import (
	"errors"

	"golang.org/x/sys/windows"
)

// inUse: another program has the file open.
func inUse(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
