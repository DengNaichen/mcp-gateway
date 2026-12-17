package clientconfig

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsCodexConfigPathAndCRLF(t *testing.T) {
	home := t.TempDir()
	m := New(home, filepath.Join(home, "receipts"), func(string) string { return "" })
	c, err := m.client(ClientCodex)
	if err != nil {
		t.Fatal(err)
	}
	original := []byte("# keep this line\nmodel = 'test'\n")
	crlf := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")) }
	if err := atomicWrite(c.Path, original); err != nil {
		t.Fatal(err)
	}
	const endpoint = "http://127.0.0.1:8788/mcp"
	if err := m.Write(c.ID, endpoint); err != nil {
		t.Fatal(err)
	}
	data, err := read(c.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Path, crlf(data), 0600); err != nil {
		t.Fatal(err)
	}
	alias := New(home, m.StateDir, func(k string) string {
		if k == "CODEX_HOME" {
			return filepath.ToSlash(strings.ToUpper(filepath.Dir(c.Path)))
		}
		return ""
	})
	aliasClient, err := alias.client(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if status := alias.status(aliasClient, endpoint); !status.CanRevoke {
		t.Fatalf("managed status lost after path alias and CRLF rewrite: %+v", status)
	}
	if err := alias.Update(c.ID, "http://127.0.0.1:9999/mcp"); err != nil {
		t.Fatal(err)
	}
	updated, err := read(c.Path)
	if err != nil || !bytes.Contains(updated, []byte(":9999/mcp")) || bytes.Contains(bytes.ReplaceAll(updated, []byte("\r\n"), nil), []byte("\n")) {
		t.Fatalf("update didn't preserve CRLF: %q (%v)", updated, err)
	}
	if err := alias.Revoke(c.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := read(c.Path); err != nil || !bytes.Equal(got, crlf(original)) {
		t.Fatalf("revoke changed unmanaged bytes: %q (%v)", got, err)
	}
}
