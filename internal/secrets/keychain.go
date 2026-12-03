package secrets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// keychainServiceName holds items the gateway process creates itself
	// through Security.framework. Their access control list trusts only the
	// creating program's code signature, so another program reading the item
	// triggers a system authorization prompt.
	keychainServiceName = "mcp-gateway.credentials.v2"
	// legacyKeychainServiceName holds items earlier versions wrote through
	// /usr/bin/security. Their ACL trusts /usr/bin/security itself, so any
	// same-user process could read them silently. They are only read and
	// removed now, during migration.
	legacyKeychainServiceName = "mcp-gateway.credentials.v1"
	legacyChunkHeaderPrefix   = "chunks:"
)

// Keychain stores the credential collection in the macOS login keychain. The
// account is derived from both the build channel and canonical data path.
//
// The item is created and read in-process through Security.framework, so its
// ACL trusts this program's code signature rather than a shared system tool.
// It also migrates an item left by an earlier version; see
// migratingKeychain.Load.
func Keychain(channel, dir string) (Backend, error) {
	if runtime.GOOS != "darwin" {
		return nil, errors.New("系统钥匙串仅支持 macOS；无界面部署请使用环境变量凭据")
	}
	absolute, err := filepath.Abs(dir)
	if err != nil {
		return nil, errors.New("无法确定凭据数据目录")
	}
	if canonical, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = canonical
	}
	sum := sha256.Sum256([]byte(channel + "\x00" + absolute))
	account := hex.EncodeToString(sum[:])
	return &migratingKeychain{
		native: newSecurityItem(keychainServiceName, account),
		legacy: &legacyKeychain{account: account, service: legacyKeychainServiceName, run: runSecurityTool},
	}, nil
}

// keychainItem is one generic-password item owned by this process.
type keychainItem interface {
	Load() (data []byte, found bool, err error)
	Save(data []byte) error
	Delete() error
}

// legacyStore is the read-and-remove view of an item an earlier version wrote.
type legacyStore interface {
	Load() (data []byte, found bool, err error)
	Remove() error
}

type migratingKeychain struct {
	native keychainItem
	legacy legacyStore
}

// Load migrates an item an earlier version left and then returns the
// process-owned item. Migration fails closed: every failure is returned, so
// the gateway never keeps running on a copy any process can read.
//
// The legacy primary item is the cutover marker. While it exists it is the
// source of truth, so a native item that a failed or interrupted migration
// left behind is overwritten and never trusted:
//
//  1. read the legacy copy; write it natively; read it back and compare.
//  2. delete the legacy primary item (cutover: the native item is now
//     authoritative).
//  3. delete leftover chunk items, highest index first.
//
// Each step is safe to repeat. A failure before step 2 keeps the legacy copy
// as the source for the next start; a failure in step 3 is retried by every
// later load, which serves the verified native copy meanwhile.
func (k *migratingKeychain) Load() ([]byte, error) {
	legacy, found, err := k.legacy.Load()
	if err != nil {
		return nil, err
	}
	if found {
		if err := k.native.Save(legacy); err != nil {
			return nil, migrationError(err)
		}
		got, found, err := k.native.Load()
		if err != nil {
			return nil, migrationError(err)
		}
		if !found || !bytes.Equal(got, legacy) {
			return nil, &Error{Message: "迁移系统钥匙串凭据时校验失败，旧版凭据已保留，请解锁登录钥匙串后重启 MCP Gateway"}
		}
		if err := k.legacy.Remove(); err != nil {
			return nil, err
		}
		return legacy, nil
	}
	data, found, err := k.native.Load()
	if err != nil {
		return nil, err
	}
	// An interrupted cutover can leave chunk items readable by any process.
	if err := k.legacy.Remove(); err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	return data, nil
}

func migrationError(err error) error {
	var se *Error
	if errors.As(err, &se) {
		return &Error{Message: "迁移系统钥匙串凭据失败，旧版凭据已保留：" + se.Message}
	}
	return &Error{Message: "迁移系统钥匙串凭据失败，旧版凭据已保留，请解锁登录钥匙串后重启 MCP Gateway"}
}

func (k *migratingKeychain) Save(data []byte) error {
	if err := k.native.Save(data); err != nil {
		var se *Error
		if errors.As(err, &se) {
			return se
		}
		return &Error{Message: "保存凭据失败，请解锁登录钥匙串并允许 MCP Gateway 访问"}
	}
	return nil
}

// legacyKeychain reads and removes items written by earlier versions through
// /usr/bin/security. Items larger than one interactive input line were split
// into chunk items listed by a manifest in the primary item.
type legacyKeychain struct {
	account string
	service string
	run     func(args []string) ([]byte, error)
}

func (k *legacyKeychain) chunkAccount(index int) string {
	return fmt.Sprintf("%s.%d", k.account, index)
}

func runSecurityTool(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/usr/bin/security", args...) //nolint:gosec // G204: fixed system tool; arguments are internal operations and namespace hashes
	// stderr can echo the command: never forward it.
	return cmd.Output()
}

var errKeychainItemNotFound = errors.New("keychain item not found")

func isSecurityToolNotFound(err error) bool {
	if errors.Is(err, errKeychainItemNotFound) {
		return true
	}
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == 44
}

func (k *legacyKeychain) loadItem(account string) (string, bool, error) {
	data, err := k.run([]string{"find-generic-password", "-a", account, "-s", k.service, "-w"})
	if err != nil {
		if isSecurityToolNotFound(err) {
			return "", false, nil
		}
		return "", false, &Error{Message: "无法读取旧版系统钥匙串凭据，请解锁登录钥匙串后重启 MCP Gateway"}
	}
	return strings.TrimSpace(string(data)), true, nil
}

// deleteItem reports whether the item existed.
func (k *legacyKeychain) deleteItem(account string) (bool, error) {
	if _, err := k.run([]string{"delete-generic-password", "-a", account, "-s", k.service}); err != nil {
		if isSecurityToolNotFound(err) {
			return false, nil
		}
		return false, &Error{Message: "无法删除旧版系统钥匙串凭据条目"}
	}
	return true, nil
}

// Remove deletes the primary item first: that is the cutover, after which a
// leftover chunk is only an exposure to clean up, never a source. Chunks go
// highest index first so an interrupted removal always leaves 0..n-1, which
// the next call finds again.
func (k *legacyKeychain) Remove() error {
	if _, err := k.deleteItem(k.account); err != nil {
		return err
	}
	n := 0
	for {
		exists, err := k.exists(k.chunkAccount(n))
		if err != nil {
			return err
		}
		if !exists {
			break
		}
		n++
	}
	for i := n - 1; i >= 0; i-- {
		if _, err := k.deleteItem(k.chunkAccount(i)); err != nil {
			return err
		}
	}
	return nil
}

// exists queries attributes only; it never reads the secret.
func (k *legacyKeychain) exists(account string) (bool, error) {
	if _, err := k.run([]string{"find-generic-password", "-a", account, "-s", k.service}); err != nil {
		if isSecurityToolNotFound(err) {
			return false, nil
		}
		return false, &Error{Message: "无法读取旧版系统钥匙串凭据条目"}
	}
	return true, nil
}

func parseChunkManifest(raw string) (count int, checksum string, ok bool) {
	rest, found := strings.CutPrefix(raw, legacyChunkHeaderPrefix)
	if !found {
		return 0, "", false
	}
	parts := strings.SplitN(rest, ":", 2)
	if len(parts) != 2 {
		return 0, "", false
	}
	n, err := strconv.Atoi(parts[0])
	if err != nil || n <= 0 || len(parts[1]) != 64 {
		return 0, "", false
	}
	return n, parts[1], true
}

func (k *legacyKeychain) Load() ([]byte, bool, error) {
	raw, found, err := k.loadItem(k.account)
	if err != nil || !found {
		return nil, false, err
	}
	const repair = "，请在「钥匙串访问」中删除对应 " + legacyKeychainServiceName + " 条目后重启"
	if strings.HasPrefix(raw, legacyChunkHeaderPrefix) {
		count, expectedSum, ok := parseChunkManifest(raw)
		if !ok {
			return nil, false, &Error{Message: "系统钥匙串中的凭据索引已损坏" + repair}
		}
		var joined strings.Builder
		for i := range count {
			chunk, chunkFound, chunkErr := k.loadItem(k.chunkAccount(i))
			if chunkErr != nil {
				return nil, false, chunkErr
			}
			if !chunkFound {
				return nil, false, &Error{Message: "系统钥匙串中的凭据分片缺失" + repair}
			}
			joined.WriteString(chunk)
		}
		decoded, err := base64.StdEncoding.DecodeString(joined.String())
		if err != nil {
			return nil, false, &Error{Message: "系统钥匙串中的凭据格式已损坏" + repair}
		}
		sum := sha256.Sum256(decoded)
		if hex.EncodeToString(sum[:]) != expectedSum {
			return nil, false, &Error{Message: "系统钥匙串中的凭据校验失败" + repair}
		}
		return decoded, true, nil
	}
	decoded, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil, false, &Error{Message: "系统钥匙串中的凭据格式已损坏（可能是旧版本超长写入被截断）" + repair}
	}
	return decoded, true, nil
}
