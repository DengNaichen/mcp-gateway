//go:build !windows

package workspace

import "path/filepath"

// ResolvePath returns the path of an existing filesystem object.
func ResolvePath(path string) (string, error) { return filepath.EvalSymlinks(path) }
