package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsSQLitePath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "数据库 中文 路径 #1 %")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "会话 data.db")
	db, err := openDatabase(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`INSERT INTO settings (id, definition) VALUES (1, '{"theme":"dark"}')`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	reader, err := openSQLite(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var definition string
	if err := reader.QueryRow("SELECT definition FROM settings WHERE id = 1").Scan(&definition); err != nil || definition != `{"theme":"dark"}` {
		t.Fatalf("definition = %q, error = %v", definition, err)
	}
}
