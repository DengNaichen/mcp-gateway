package remote

import (
	"errors"

	"golang.org/x/sys/windows"
)

func connectionRefused(err error) bool { return errors.Is(err, windows.WSAECONNREFUSED) }
func connectionReset(err error) bool   { return errors.Is(err, windows.WSAECONNRESET) }
func pipeClosed(err error) bool {
	return errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA)
}
