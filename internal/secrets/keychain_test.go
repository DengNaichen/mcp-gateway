package secrets

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
)

// fakeItem stands in for the process-owned Security.framework item.
type fakeItem struct {
	data             []byte
	found            bool
	loadErr, saveErr error
	// corrupt makes the read-back differ from what was saved.
	corrupt bool
	saves   int
}

func (f *fakeItem) Load() ([]byte, bool, error) {
	if f.loadErr != nil {
		return nil, false, f.loadErr
	}
	if f.corrupt && f.found {
		return []byte("other"), true, nil
	}
	return bytes.Clone(f.data), f.found, nil
}

func (f *fakeItem) Save(data []byte) error {
	f.saves++
	if f.saveErr != nil {
		return f.saveErr
	}
	f.data, f.found = bytes.Clone(data), true
	return nil
}

func (f *fakeItem) Delete() error { f.data, f.found = nil, false; return nil }

// fakeSecurityTool serves /usr/bin/security calls from a map of legacy items.
type fakeSecurityTool struct {
	t       *testing.T
	items   map[string]string
	findErr error
	// failDelete fails the deletion of matching accounts.
	failDelete       func(account string) bool
	reads, deletions int
}

func (f *fakeSecurityTool) run(args []string) ([]byte, error) {
	switch {
	case len(args) >= 5 && args[0] == "find-generic-password" && args[1] == "-a" && args[3] == "-s":
		if f.findErr != nil {
			return nil, f.findErr
		}
		v, ok := f.items[args[2]]
		if !ok {
			return nil, errKeychainItemNotFound
		}
		if len(args) == 6 && args[5] == "-w" {
			f.reads++
			return []byte(v + "\n"), nil
		}
		if len(args) == 5 {
			return []byte("attributes\n"), nil
		}
	case len(args) == 5 && args[0] == "delete-generic-password" && args[1] == "-a":
		if f.failDelete != nil && f.failDelete(args[2]) {
			return nil, errors.New("locked")
		}
		if _, ok := f.items[args[2]]; !ok {
			return nil, errKeychainItemNotFound
		}
		f.deletions++
		delete(f.items, args[2])
		return nil, nil
	}
	f.t.Fatalf("unexpected security args: %v", args)
	return nil, nil
}

// writeLegacy stores data in the format earlier versions wrote: one base64
// item, or chunk items behind a manifest when chunkLen > 0.
func writeLegacy(items map[string]string, account string, data []byte, chunkLen int) {
	encoded := base64.StdEncoding.EncodeToString(data)
	if chunkLen <= 0 {
		items[account] = encoded
		return
	}
	n := 0
	for offset := 0; offset < len(encoded); offset += chunkLen {
		items[fmt.Sprintf("%s.%d", account, n)] = encoded[offset:min(offset+chunkLen, len(encoded))]
		n++
	}
	sum := sha256.Sum256(data)
	items[account] = fmt.Sprintf("%s%d:%s", legacyChunkHeaderPrefix, n, hex.EncodeToString(sum[:]))
}

const testAccount = "acct"

func newMigrating(t *testing.T) (*migratingKeychain, *fakeItem, *fakeSecurityTool) {
	native := &fakeItem{}
	tool := &fakeSecurityTool{t: t, items: map[string]string{}}
	return &migratingKeychain{native: native, legacy: &legacyKeychain{account: testAccount, service: legacyKeychainServiceName, run: tool.run}}, native, tool
}

func TestKeychainWithoutLegacyItemStartsEmpty(t *testing.T) {
	k, native, tool := newMigrating(t)
	data, err := k.Load()
	if err != nil || data != nil || native.saves != 0 || tool.deletions != 0 {
		t.Fatalf("data=%q err=%v saves=%d deletions=%d", data, err, native.saves, tool.deletions)
	}
}

func TestKeychainMigratesLegacyItems(t *testing.T) {
	payload := []byte(`{"server/a/TOKEN":"test-only-value"}`)
	for name, chunkLen := range map[string]int{"single item": 0, "chunked items": 8} {
		t.Run(name, func(t *testing.T) {
			k, native, tool := newMigrating(t)
			writeLegacy(tool.items, testAccount, payload, chunkLen)
			data, err := k.Load()
			if err != nil || !bytes.Equal(data, payload) {
				t.Fatalf("data=%q err=%v", data, err)
			}
			if !native.found || !bytes.Equal(native.data, payload) {
				t.Fatal("legacy credentials were not rewritten through the process-owned item")
			}
			if len(tool.items) != 0 {
				t.Fatalf("legacy items left readable by any process: %v", keysOf(tool.items))
			}
			// Idempotent: the next start serves the native item without
			// reading or rewriting anything.
			reads, saves := tool.reads, native.saves
			if data, err = k.Load(); err != nil || !bytes.Equal(data, payload) || tool.reads != reads || native.saves != saves {
				t.Fatalf("second load: data=%q err=%v legacy reads=%d saves=%d", data, err, tool.reads-reads, native.saves-saves)
			}
		})
	}
}

// A failed or unverified native write keeps the legacy copy as the source:
// the error is returned, nothing is deleted, and whatever the native item now
// holds is overwritten on the next start instead of being trusted.
func TestKeychainMigrationFailsClosedAndKeepsLegacySource(t *testing.T) {
	payload := []byte(`{"model/a":"test-only-value"}`)
	for name, breakNative := range map[string]func(*fakeItem){
		"save fails":         func(f *fakeItem) { f.saveErr = &Error{Message: "denied"} },
		"read-back fails":    func(f *fakeItem) { f.loadErr = errors.New("denied") },
		"read-back mismatch": func(f *fakeItem) { f.corrupt = true },
	} {
		t.Run(name, func(t *testing.T) {
			k, native, tool := newMigrating(t)
			writeLegacy(tool.items, testAccount, payload, 8)
			legacyItems := len(tool.items)
			breakNative(native)
			if data, err := k.Load(); err == nil || data != nil {
				t.Fatalf("failed migration continued: data=%q err=%v", data, err)
			}
			if tool.deletions != 0 || len(tool.items) != legacyItems {
				t.Fatal("legacy copy removed before the native copy was verified")
			}
			// Restart with a native item holding a corrupt payload: the
			// legacy marker still exists, so legacy stays authoritative.
			*native = fakeItem{data: []byte(`{"model/a":"corrupt"}`), found: true}
			if data, err := k.Load(); err != nil || !bytes.Equal(data, payload) || !bytes.Equal(native.data, payload) || len(tool.items) != 0 {
				t.Fatalf("retry: data=%q err=%v native=%q legacy=%d", data, err, native.data, len(tool.items))
			}
		})
	}
}

// Deleting the legacy primary item is the cutover. If it fails, the next
// start migrates again from the legacy copy.
func TestKeychainMigrationRetriesFailedCutover(t *testing.T) {
	payload := []byte(`{"model/a":"test-only-value"}`)
	k, native, tool := newMigrating(t)
	writeLegacy(tool.items, testAccount, payload, 8)
	tool.failDelete = func(account string) bool { return account == testAccount }
	if _, err := k.Load(); err == nil {
		t.Fatal("cutover failure hidden")
	}
	if _, ok := tool.items[testAccount]; !ok {
		t.Fatal("legacy marker removed")
	}
	tool.failDelete = nil
	if data, err := k.Load(); err != nil || !bytes.Equal(data, payload) || !native.found || len(tool.items) != 0 {
		t.Fatalf("retry: data=%q err=%v legacy=%v", data, err, keysOf(tool.items))
	}
}

// After the cutover, an interrupted chunk cleanup is returned as an error and
// retried by every later load, which serves the verified native copy.
func TestKeychainMigrationRetriesInterruptedChunkCleanup(t *testing.T) {
	payload := []byte(`{"model/a":"test-only-value-long-enough-for-many-chunks"}`)
	k, native, tool := newMigrating(t)
	writeLegacy(tool.items, testAccount, payload, 8)
	chunks := len(tool.items) - 1
	deleted := 0
	tool.failDelete = func(account string) bool {
		if account == testAccount {
			return false
		}
		deleted++
		return deleted > 2 // interrupt after two chunk deletions
	}
	if _, err := k.Load(); err == nil {
		t.Fatal("chunk cleanup failure hidden")
	}
	if _, ok := tool.items[testAccount]; ok {
		t.Fatal("cutover did not happen")
	}
	for i := range chunks - 2 {
		if _, ok := tool.items[fmt.Sprintf("%s.%d", testAccount, i)]; !ok {
			t.Fatalf("leftover chunks are not a prefix: %v", keysOf(tool.items))
		}
	}
	// Still failing: the error keeps surfacing and nothing is read from legacy.
	if _, err := k.Load(); err == nil {
		t.Fatal("repeated cleanup failure hidden")
	}
	tool.failDelete = nil
	reads := tool.reads
	if data, err := k.Load(); err != nil || !bytes.Equal(data, payload) || !native.found {
		t.Fatalf("data=%q err=%v", data, err)
	}
	if tool.reads != reads || len(tool.items) != 0 {
		t.Fatalf("legacy secret reads=%d left=%v", tool.reads-reads, keysOf(tool.items))
	}
}

func TestKeychainReadFailuresDoNotMigrate(t *testing.T) {
	payload := []byte(`{"model/a":"test-only-value"}`)
	t.Run("native read fails", func(t *testing.T) {
		k, native, tool := newMigrating(t)
		native.found, native.data = true, payload
		native.loadErr = &Error{Message: "denied"}
		if _, err := k.Load(); err == nil {
			t.Fatal("native read failure hidden")
		}
		if tool.deletions != 0 || native.saves != 0 {
			t.Fatalf("deletions=%d saves=%d", tool.deletions, native.saves)
		}
	})
	t.Run("legacy read fails", func(t *testing.T) {
		k, native, tool := newMigrating(t)
		writeLegacy(tool.items, testAccount, payload, 0)
		tool.findErr = errors.New("locked")
		if _, err := k.Load(); err == nil {
			t.Fatal("legacy read failure hidden")
		}
		if native.saves != 0 || tool.deletions != 0 {
			t.Fatal("migration continued after a failed read")
		}
	})
}

// UpdateKeys keeps its rollback over the migrated backend: a failed commit
// restores the process-owned item and never resurrects the legacy one.
func TestKeychainStoreRollbackAfterMigration(t *testing.T) {
	k, native, tool := newMigrating(t)
	writeLegacy(tool.items, testAccount, []byte(`{"server/a/TOKEN":"test-only-old"}`), 0)
	s, err := Open(k)
	if err != nil || s.Get("server/a/TOKEN") != "test-only-old" {
		t.Fatal("migrated open failed", err)
	}
	err = s.Update(map[string]string{"server/a/TOKEN": "test-only-new"}, func() error { return errors.New("db failed") })
	if err == nil {
		t.Fatal("commit failure hidden")
	}
	reopened, err := Open(k)
	if err != nil || reopened.Get("server/a/TOKEN") != "test-only-old" || len(tool.items) != 0 || !native.found {
		t.Fatalf("rollback: err=%v value-restored=%v legacy=%d", err, reopened != nil && reopened.Get("server/a/TOKEN") == "test-only-old", len(tool.items))
	}
}

func TestLegacyCorruptionErrorIsPreserved(t *testing.T) {
	// Simulate a truncated legacy base64 payload (3970 % 4 == 2).
	validB64 := base64.StdEncoding.EncodeToString([]byte(`{"k":"` + strings.Repeat("x", 3000) + `"}`))
	k, _, tool := newMigrating(t)
	tool.items[testAccount] = validB64[:3970]
	_, err := Open(k)
	if err == nil || !strings.Contains(err.Error(), "格式已损坏") || !strings.Contains(err.Error(), legacyKeychainServiceName) {
		t.Fatalf("expected specific format-corruption error, got: %v", err)
	}
}

func TestKeychainNamespaceIsolation(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS")
	}
	account := func(channel, dir string) string {
		b, err := Keychain(channel, dir)
		if err != nil {
			t.Fatal(err)
		}
		return b.(*migratingKeychain).legacy.(*legacyKeychain).account
	}
	dir := t.TempDir()
	if stable := account("stable", dir); stable == account("dev", dir) || stable == account("stable", t.TempDir()) {
		t.Fatal("credential namespace collision")
	}
}

// Opt in to exercise the real login keychain. It never touches the
// production mcp-gateway.credentials.v1/v2 services: both the service names
// and the account are random and test-only, and the values are dummies.
func TestSystemKeychainRoundTrip(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("GATEWAY_TEST_KEYCHAIN") != "1" {
		t.Skip("set GATEWAY_TEST_KEYCHAIN=1 on macOS")
	}
	nonce := make([]byte, 8)
	if _, err := rand.Read(nonce); err != nil {
		t.Fatal(err)
	}
	suffix := hex.EncodeToString(nonce)
	account := "test-account-" + suffix
	legacy := &legacyKeychain{account: account, service: "mcp-gateway.test-legacy." + suffix, run: runSecurityTool}
	k := &migratingKeychain{native: newSecurityItem("mcp-gateway.test-native."+suffix, account), legacy: legacy}
	t.Cleanup(func() {
		if err := k.native.Delete(); err != nil {
			t.Error("remove disposable keychain item", err)
		}
		if err := legacy.Remove(); err != nil {
			t.Error("remove disposable legacy item", err)
		}
	})
	legacyValue := []byte(`{"model/a":"test-only-legacy"}`)
	if _, err := runSecurityTool([]string{"add-generic-password", "-a", legacy.account, "-s", legacy.service, "-w", base64.StdEncoding.EncodeToString(legacyValue)}); err != nil {
		t.Fatal("create disposable legacy item", err)
	}
	s, err := Open(k)
	if err != nil || s.Get("model/a") != "test-only-legacy" {
		t.Fatal("migration from a disposable legacy item failed", err)
	}
	if _, found, err := legacy.Load(); err != nil || found {
		t.Fatal("disposable legacy item not removed", err)
	}
	sentinel := "test-only-key-\"-$()-多行\nvalue" + strings.Repeat("-segment", 1024)
	if err = s.Update(map[string]string{"model/a": sentinel}, nil); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(k)
	if err != nil || restored.Get("model/a") != sentinel {
		t.Fatal("real Keychain round trip failed", err)
	}
}

func keysOf(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
