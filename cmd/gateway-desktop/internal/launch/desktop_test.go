package launch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestParseDesktopFlagsAndPSNFiltering(t *testing.T) {
	addr, custom, data, err := ParseDesktopFlags([]string{"-psn_0_123456"})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if addr != buildinfo.DefaultAddr() || custom || data != "" {
		t.Fatalf("got addr=%q custom=%v data=%q", addr, custom, data)
	}

	addr, custom, data, err = ParseDesktopFlags([]string{"-psn_0_99", "-addr", "127.0.0.1:9900", "-data", "./tmpdata"})
	if err != nil {
		t.Fatalf("unexpected parse error: %v", err)
	}
	if addr != "127.0.0.1:9900" || !custom || data != "./tmpdata" {
		t.Fatalf("got addr=%q custom=%v data=%q", addr, custom, data)
	}
}

func TestResolveDataDir(t *testing.T) {
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), "")
	defaultDir, err := ResolveDataDir("")
	if err != nil {
		t.Fatalf("resolveDataDir default failed: %v", err)
	}
	if !filepath.IsAbs(defaultDir) || filepath.Base(defaultDir) != buildinfo.Current().Slug {
		t.Fatalf("unexpected default data dir: %q", defaultDir)
	}

	tmp := t.TempDir()
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"), tmp)
	envDir, err := ResolveDataDir("")
	if err != nil || envDir != tmp {
		t.Fatalf("expected env dir %q, got %q (err=%v)", tmp, envDir, err)
	}

	explicit := filepath.Join(tmp, "custom")
	got, err := ResolveDataDir(explicit)
	if err != nil || got != explicit {
		t.Fatalf("expected explicit dir %q, got %q (err=%v)", explicit, got, err)
	}
}

func TestMergePATHAndMarkers(t *testing.T) {
	sep := string(os.PathListSeparator)
	merged := mergePATH(
		"/usr/bin"+sep+"/bin",
		"/opt/homebrew/bin"+sep+"/usr/bin/",
		"/usr/local/bin"+sep+"",
	)
	want := strings.Join([]string{"/usr/bin", "/bin", "/opt/homebrew/bin", "/usr/local/bin"}, sep)
	if merged != want {
		t.Fatalf("mergePATH = %q, want %q", merged, want)
	}

	noisy := "Welcome to zsh!\n" + pathBeginMarker + "/opt/homebrew/bin:/usr/bin" + pathEndMarker + "\nbye\n"
	extracted := extractMarkedValue(noisy, pathBeginMarker, pathEndMarker)
	if extracted != "/opt/homebrew/bin:/usr/bin" {
		t.Fatalf("extractMarkedValue = %q", extracted)
	}
}
