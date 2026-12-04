package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsWorkspaceAnchors(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "Users", "User")
	repo := filepath.Join(base, "Repo")
	child := filepath.Join(repo, "子目录")
	for _, dir := range []string{home, child, repo + "-other"} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	for _, path := range []string{home, filepath.Dir(home), filepath.VolumeName(base) + "\\", "\\\\server\\share\\"} {
		if err := ValidateDirAnchor(path); err == nil {
			t.Errorf("broad anchor accepted: %s", path)
		}
	}
	if !HasPathPrefix("\\\\SERVER\\SHARE\\Repo\\child", "\\\\server\\share\\Repo") ||
		HasPathPrefix("\\\\SERVER\\SHARE\\Repo-old", "\\\\server\\share\\Repo") {
		t.Fatal("UNC comparison lost the volume or component boundary")
	}
	if err := ValidateDirAnchor(repo); err != nil {
		t.Fatal(err)
	}
	if !SameFilePath(repo, strings.ToLower(repo)) {
		t.Fatal("different spelling of the same NTFS path did not match")
	}
	link := filepath.Join(base, "alias")
	out, err := exec.CommandContext(t.Context(), "cmd.exe", "/d", "/c", "mklink", "/j", link, home).CombinedOutput()
	if err != nil {
		t.Fatalf("create junction: %v %s", err, out)
	}
	if err := ValidateDirAnchor(link); err == nil {
		t.Fatal("junction bypassed the broad-directory guard")
	}
}
