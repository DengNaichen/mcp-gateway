package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/egoist/mygo/ui"

	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/i18n"
)

const localBinHint = `echo 'export PATH="$HOME/.local/bin:$PATH"' >> ~/.zshrc`

func cliLinked(src, dir string) bool {
	target, err := os.Readlink(filepath.Join(dir, filepath.Base(src)))
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	return filepath.Clean(target) == src
}

func (u *DesktopUI) renderCLISettings(c *ui.Context, st *settingsState) {
	if runtime.GOOS == "windows" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	cli := buildinfo.Current()
	localBin := filepath.Join(home, ".local", "bin")
	info, err := os.Stat(st.cliPath)
	installed := err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0
	inPath := slices.ContainsFunc(filepath.SplitList(st.loginPath), func(p string) bool {
		return filepath.Clean(p) == localBin
	})
	SailFlushCard(c, func() {
		SailListCardHeader(c, cli.CLI, "~/."+cli.Slug+"/bin/"+cli.CLI, func() {
			if !installed {
				SailQuietStatus(c, i18n.T("ops.cli-missing"), SailWarningInk, SailInkMuted)
			}
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(10, 20).Children(func() {
			pathLabel := "ops.cli-path-missing"
			if st.loginPath == "" {
				pathLabel = "ops.cli-path-unknown"
			} else if inPath {
				pathLabel = "ops.cli-path-present"
			}
			ui.Text(c, i18n.T(pathLabel)).Grow(1).FontSize(12).TextColor(SailInkMuted)
			u.cliLinkButton(c, st, localBin, installed)
			if runtime.GOOS == "darwin" {
				u.cliLinkButton(c, st, systemBin, installed)
			}
		})
		if st.loginPath != "" && !inPath {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Padding(8, 20).BorderWidth(1, 0, 0, 0).BorderColor(SailDivider).Children(func() {
				ui.Text(c, localBinHint).Grow(1).Font("monospace").FontSize(12).Selectable().TextColor(SailInkBody)
				if SailSmallButton(c.Key("cli-copy-path"), i18n.T("common.copy")).Clicked() {
					c.WriteClipboard(localBinHint)
					c.Toast(i18n.T("theme.copied"))
				}
			})
		}
	})
}

func (u *DesktopUI) cliLinkButton(c *ui.Context, st *settingsState, dir string, installed bool) {
	button, label, display := SailSmallPrimaryButton, i18n.T("ops.cli-install"), "~/.local/bin"
	if dir == systemBin {
		button, label, display = SailSmallButton, i18n.T("ops.cli-link-admin"), systemBin
	}
	linked := cliLinked(st.cliPath, dir)
	if linked {
		label = i18n.T("ops.cli-linked", display)
	}
	if button(c.Key(dir), label).Disabled(!installed || linked || st.cliLinkBusy).Clicked() {
		st.cliLinkBusy = true
		u.RunAsync(func() error {
			err := linkCLI(st.cliPath, dir)
			u.updateUI(func() { st.cliLinkBusy = false })
			return err
		})
	}
}
