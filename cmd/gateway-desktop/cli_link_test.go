package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"

	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/i18n"
)

func installedTestCLI(t *testing.T, home string) string {
	t.Helper()
	p := buildinfo.Current()
	src := filepath.Join(home, "."+p.Slug, "bin", p.CLI)
	if err := os.MkdirAll(filepath.Dir(src), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("CLI"), 0o755); err != nil {
		t.Fatal(err)
	}
	return src
}

func TestLinkCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH installation")
	}
	home := filepath.Join(t.TempDir(), "Dev's $HOME")
	src := installedTestCLI(t, home)
	dir := filepath.Join(home, ".local", "bin")
	link := filepath.Join(dir, filepath.Base(src))
	if err := linkCLI(src, dir); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(link); err != nil || got != src {
		t.Fatalf("new link = %q, %v", got, err)
	}
	if err := linkCLI(src, dir); err != nil {
		t.Fatalf("repeat install: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	stale, err := filepath.Rel(dir, filepath.Join(filepath.Dir(src), "old-cli"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(stale, link); err != nil {
		t.Fatal(err)
	}
	if err := linkCLI(src, dir); err != nil || !cliLinked(src, dir) {
		t.Fatalf("replace stale managed link: %v", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Dir(src) + "-other/cli"
	if err := os.MkdirAll(filepath.Dir(foreign), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, link); err != nil {
		t.Fatal(err)
	}
	if err := linkCLI(src, dir); err == nil {
		t.Fatal("accepted foreign symlink")
	}
	if got, err := os.Readlink(link); err != nil || got != foreign {
		t.Fatalf("changed foreign link to %q: %v", got, err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(link, []byte("user CLI"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := linkCLI(src, dir); err == nil {
		t.Fatal("accepted foreign executable")
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "user CLI" {
		t.Fatalf("changed foreign executable: %q, %v", got, err)
	}
}

func TestCLISettingsInstallAndCopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH installation")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := installedTestCLI(t, home)
	localBin := filepath.Join(home, ".local", "bin")
	t.Setenv("PATH", localBin+":/bin:/usr/bin")
	i18n.WithLang(i18n.LangEN, func() {
		u := NewDesktopUI(nil)
		st := u.settingsState()
		st.cliPath, st.loginPath = src, "/usr/bin:"+localBin+"-other"
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.enterHeadlessFrame()()
			u.renderCLISettings(c, st)
		}, 900, 300)
		if !tester.HasText(localBinHint) {
			t.Fatal("missing PATH hint")
		}
		if err := tester.Click(i18n.T("common.copy")); err != nil || tester.Clipboard() != localBinHint {
			t.Fatalf("copy PATH hint: %v, clipboard %q", err, tester.Clipboard())
		}
		if err := tester.Click(i18n.T("ops.cli-install")); err != nil {
			t.Fatal(err)
		}
		waitSettingsIdle(t, tester, u)
		if !cliLinked(src, localBin) || !tester.HasText(i18n.T("ops.cli-linked", "~/.local/bin")) {
			t.Fatalf("install did not update link status: %v", tester.Texts())
		}
		st.loginPath = "/usr/bin:" + localBin + "/"
		tester.Frame()
		if tester.HasText(localBinHint) || !tester.HasText(i18n.T("ops.cli-path-present")) {
			t.Fatalf("incorrect login PATH status: %v", tester.Texts())
		}
		if _, err := os.Stat(filepath.Join(home, ".zshrc")); !os.IsNotExist(err) {
			t.Fatal("install or copy modified .zshrc")
		}
	})
}
