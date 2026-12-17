package main

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func currentParentProcessName() string {
	// Getppid obtains the Windows parent PID from process information.
	pid := uint32(os.Getppid()) //nolint:gosec // Windows process IDs are DWORDs.
	if pid == 0 {
		return ""
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer func() { _ = windows.CloseHandle(process) }()
	var image [32768]uint16
	size := uint32(len(image))
	if err := windows.QueryFullProcessImageName(process, 0, &image[0], &size); err != nil {
		return ""
	}
	return filepath.Base(windows.UTF16ToString(image[:size]))
}
