//go:build !windows

package workspace

import "os"

func replaceBundledBinary(staged, target string) error { return os.Rename(staged, target) }
