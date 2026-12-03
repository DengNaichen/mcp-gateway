package clients

import (
	"os"
	"path/filepath"
	"testing"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
)

func TestConfigLocationFallback(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "config.json")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, want string
		file       bool
	}{
		{file, file, true}, {root, root, false}, {filepath.Join(root, "missing", "config.json"), root, false},
	} {
		got, isFile, err := appstate.NearestConfigLocation(tc.path)
		if err != nil || got != tc.want || isFile != tc.file {
			t.Fatalf("%s: %s %v %v", tc.path, got, isFile, err)
		}
	}
}
