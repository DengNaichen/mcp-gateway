//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package tui

import "os"

// detectDarkBackground falls back to the dark palette where termenv cannot
// query the terminal.
func detectDarkBackground(*os.File) bool { return true }
