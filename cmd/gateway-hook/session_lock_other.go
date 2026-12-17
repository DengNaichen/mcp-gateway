//go:build !windows

package main

import (
	"os"

	"github.com/gofrs/flock"
)

func sessionLock(dir string) *flock.Flock {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return nil
	}
	return flock.New(dir, flock.SetFlag(os.O_RDONLY))
}
