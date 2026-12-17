package main

import (
	"errors"
	"path/filepath"
	"unsafe"

	"github.com/gofrs/flock"
	"golang.org/x/sys/windows"
)

// Windows permission bits do not describe access, and LockFileEx needs a file.
// Create a protected, user-only directory and reject existing foreign ACLs.
func sessionLock(dir string) *flock.Flock {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil
	}
	sid := user.User.Sid.String()
	want, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
	if err != nil {
		return nil
	}
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil
	}
	attrs := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: want}
	if err := windows.CreateDirectory(name, &attrs); err != nil && !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil
	}
	flags, err := windows.GetFileAttributes(name)
	if err != nil || flags&(windows.FILE_ATTRIBUTE_DIRECTORY|windows.FILE_ATTRIBUTE_REPARSE_POINT) != windows.FILE_ATTRIBUTE_DIRECTORY {
		return nil
	}
	got, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil || got.String() != want.String() {
		return nil
	}
	return flock.New(filepath.Join(dir, ".lock"))
}
