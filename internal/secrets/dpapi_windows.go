package secrets

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type dpapiStore struct {
	path    string
	entropy [sha256.Size]byte
}

// DPAPI encrypts the collection for the current Windows user and binds it
// to the build channel and canonical data directory.
func DPAPI(channel, dir string) (Backend, error) {
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, &Error{Message: "无法确定凭据数据目录"}
	}
	canonical, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, &Error{Message: "无法解析凭据数据目录"}
	}
	return &dpapiStore{
		path:    filepath.Join(canonical, "credentials-"+channel+".dpapi"),
		entropy: sha256.Sum256([]byte("mcp-gateway.credentials.v1\x00" + channel + "\x00" + strings.ToLower(canonical))),
	}, nil
}

func (s *dpapiStore) Load() ([]byte, error) {
	ciphertext, err := os.ReadFile(s.path) //nolint:gosec // path is local instance data
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	const message = "无法读取 Windows 凭据，请使用保存凭据时的 Windows 账户并检查数据目录"
	if err != nil || len(ciphertext) == 0 || uint64(len(ciphertext)) > math.MaxUint32 {
		return nil, &Error{Message: message}
	}
	data := windows.DataBlob{Size: uint32(len(ciphertext)), Data: &ciphertext[0]} //nolint:gosec // size was checked against the DWORD limit
	entropy := windows.DataBlob{Size: sha256.Size, Data: &s.entropy[0]}
	var result windows.DataBlob
	if err := windows.CryptUnprotectData(&data, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &result); err != nil {
		return nil, &Error{Message: message}
	}
	defer freeBlob(result)
	return bytes.Clone(blobBytes(result)), nil
}

func (s *dpapiStore) Save(plaintext []byte) error {
	const message = "无法保存 Windows 凭据，请检查当前 Windows 账户和数据目录"
	if uint64(len(plaintext)) > math.MaxUint32 {
		return &Error{Message: "Windows 凭据数据超出系统存储限制"}
	}
	data := windows.DataBlob{Size: uint32(len(plaintext)), Data: unsafe.SliceData(plaintext)} //nolint:gosec // DPAPI takes a DWORD length and a byte pointer
	entropy := windows.DataBlob{Size: sha256.Size, Data: &s.entropy[0]}
	var result windows.DataBlob
	if err := windows.CryptProtectData(&data, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &result); err != nil {
		return &Error{Message: message}
	}
	defer freeBlob(result)
	if err := writeDPAPIFile(s.path, blobBytes(result)); err != nil {
		return &Error{Message: message}
	}
	return nil
}

func blobBytes(blob windows.DataBlob) []byte {
	return unsafe.Slice(blob.Data, blob.Size) //nolint:gosec // DPAPI returns its allocation and exact byte length
}

func freeBlob(blob windows.DataBlob) {
	clear(blobBytes(blob))
	_, _ = windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(blob.Data)))) //nolint:gosec // DPAPI requires freeing its allocation with LocalFree
}

func writeDPAPIFile(path string, ciphertext []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".credentials-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err := f.Write(ciphertext); err != nil {
		_ = f.Close()
		return err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
