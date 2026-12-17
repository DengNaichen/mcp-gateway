package workspace

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

func replaceBundledBinary(staged, target string) error {
	err := os.Rename(staged, target)
	if errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		// Do not unlink or move the known-good binary out of the way. Users
		// can keep running it; the next sync retries once the file is unlocked.
		return fmt.Errorf("could not replace bundled tool %s; close any running copy and retry: %w", target, err)
	}
	return err
}
