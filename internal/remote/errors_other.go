//go:build !windows

package remote

import (
	"errors"
	"syscall"
)

func connectionRefused(err error) bool { return errors.Is(err, syscall.ECONNREFUSED) }
func connectionReset(err error) bool   { return errors.Is(err, syscall.ECONNRESET) }
func pipeClosed(err error) bool        { return errors.Is(err, syscall.EPIPE) }
