package clients

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/clilink"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientplugin"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const LocalBinHint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`

func (u *Page) RenderClientCLI(c *ui.Context, st *appstate.ClientsPageState) {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if runtime.GOOS == "windows" {
		renderWindowsCLI(c, clientplugin.BundledCLIPath(home))
		return
	}
	cli := buildinfo.Current()
	localBin := filepath.Join(home, clilink.LocalBinDir)
	rel := clilink.BundledRelativePath()
	src := filepath.Join(home, rel)
	info, err := os.Stat(src)
	installed := err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
	linked := installed && clilink.PointsTo(filepath.Join(localBin, cli.CLI), src)
	inPath := slices.ContainsFunc(filepath.SplitList(st.LoginPath), func(p string) bool {
		return filepath.Clean(p) == localBin
	})
	theme.SailFlushCard(c, func() {
		theme.SailListCardHeader(c, cli.CLI, "~/"+rel, func() {
			switch {
			case linked:
				theme.SailQuietStatus(c, i18n.T("ops.cli-linked"), theme.SailSuccessInk, theme.SailInkMuted)
			case installed:
				theme.SailQuietStatus(c, i18n.T("ops.cli-link-missing"), theme.SailWarningInk, theme.SailInkMuted)
			default:
				theme.SailQuietStatus(c, i18n.T("ops.cli-missing"), theme.SailWarningInk, theme.SailInkMuted)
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

func renderWindowsCLI(c *ui.Context, path string) {
	info, err := os.Stat(path)
	installed := err == nil && info.Mode().IsRegular()
	theme.SailFlushCard(c, func() {
		theme.SailListCardHeader(c, filepath.Base(path), "", func() {
			if !installed {
				theme.SailQuietStatus(c, i18n.T("ops.cli-missing"), theme.SailWarningInk, theme.SailInkMuted)
			}
		})
		if installed {
			ui.Row(c).FillWidth().Padding(14, 20).Children(func() {
				ui.Text(c, path).Font("monospace").FontSize(12).Selectable().TextColor(theme.SailInkBody)
			})
		}
	})
}
