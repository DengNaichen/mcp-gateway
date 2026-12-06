//go:build darwin || linux

package workspace

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func sameGitDevice(dir, parent string) (bool, error) {
	current, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	next, err := os.Stat(parent)
	if err != nil {
		return false, err
	}
	return current.Sys().(*syscall.Stat_t).Dev == next.Sys().(*syscall.Stat_t).Dev, nil
}

func gitOwnedByUser(_ string, info os.FileInfo) bool {
	return int(info.Sys().(*syscall.Stat_t).Uid) == os.Geteuid()
}

func searchableGitDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir() && unix.Access(path, unix.X_OK) == nil
}

func openGitMetadata(path string) (*os.File, error) {
	// Avoid following a substituted symlink or blocking on a special file.
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}

func gitConfigHome() string { return os.Getenv("HOME") }
