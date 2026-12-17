package workspace

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func sameGitDevice(dir, parent string) (bool, error) {
	current, err := gitDevice(dir)
	if err != nil {
		return false, err
	}
	next, err := gitDevice(parent)
	return current == next, err
}

func gitDevice(path string) (uint32, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	handle, err := windows.CreateFile(name, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return 0, err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return 0, err
	}
	return info.VolumeSerialNumber, nil
}

func gitOwnedByUser(path string, _ os.FileInfo) bool {
	sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	if err != nil {
		return false
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	// Git for Windows handles exceptions such as administrators and shared drives.
	return err == nil && owner != nil && owner.Equals(user.User.Sid)
}

func searchableGitDir(path string) bool {
	info, err := os.Stat(path) //nolint:gosec // G703: only probe whether the workspace path is a directory.
	return err == nil && info.IsDir()
}

func openGitMetadata(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(name, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(handle)
		return nil, os.ErrInvalid
	}
	return os.NewFile(uintptr(handle), path), nil
}

func gitConfigHome() string {
	if home, set := os.LookupEnv("HOME"); set {
		return home
	}
	if drive, path := os.Getenv("HOMEDRIVE"), os.Getenv("HOMEPATH"); drive != "" && path != "" {
		home := drive + path
		systemDir, err := windows.GetSystemDirectory()
		if err == nil && !strings.EqualFold(filepath.Clean(home), systemDir) && searchableGitDir(home) {
			return home
		}
	}
	return os.Getenv("USERPROFILE")
}
