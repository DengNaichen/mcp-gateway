//go:build unix

package cliexec

import (
	"os"
	"syscall"
)

const privateDataDirError = "GitHub CLI requires a gateway-owned data directory with mode 0700"

func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0) //nolint:gosec // Open a gateway-owned path or pinned source. The caller checks the opened descriptor.
}

func isPrivateDataDir(_ *os.File, info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && int64(stat.Uid) == int64(os.Geteuid()) && info.Mode().Perm() == 0o700
}

func createRunDir(path string) (string, error) { return os.MkdirTemp(path, "cliexec-run-") }

func makePrivateDirectory(path string) error { return os.Mkdir(path, 0o700) }

func executableName(name string) string { return name }

func isExecutable(_ string, info os.FileInfo) bool { return info.Mode()&0o111 != 0 }

const snapshotMode = 0500

func isSealedExecutable(info os.FileInfo) bool { return info.Mode().Perm() == 0o500 }

func platformEnvironment(_, _, _ string) []string {
	return []string{"PATH=/usr/bin:/bin", "PAGER=cat", "GIT_CONFIG_GLOBAL=/dev/null"}
}

// Retain the directory descriptor so cleanup cannot restore permissions on
// an unrelated directory if the staged path is renamed.
func sealDirectory(path string) (func(), error) {
	dir, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	info, err := dir.Stat()
	if err == nil && !info.IsDir() {
		err = os.ErrInvalid
	}
	if err == nil {
		err = dir.Chmod(0o500)
	}
	if err != nil {
		_ = dir.Close()
		return nil, err
	}
	return func() {
		_ = dir.Chmod(0o700)
		_ = dir.Close()
	}, nil
}
