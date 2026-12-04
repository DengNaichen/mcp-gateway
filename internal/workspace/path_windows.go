package workspace

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// ResolvePath opens the existing object by its final name. The filesystem
// resolves both junctions and symlinks, including intermediate components.
func ResolvePath(path string) (string, error) {
	if path == "" {
		return "", os.ErrNotExist
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	name, err := windows.UTF16PtrFromString(absolute)
	if err != nil {
		return "", err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	capacity := uint32(512)
	buffer := make([]uint16, capacity)
	for {
		size, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], capacity, 0)
		if err != nil {
			return "", err
		}
		if size == 0 || size >= 32768 {
			return "", os.ErrInvalid
		}
		if size >= capacity {
			capacity = size + 1
			buffer = make([]uint16, capacity)
			continue
		}
		resolved := windows.UTF16ToString(buffer[:size])
		if tail, ok := strings.CutPrefix(resolved, "\\\\?\\UNC\\"); ok {
			resolved = "\\\\" + tail
		} else if tail, ok := strings.CutPrefix(resolved, "\\\\?\\"); ok && len(filepath.VolumeName(tail)) == 2 {
			resolved = tail
		}
		return CleanAnchorPath(resolved), nil
	}
}
