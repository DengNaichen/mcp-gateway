package repos

import (
	"fmt"
	"path/filepath"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderReposLeftColumn(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	theme.ApplyCardElevation(
		ui.Column(c.Key("repos-left-col")).
			Width(284).
			Shrink(0).
			Radius(10).
			Background(theme.SailBgSurface),
	).Clip().Children(func() {
		renderReposGlobalRow(c, st, state)

		theme.SailGroupHeader(c, i18n.T("ops.bound-repos"), len(state.Scopes.Repositories), 16, false)
		if len(state.Scopes.Repositories) == 0 {
			ui.Column(c).FillWidth().Padding(6, 16, 14, 16).Children(func() {
				ui.Text(c, i18n.T("ops.no-bound-repos")).FontSize(12.5).TextColor(theme.SailInkFaint)
			})
		} else {
			for idx, repo := range state.Scopes.Repositories {
				u.renderReposBoundRow(c, st, state, repo, idx < len(state.Scopes.Repositories)-1)
			}
		}

		if len(state.Scopes.Observed) > 0 {
			theme.SailGroupHeader(c, i18n.T("ops.recent-request-unbound"), len(state.Scopes.Observed), 16, false)
			for idx, obs := range state.Scopes.Observed {
				u.renderReposObservedRow(c, st, idx, obs)
			}
		}
	})
}

func renderReposGlobalRow(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	globalSelected := st.SelectedRepoKey == "*"
	globalBtn := ui.ButtonBase(c.Key("repos-sel-global")).
		FillWidth().
		Padding(13, 16).
		Gap(10).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer)
	if globalSelected {
		globalBtn.Background(theme.SailAccentSoft)
	} else if globalBtn.Hovered() {
		globalBtn.Background(theme.SailBgHover)
	}
	globalBtn.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			titleCol := theme.SailInkStrong
			if globalSelected {
				titleCol = theme.SailAccent
			}
			ui.Text(c, i18n.T("ops.global-default")).FontSize(13.5).FontWeight(600).TextColor(titleCol).SingleLine()
			ui.Text(c, i18n.T("ops.unbound-fallback")).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
		})
		sum := globalDefaultServiceSummary(state.Scopes.Rules)
		sumCol := theme.SailInkMuted
		if sum == i18n.T("ops.no-default-service") {
			sumCol = theme.SailInkFaint
		}
		ui.Text(c, sum).FontSize(11.5).FontFeatures("tnum").TextColor(sumCol).Shrink(0).SingleLine()
	})
	if globalBtn.Clicked() {
		st.SelectedRepoKey = "*"
	}
}

func (u *Page) renderReposBoundRow(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	repo apitypes.Repository,
	hasMoreBelow bool,
) {
	selected := st.SelectedRepoKey == repo.ID
	rowWrap := ui.Row(c.Key("repos-row-"+repo.ID)).
		FillWidth().
		Padding(10, 12, 10, 16).
		Gap(6).
		AlignItems(ui.Center)
	if hasMoreBelow {
		rowWrap.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if selected {
		rowWrap.Background(theme.SailAccentSoft)
	} else if rowWrap.Hovered() {
		rowWrap.Background(theme.SailBgHover)
	}

	rowWrap.Children(func() {
		selBtn := ui.ButtonBase(c.Key("repos-sel-" + repo.ID)).
			Grow(1).
			MinWidth(0).
			Gap(8).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Cursor(ui.CursorPointer)
		selBtn.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				nameCol := theme.SailInkStrong
				if selected {
					nameCol = theme.SailAccent
				}
				ui.Text(c, repo.Name).FontSize(13).FontWeight(600).TextColor(nameCol).SingleLine()
				ui.Text(c, shortRemoteHint(repo.RemoteHint)).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
			})
			ui.Text(c, repoBoundServiceSummary(repo.ID, state.Scopes.Rules)).
				FontSize(11.5).
				FontFeatures("tnum").
				TextColor(theme.SailInkMuted).
				Shrink(0).
				SingleLine()
		})
		if selBtn.Clicked() {
			st.SelectedRepoKey = repo.ID
		}

		repoPath := PrimaryRepoPath(repo)
		if repoPath != "" {
			u.renderRepoRevealButton(c, repo.ID, repo.Name, repoPath)
		}
		u.renderRepoMoreMenuButton(c, st, false, repo, repoPath)
	})
}

func (u *Page) renderRepoRevealButton(c *ui.Context, repoID, repoName, repoPath string) {
	revBtn := ui.ButtonBase(c.Key("repos-reveal-"+repoID)).
		Size(24, 24).
		Radius(5).
		Center().
		Cursor(ui.CursorPointer).
		Label(i18n.T("ops.reveal-in-finder-for", repoName)).
		Tooltip(repoPath)
	if revBtn.Hovered() {
		revBtn.Background(theme.SailBgMuted)
	}
	revBtn.Children(func() {
		ui.Icon(c, theme.ClientPathArrow).Size(14, 14).TextColor(theme.SailInkMuted)
	})
	if revBtn.Clicked() {
		u.RunAsync(func() error { return appstate.RevealClientConfig(repoPath) })
	}
}

func (u *Page) renderRepoMoreMenuButton(
	c *ui.Context,
	st *reposPageState,
	sharedAccess bool,
	repo apitypes.Repository,
	repoPath string,
) {
	moreBtn := ui.ButtonBase(c.Key("repos-more-"+repo.ID)).
		Size(24, 24).
		Radius(5).
		Center().
		Cursor(ui.CursorPointer).
		Label(i18n.T("ops.more-actions-for", repo.Name))
	if moreBtn.Hovered() {
		moreBtn.Background(theme.SailBgMuted)
	}
	moreBtn.Children(func() {
		ui.Text(c, "⋯").FontSize(15).TextColor(theme.SailInkMuted)
	})
	moreBtn.PopoverMenuButton(func(menu *ui.Menu) {
		if repoPath != "" && !sharedAccess {
			if menu.Item(i18n.T("ops.reveal-in-finder")).Chosen() {
				u.RunAsync(func() error { return appstate.RevealClientConfig(repoPath) })
			}
		}
		if menu.Item(i18n.T("ops.remove-repo-binding")).Chosen() {
			st.confirmDeleteRepoID = repo.ID
			st.confirmDeleteRepoName = repo.Name
			st.showDeleteConfirm = true
		}
	})
}

func (u *Page) renderReposObservedRow(c *ui.Context, st *reposPageState, idx int, obs apitypes.ObservedRepo) {
	obsKey := obs.Fingerprint
	if obsKey == "" {
		obsKey = fmt.Sprintf("obs-%d", idx)
	}
	isLast := idx == len(u.State.Scopes.Observed)-1
	obsRow := ui.Row(c.Key("repos-obs-"+obsKey)).
		FillWidth().
		Padding(10, 16).
		Gap(8).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween)
	if !isLast {
		obsRow.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	obsRow.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			obsName := strings.TrimSpace(obs.Name)
			if obsName == "" && obs.Root != "" {
				obsName = filepath.Base(obs.Root)
			}
			if obsName == "" {
				obsName = i18n.T("ops.untitled-directory")
			}
			ui.Text(c, obsName).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()

			sub := shortRemoteHint(obs.RemoteHint)
			if obs.RemoteHint == "" && obs.Root != "" {
				sub = obs.Root
			}
			if obs.LastAgent != "" {
				sub = obs.LastAgent + " · " + sub
			}
			ui.Text(c, sub).TruncateMiddle().Tooltip(obs.Root).FontSize(11).TextColor(theme.SailInkMuted).SingleLine()
		})

		if theme.SailSmallButton(c.Key("repos-bind-btn-"+obsKey), i18n.T("ops.bind")).Disabled(st.repoBusy).Clicked() {
			u.bindObservedRepo(st, obs)
		}
	})
}
