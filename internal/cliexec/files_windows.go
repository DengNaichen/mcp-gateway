package cliexec

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const privateDataDirError = "GitHub CLI requires a data directory owned by the current Windows user"

func openNoFollow(path string) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	// Pin the object against writes and renames until the descriptor is closed.
	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		_ = windows.CloseHandle(handle)
		return nil, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		_ = windows.CloseHandle(handle)
		return nil, os.ErrInvalid
	}
	return os.NewFile(uintptr(handle), path), nil
}

func isPrivateDataDir(file *os.File, _ os.FileInfo) bool {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	sd, err := windows.GetSecurityInfo(windows.Handle(file.Fd()), windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := sd.Owner()
	return err == nil && user.User.Sid.Equals(owner)
}

func createRunDir(parent string) (string, error) {
	path := filepath.Join(parent, "cliexec-run-"+rand.Text())
	return path, makePrivateDirectory(path)
}

func makePrivateDirectory(path string) error {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		return err
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	attrs := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	return windows.CreateDirectory(name, &attrs)
}

func executableName(name string) string { return name + ".exe" }

func isExecutable(path string, _ os.FileInfo) bool {
	return strings.EqualFold(filepath.Ext(path), ".exe")
}

// openNoFollow denies write/delete sharing while the anchor is open. A
// read-only attribute would make the temporary copy harder to remove.
const snapshotMode = 0700

func isSealedExecutable(os.FileInfo) bool { return true }

func platformEnvironment(dir, config, temp string) []string {
	systemDir, _ := windows.GetSystemDirectory()
	systemRoot, _ := windows.GetWindowsDirectory()
	return []string{
		"USERPROFILE=" + dir, "APPDATA=" + config, "LOCALAPPDATA=" + config,
		"SYSTEMROOT=" + systemRoot, "TEMP=" + temp, "TMP=" + temp, "PATH=" + systemDir, "GIT_CONFIG_GLOBAL=" + os.DevNull,
	}
}

func sealDirectory(path string) (func(), error) {
	dir, err := openNoFollow(path)
	if err != nil {
		return nil, err
	}
	info, err := dir.Stat()
	if err != nil || !info.IsDir() || !isPrivateDataDir(dir, info) {
		_ = dir.Close()
		return nil, os.ErrInvalid
	}
	return func() { _ = dir.Close() }, nil
}
