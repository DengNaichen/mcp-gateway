package shell

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/clients"
	"gatewaylab/cmd/gateway-desktop/internal/clilink"
	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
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
	link := filepath.Join(dir, buildinfo.Current().CLIAlias)
	if err := clilink.LinkCLI(src, link); err != nil {
		t.Fatal(err)
	}
	if got, err := os.Readlink(link); err != nil || got != src {
		t.Fatalf("new link = %q, %v", got, err)
	}
	if err := clilink.LinkCLI(src, link); err != nil {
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
	if err := clilink.LinkCLI(src, link); err != nil || !clilink.PointsTo(link, src) {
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
	if err := clilink.LinkCLI(src, link); err == nil {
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
	if err := clilink.LinkCLI(src, link); err == nil || !strings.Contains(err.Error(), "Refusing to replace existing file: "+link) {
		t.Fatalf("expected refusal for existing file, got %v", err)
	}
	if got, err := os.ReadFile(link); err != nil || string(got) != "user CLI" {
		t.Fatalf("changed foreign executable: %q, %v", got, err)
	}
}

func TestCLIStatusAndPATHHint(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix PATH installation")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	src := installedTestCLI(t, home)
	localBin := filepath.Join(home, ".local", "bin")
	t.Setenv("PATH", localBin+":/bin:/usr/bin")
	i18n.WithLang(i18n.LangEN, func() {
		u := NewDesktopUI(appstate.NewCore(nil))
		st := u.ClientsState()
		st.LoginPath = "/usr/bin:" + localBin + "-other"
		tester := ui.NewTester(func(c *ui.Context) {
			defer u.EnterHeadlessFrame()()
			u.Clients.RenderClientCLI(c, st)
		}, 900, 300)
		checkHint := func(want bool) {
			t.Helper()
			for _, label := range []string{i18n.T("ops.cli-path-missing"), clients.LocalBinHint, i18n.T("ops.cli-copy-zsh")} {
				if tester.HasText(label) != want {
					t.Fatalf("expected %q visible=%v, got %v", label, want, tester.Texts())
				}
			}
		}
		checkHint(false)
		if tester.HasText("Install to ~/.local/bin") {
			t.Fatal("CLI card still shows the manual installation button")
		}
		if !tester.HasText(i18n.T("ops.cli-link-missing")) {
			t.Fatalf("missing unlinked status: %v", tester.Texts())
		}
		profile := buildinfo.Current()
		if err := clilink.LinkCLI(src, filepath.Join(localBin, profile.CLI)); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if !tester.HasText(profile.CLI) || !tester.HasText(i18n.T("ops.cli-linked")) {
			t.Fatalf("missing compatibility command: %v", tester.Texts())
		}
		if err := clilink.LinkCLI(src, filepath.Join(localBin, profile.CLIAlias)); err != nil {
			t.Fatal(err)
		}
		tester.Frame()
		if !tester.HasText(profile.CLIAlias) || !tester.HasText(i18n.T("ops.cli-linked")) {
			t.Fatalf("missing link status: %v", tester.Texts())
		}
		checkHint(true)
		if err := tester.Click(i18n.T("ops.cli-copy-zsh")); err != nil || tester.Clipboard() != clients.LocalBinHint {
			t.Fatalf("copy PATH hint: %v, clipboard %q", err, tester.Clipboard())
		}
		for _, path := range []string{"/usr/bin:" + localBin + "/", ""} {
			st.LoginPath = path
			tester.Frame()
			checkHint(false)
		}
	})
}
