package secrets

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsDPAPIPersist(t *testing.T) {
	dir := t.TempDir()
	dev, err := DPAPI("dev", dir)
	if err != nil {
		t.Fatal(err)
	}
	const name = "model"
	want := strings.Repeat("test-key-", 1024)
	store, err := Open(dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Update(map[string]string{name: want}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(map[string]string{name: "replacement"}, func() error { return errors.New("failed commit") }); err == nil {
		t.Fatal("expected commit error")
	}
	reopened, err := Open(dev)
	if err != nil || reopened.Get(name) != want {
		t.Fatal("credential was not restored after rollback", err)
	}
	file := filepath.Join(dir, "credentials-dev.dpapi")
	ciphertext, err := os.ReadFile(file)
	if err != nil || bytes.Contains(ciphertext, []byte(want)) {
		t.Fatal("invalid encrypted payload", err)
	}
	stable, err := DPAPI("stable", dir)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := stable.Load(); len(data) != 0 || err != nil {
		t.Fatal("Stable saw Dev credentials", err)
	}
	// Renaming a snapshot to the other channel cannot bypass isolation.
	if err := os.Rename(file, filepath.Join(dir, "credentials-stable.dpapi")); err != nil {
		t.Fatal(err)
	}
	if _, err := stable.Load(); err == nil {
		t.Fatal("renamed snapshot could be decrypted")
	}
}
