package clients

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/clilink"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const LocalBinHint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`

func CliLinked(src, dir string) bool {
	target, err := os.Readlink(filepath.Join(dir, filepath.Base(src)))
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return filepath.Clean(target) == src
}

func (u *Page) RenderClientCLI(c *ui.Context, st *appstate.ClientsPageState) {
	if runtime.GOOS == "windows" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	cli := buildinfo.Current()
	localBin := filepath.Join(home, ".local", "bin")
	rel := filepath.Join("."+cli.Slug, "bin", cli.CLI)
	src := filepath.Join(home, rel)
	info, err := os.Stat(src)
	installed := err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
	linked := installed && CliLinked(src, localBin)
	inPath := slices.ContainsFunc(filepath.SplitList(st.LoginPath), func(p string) bool {
		return filepath.Clean(p) == localBin
	})
	theme.SailFlushCard(c, func() {
		theme.SailListCardHeader(c, cli.CLI, "~/"+rel, func() {
			if !installed {
				theme.SailQuietStatus(c, i18n.T("ops.cli-missing"), theme.SailWarningInk, theme.SailInkMuted)
			}
			label := i18n.T("ops.cli-install")
			if linked {
				label = i18n.T("ops.cli-linked")
			}
			if theme.SailSmallPrimaryButton(c.Key("cli-install"), label).Disabled(!installed || linked || st.CliLinkBusy).Clicked() {
				st.CliLinkBusy = true
				u.RunAsync(func() error {
					err := clilink.LinkCLI(src, localBin)
					u.UpdateUI(func() { st.CliLinkBusy = false })
					return err
				})
			}
		})
		if linked && st.LoginPath != "" && !inPath {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(14, 20).Children(func() {
				ui.Column(c).Grow(1).Gap(4).Children(func() {
					ui.Text(c, i18n.T("ops.cli-path-missing")).FontSize(12).TextColor(theme.SailInkMuted)
					ui.Text(c, LocalBinHint).Font("monospace").FontSize(12).Selectable().TextColor(theme.SailInkBody)
				})
				if theme.SailSmallButton(c.Key("cli-copy-path"), i18n.T("ops.cli-copy-zsh")).Clicked() {
					c.WriteClipboard(LocalBinHint)
					c.Toast(i18n.T("theme.copied"))
				}
			})
		}
	})
}
