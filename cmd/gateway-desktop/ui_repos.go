package main

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type scopeAgentMeta struct {
	ID   string
	Name string
}

var scopeAgents = []scopeAgentMeta{
	{ID: "codex", Name: "Codex CLI"},
	{ID: "claude", Name: "Claude Code"},
	{ID: "cursor", Name: "Cursor"},
	{ID: "opencode", Name: "OpenCode v2"},
	{ID: "pi", Name: "Pi"},
	{ID: "antigravity", Name: "Antigravity"},
}

var scopeAgentNames = func() []string {
	out := make([]string, len(scopeAgents))
	for i, a := range scopeAgents {
		out[i] = a.Name
	}
	return out
}()

func agentDisplayName(id string) string {
	for _, a := range scopeAgents {
		if a.ID == id {
			return a.Name
		}
	}
	if id == "" || id == "*" {
		return ""
	}
	return id
}

func agentIndex(id string) int {
	for i, a := range scopeAgents {
		if a.ID == id {
			return i
		}
	}
	return 0
}

type ruleDraft struct {
	grants           []apitypes.ServiceGrant
	dirty            bool
	expandedServerID string
	saving           bool
}

type reposPageState struct {
	viewMode        int    // 0: matrix (default), 1: single repository detail
	selectedRepoKey string // "*" or ScopeRepository.ID

	modeBusy           bool
	repoBusy           bool
	matrixBusy         bool
	columnsPopoverOpen bool

	confirmDeleteRepoID   string
	confirmDeleteRepoName string
	showDeleteConfirm     bool

	drafts map[string]*ruleDraft // key: repoKey

	policy *policyRulesState
}

func (u *DesktopUI) reposState() *reposPageState {
	if u.repos == nil {
		u.repos = &reposPageState{
			selectedRepoKey: "*",
			drafts:          make(map[string]*ruleDraft),
		}
	}
	return u.repos
}

func cloneGrants(in []apitypes.ServiceGrant) []apitypes.ServiceGrant {
	if len(in) == 0 {
		return []apitypes.ServiceGrant{}
	}
	out := make([]apitypes.ServiceGrant, len(in))
	for i, g := range in {
		access := strings.ToLower(strings.TrimSpace(g.Access))
		if access != "rw" {
			access = "ro"
		}
		var toolIDs []string
		if len(g.ToolIDs) > 0 {
			toolIDs = slices.Clone(g.ToolIDs)
		}
		out[i] = apitypes.ServiceGrant{
			ServerID: g.ServerID,
			Access:   access,
			ToolIDs:  toolIDs,
		}
	}
	return out
}

func findScopeRule(rules []apitypes.ScopeRule, repoKey string) (*apitypes.ScopeRule, bool) {
	for i := range rules {
		if rules[i].RepoKey == repoKey {
			return &rules[i], true
		}
	}
	return nil, false
}

func (st *reposPageState) ensureDraft(rules []apitypes.ScopeRule, repoKey string) *ruleDraft {
	d, ok := st.drafts[repoKey]
	saved, hasSaved := findScopeRule(rules, repoKey)
	if !ok {
		var initial []apitypes.ServiceGrant
		if hasSaved {
			initial = cloneGrants(saved.Grants)
		} else {
			initial = []apitypes.ServiceGrant{}
		}
		d = &ruleDraft{
			grants: initial,
		}
		st.drafts[repoKey] = d
		return d
	}
	if !d.dirty && !d.saving {
		if hasSaved {
			d.grants = cloneGrants(saved.Grants)
		} else {
			d.grants = []apitypes.ServiceGrant{}
		}
	}
	return d
}

func shortRemoteHint(remote string) string {
	r := strings.TrimSpace(remote)
	if r == "" {
		return i18n.T("ops.local-repos")
	}
	r = strings.TrimSuffix(r, ".git")
	for _, prefix := range []string{"https://", "http://", "ssh://", "git://"} {
		r = strings.TrimPrefix(r, prefix)
	}
	if at := strings.IndexByte(r, '@'); at >= 0 {
		r = r[at+1:]
	}
	// Convert git@host:owner/repo style to host/owner/repo
	if colon := strings.IndexByte(r, ':'); colon > 0 && !strings.Contains(r[:colon], "/") {
		tail := r[colon+1:]
		isPort := len(tail) > 0 && tail[0] >= '0' && tail[0] <= '9'
		if !isPort {
			r = r[:colon] + "/" + tail
		}
	}
	parts := strings.Split(strings.Trim(r, "/"), "/")
	if len(parts) >= 3 && (parts[0] == "github.com" || parts[0] == "gitlab.com" || parts[0] == "bitbucket.org") {
		return strings.Join(parts[1:], "/")
	}
	return r
}

func primaryRepoPath(repo apitypes.Repository) string {
	for _, p := range repo.RootPaths {
		if strings.TrimSpace(p) != "" {
			return strings.TrimSpace(p)
		}
	}
	for _, p := range repo.GitCommonDirs {
		if strings.TrimSpace(p) != "" {
			if filepath.Base(p) == ".git" {
				return filepath.Dir(p)
			}
			return strings.TrimSpace(p)
		}
	}
	return ""
}

func repoBoundServiceSummary(repoID string, rules []apitypes.ScopeRule) string {
	if r, ok := findScopeRule(rules, repoID); ok {
		if len(r.Grants) == 0 {
			return i18n.T("ops.no-service")
		}
		return i18n.T("ops.services-count", len(r.Grants))
	}
	if g, ok := findScopeRule(rules, "*"); ok && len(g.Grants) > 0 {
		return i18n.T("ops.inherited-count", len(g.Grants))
	}
	return i18n.T("ops.no-service")
}

func globalDefaultServiceSummary(rules []apitypes.ScopeRule) string {
	if r, ok := findScopeRule(rules, "*"); ok && len(r.Grants) > 0 {
		return i18n.T("ops.services-count", len(r.Grants))
	}
	return i18n.T("ops.no-default-service")
}

// --- Deterministic Local Scope Policy Evaluator (mirrors backend precedence) ---

func resolveEffectiveScopeRule(scopes apitypes.ScopeOverview, repoKey string) (grants []apitypes.ServiceGrant, matchedRepo, sourceLabel string) {
	if repoKey != "" && repoKey != "*" {
		if r, ok := findScopeRule(scopes.Rules, repoKey); ok {
			return r.Grants, repoKey, i18n.T("ops.repo-default")
		}
	}
	if r, ok := findScopeRule(scopes.Rules, "*"); ok {
		if len(r.Grants) == 0 {
			return r.Grants, "*", i18n.T("ops.no-permission")
		}
		return r.Grants, "*", i18n.T("ops.global-default")
	}
	return nil, "*", i18n.T("ops.no-permission")
}

func scopeGrantAllowsTool(grants []apitypes.ServiceGrant, t apitypes.Tool) bool {
	for _, g := range grants {
		if g.ServerID != t.ServerID {
			continue
		}
		if strings.ToLower(strings.TrimSpace(g.Access)) != "rw" && !t.ReadOnly {
			return false
		}
		if len(g.ToolIDs) > 0 && !slices.Contains(g.ToolIDs, t.ID) {
			return false
		}
		return true
	}
	return false
}

// --- Main Repos View (`仓库绑定`) ---

func (u *DesktopUI) renderRepos(c *ui.Context) {
	if u.State == nil {
		return
	}
	state := u.State
	st := u.reposState()

	// Consume cross-page selection handoff.
	if repoKey := u.consumePendingRepoKey(); repoKey != "" {
		st.selectedRepoKey = repoKey
		st.viewMode = 1
	}
	if st.selectedRepoKey == "" {
		st.selectedRepoKey = "*"
	}

	// Ensure selected repository still exists if not "*".
	var selectedRepo *apitypes.Repository
	if st.selectedRepoKey != "*" {
		for i := range state.Scopes.Repositories {
			if state.Scopes.Repositories[i].ID == st.selectedRepoKey {
				selectedRepo = &state.Scopes.Repositories[i]
				break
			}
		}
		if selectedRepo == nil {
			st.selectedRepoKey = "*"
		}
	}

	// Render modals.
	u.renderHookSnippetModal(c)
	if st.showDeleteConfirm && st.confirmDeleteRepoID != "" {
		targetID := st.confirmDeleteRepoID
		targetName := st.confirmDeleteRepoName
		switch ui.AlertDialog(
			c,
			&st.showDeleteConfirm,
			i18n.T("ops.remove-repo-confirm-title", targetName),
			i18n.T("ops.remove-repo-confirm-body"),
			i18n.T("ops.cancel"),
			i18n.T("ops.remove-binding"),
		) {
		case 1:
			u.deleteBoundRepository(st, targetID, targetName)
		}
	}

	// 1. Top Header: Title, Enforce Switch, Manual Hook Button, Add Local Repo Button.
	enforceVal := state.Scopes.Enforce
	SailSectionHeader(c, i18n.T("ops.repos-title"), "", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 10).Radius(6).Background(SailBgSubtle).Children(func() {
			sw := ui.Switch(c.Key("repos-enforce-sw"), &enforceVal).
				Disabled(st.modeBusy).
				Label(i18n.T("ops.enable-repo-isolation"))
			ui.Text(c, i18n.T("ops.enable-repo-isolation")).FontSize(12.5).FontWeight(500).TextColor(SailInkStrong).SingleLine()
			if sw.Changed() {
				u.toggleScopeEnforceMode(st, enforceVal)
			}
		})

		if SailButton(c.Key("repos-hook-btn"), i18n.T("ops.manual-hook-config")).Clicked() {
			u.OpenHookSnippetModal("claude")
		}

		addLbl := i18n.T("ops.add-local-repo")
		if st.repoBusy {
			addLbl = i18n.T("ops.adding")
		}
		if SailPrimaryButton(c.Key("repos-add-repo-btn"), addLbl).Disabled(st.repoBusy).Clicked() {
			u.pickAndBindLocalRepo(st)
		}
	})

	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Segmented(c.Key("repos-view-mode"), &st.viewMode, i18n.T("ops.matrix-view"), i18n.T("ops.single-repo-detail")).Label(i18n.T("ops.repo-view"))
		if st.viewMode == 0 {
			u.renderRepoMatrixToolbar(c.Key("repos-matrix-toolbar"), st, state)
		}
	})
	if st.viewMode == 0 {
		u.renderReposMatrix(c.Key("repos-matrix"), st, state)
		u.renderPolicyRulesSection(c.Key("repos-policy"), st, state)
		return
	}

	// 2. Master-Detail Split Layout (Left ~280px Flush List + Right Detail Column).
	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(22).Children(func() {
		u.renderReposLeftColumn(c, st, state)
		u.renderReposRightColumn(c, st, state, selectedRepo)
	})
}

func (u *DesktopUI) renderReposLeftColumn(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	applyCardElevation(
		ui.Column(c.Key("repos-left-col")).
			Width(284).
			Shrink(0).
			Radius(10).
			Background(SailBgSurface),
	).Clip().Children(func() {
		renderReposGlobalRow(c, st, state)

		SailGroupHeader(c, i18n.T("ops.bound-repos"), len(state.Scopes.Repositories), 16, false)
		if len(state.Scopes.Repositories) == 0 {
			ui.Column(c).FillWidth().Padding(6, 16, 14, 16).Children(func() {
				ui.Text(c, i18n.T("ops.no-bound-repos")).FontSize(12.5).TextColor(SailInkFaint)
			})
		} else {
			for idx, repo := range state.Scopes.Repositories {
				u.renderReposBoundRow(c, st, state, repo, idx < len(state.Scopes.Repositories)-1)
			}
		}

		if len(state.Scopes.Observed) > 0 {
			SailGroupHeader(c, i18n.T("ops.recent-request-unbound"), len(state.Scopes.Observed), 16, false)
			for idx, obs := range state.Scopes.Observed {
				u.renderReposObservedRow(c, st, idx, obs)
			}
		}
	})
}

func renderReposGlobalRow(c *ui.Context, st *reposPageState, state *apitypes.Bootstrap) {
	globalSelected := st.selectedRepoKey == "*"
	globalBtn := ui.ButtonBase(c.Key("repos-sel-global")).
		FillWidth().
		Padding(13, 16).
		Gap(10).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer)
	if globalSelected {
		globalBtn.Background(SailAccentSoft)
	} else if globalBtn.Hovered() {
		globalBtn.Background(SailBgHover)
	}
	globalBtn.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			titleCol := SailInkStrong
			if globalSelected {
				titleCol = SailAccent
			}
			ui.Text(c, i18n.T("ops.global-default")).FontSize(13.5).FontWeight(600).TextColor(titleCol).SingleLine()
			ui.Text(c, i18n.T("ops.unbound-fallback")).FontSize(11.5).TextColor(SailInkMuted).SingleLine()
		})
		sum := globalDefaultServiceSummary(state.Scopes.Rules)
		sumCol := SailInkMuted
		if sum == i18n.T("ops.no-default-service") {
			sumCol = SailInkFaint
		}
		ui.Text(c, sum).FontSize(11.5).FontFeatures("tnum").TextColor(sumCol).Shrink(0).SingleLine()
	})
	if globalBtn.Clicked() {
		st.selectedRepoKey = "*"
	}
}

func (u *DesktopUI) renderReposBoundRow(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	repo apitypes.Repository,
	hasMoreBelow bool,
) {
	selected := st.selectedRepoKey == repo.ID
	rowWrap := ui.Row(c.Key("repos-row-"+repo.ID)).
		FillWidth().
		Padding(10, 12, 10, 16).
		Gap(6).
		AlignItems(ui.Center)
	if hasMoreBelow {
		rowWrap.BorderWidth(0, 0, 1, 0).BorderColor(SailDivider)
	}
	if selected {
		rowWrap.Background(SailAccentSoft)
	} else if rowWrap.Hovered() {
		rowWrap.Background(SailBgHover)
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
				nameCol := SailInkStrong
				if selected {
					nameCol = SailAccent
				}
				ui.Text(c, repo.Name).FontSize(13).FontWeight(600).TextColor(nameCol).SingleLine()
				ui.Text(c, shortRemoteHint(repo.RemoteHint)).FontSize(11.5).TextColor(SailInkMuted).SingleLine()
			})
			ui.Text(c, repoBoundServiceSummary(repo.ID, state.Scopes.Rules)).
				FontSize(11.5).
				FontFeatures("tnum").
				TextColor(SailInkMuted).
				Shrink(0).
				SingleLine()
		})
		if selBtn.Clicked() {
			st.selectedRepoKey = repo.ID
		}

		repoPath := primaryRepoPath(repo)
		if repoPath != "" {
			u.renderRepoRevealButton(c, repo.ID, repo.Name, repoPath)
		}
		u.renderRepoMoreMenuButton(c, st, false, repo, repoPath)
	})
}

func (u *DesktopUI) renderRepoRevealButton(c *ui.Context, repoID, repoName, repoPath string) {
	revBtn := ui.ButtonBase(c.Key("repos-reveal-"+repoID)).
		Size(24, 24).
		Radius(5).
		Center().
		Cursor(ui.CursorPointer).
		Label(i18n.T("ops.reveal-in-finder-for", repoName)).
		Tooltip(repoPath)
	if revBtn.Hovered() {
		revBtn.Background(SailBgMuted)
	}
	revBtn.Children(func() {
		ui.Icon(c, clientPathArrow).Size(14, 14).TextColor(SailInkMuted)
	})
	if revBtn.Clicked() {
		u.RunAsync(func() error { return revealClientConfig(repoPath) })
	}
}

func (u *DesktopUI) renderRepoMoreMenuButton(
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
		moreBtn.Background(SailBgMuted)
	}
	moreBtn.Children(func() {
		ui.Text(c, "⋯").FontSize(15).TextColor(SailInkMuted)
	})
	moreBtn.PopoverMenuButton(func(menu *ui.Menu) {
		if repoPath != "" && !sharedAccess {
			if menu.Item(i18n.T("ops.reveal-in-finder")).Chosen() {
				u.RunAsync(func() error { return revealClientConfig(repoPath) })
			}
		}
		if menu.Item(i18n.T("ops.remove-repo-binding")).Chosen() {
			st.confirmDeleteRepoID = repo.ID
			st.confirmDeleteRepoName = repo.Name
			st.showDeleteConfirm = true
		}
	})
}

func (u *DesktopUI) renderReposObservedRow(c *ui.Context, st *reposPageState, idx int, obs apitypes.ObservedRepo) {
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
		obsRow.BorderWidth(0, 0, 1, 0).BorderColor(SailDivider)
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
			ui.Text(c, obsName).FontSize(12.5).FontWeight(600).TextColor(SailInkStrong).SingleLine()

			sub := shortRemoteHint(obs.RemoteHint)
			if obs.RemoteHint == "" && obs.Root != "" {
				sub = obs.Root
			}
			if obs.LastAgent != "" {
				sub = obs.LastAgent + " · " + sub
			}
			ui.Text(c, sub).TruncateMiddle().Tooltip(obs.Root).FontSize(11).TextColor(SailInkMuted).SingleLine()
		})

		if SailSmallButton(c.Key("repos-bind-btn-"+obsKey), i18n.T("ops.bind")).Disabled(st.repoBusy).Clicked() {
			u.bindObservedRepo(st, obs)
		}
	})
}

func (u *DesktopUI) renderReposRightColumn(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	selectedRepo *apitypes.Repository,
) {
	repoKey := st.selectedRepoKey

	ui.Column(c.Key("repos-right-" + repoKey)).Grow(1).MinWidth(0).Gap(20).Children(func() {
		// 1. Detail Header Card
		u.renderRepoDetailHeaderCard(c, st, state, selectedRepo)

		// 2. Default Services Card (repoKey)
		u.renderRepoDefaultServicesCard(c, st, state, repoKey)
	})
}

func (u *DesktopUI) renderRepoDetailHeaderCard(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	selectedRepo *apitypes.Repository,
) {
	SailCard(c, func() {
		if selectedRepo == nil {
			SailCardTitle(c, i18n.T("ops.global-default"), i18n.T("ops.global-default-detail"), func() {
				if state.Scopes.Enforce {
					SailQuietStatus(c, i18n.T("ops.isolation-enforced"), SailSuccessInk, SailInkStrong)
				} else {
					SailQuietStatus(c, i18n.T("ops.compat-mode"), SailInkFaint, SailInkMuted)
				}
			})
			return
		}

		repo := *selectedRepo
		repoPath := primaryRepoPath(repo)

		SailCardTitle(c, repo.Name, repo.RemoteHint, func() {
			if repoPath != "" {
				if SailSmallButton(c.Key("detail-reveal-"+repo.ID), i18n.T("ops.reveal-in-finder-arrow")).Clicked() {
					u.RunAsync(func() error { return revealClientConfig(repoPath) })
				}
			}
			if SailDangerButton(c.Key("detail-del-"+repo.ID), i18n.T("ops.remove-binding")).Clicked() {
				st.confirmDeleteRepoID = repo.ID
				st.confirmDeleteRepoName = repo.Name
				st.showDeleteConfirm = true
			}
		})

		if len(repo.GitCommonDirs) > 0 || len(repo.RootPaths) > 0 {
			SailSubtleCard(c, func() {
				if len(repo.GitCommonDirs) > 0 {
					SailKeyValueRow(c, "CommonDir", strings.Join(repo.GitCommonDirs, "\n"), true)
				}
				if len(repo.RootPaths) > 0 {
					SailKeyValueRow(c, i18n.T("ops.workdir"), strings.Join(repo.RootPaths, "\n"), true)
				}
			})
		}
	})
}

func enabledRealServers(state *apitypes.Bootstrap) []apitypes.Server {
	var out []apitypes.Server
	for _, s := range state.Registry.Servers {
		if s.Enabled && !s.Demo {
			out = append(out, s)
		}
	}
	return out
}

func enabledToolsByServer(state *apitypes.Bootstrap) map[string][]apitypes.Tool {
	m := make(map[string][]apitypes.Tool)
	for _, t := range state.Registry.Tools {
		if t.Enabled {
			m[t.ServerID] = append(m[t.ServerID], t)
		}
	}
	return m
}

func (u *DesktopUI) renderRepoDefaultServicesCard(
	c *ui.Context,
	st *reposPageState,
	state *apitypes.Bootstrap,
	repoKey string,
) {
	draft := st.ensureDraft(state.Scopes.Rules, repoKey)
	_, hasSavedRule := findScopeRule(state.Scopes.Rules, repoKey)
	servers := enabledRealServers(state)
	toolsBySrv := enabledToolsByServer(state)

	title := i18n.T("ops.repo-default-services")
	if repoKey == "*" {
		title = i18n.T("ops.global-default-services")
	}
	note := i18n.T("ops.no-default-service")
	if len(draft.grants) > 0 {
		note = i18n.T("ops.services-count", len(draft.grants))
	} else if repoKey != "*" && !hasSavedRule && !draft.dirty {
		note = i18n.T("ops.not-set-inherits-global")
	}

	SailFlushCard(c, func() {
		SailListCardHeader(c, title, note, func() {
			u.renderAddServiceToDraftMenu(c.Key("def-add-svc-"+repoKey), draft, servers)

			if repoKey != "*" && hasSavedRule && !draft.dirty {
				if SailSmallButton(c.Key("def-inherit-"+repoKey), i18n.T("ops.restore-inherit-global")).Disabled(draft.saving).Clicked() {
					u.deleteScopeRuleAsync(st, repoKey, i18n.T("ops.inherit-restored"))
				}
			}
			if draft.dirty {
				if SailSmallButton(c.Key("def-reset-"+repoKey), i18n.T("ops.reset")).Disabled(draft.saving).Clicked() {
					u.resetDraft(state.Scopes.Rules, draft, repoKey)
				}
			}
			saveLbl := i18n.T("ops.save")
			if draft.saving {
				saveLbl = i18n.T("ops.saving")
			}
			canSave := draft.dirty || (repoKey != "*" && !hasSavedRule)
			if SailSmallPrimaryButton(c.Key("def-save-"+repoKey), saveLbl).Disabled(!canSave || draft.saving).Clicked() {
				u.saveDraftRuleAsync(st, draft, repoKey)
			}
		})

		u.renderServiceGrantList(c.Key("def-grants-"+repoKey), draft, state, toolsBySrv)
	})
}

func (u *DesktopUI) renderAddServiceToDraftMenu(
	c *ui.Context,
	draft *ruleDraft,
	servers []apitypes.Server,
) {
	added := make(map[string]bool, len(draft.grants))
	for _, g := range draft.grants {
		added[g.ServerID] = true
	}
	var available []apitypes.Server
	for _, s := range servers {
		if !added[s.ID] {
			available = append(available, s)
		}
	}

	addBtn := SailSmallButton(c.Key("add-svc-menu"), i18n.T("ops.add-service")).Disabled(len(available) == 0 || draft.saving)
	if len(available) > 0 {
		addBtn.PopoverMenuButton(func(menu *ui.Menu) {
			for _, srvItem := range available {
				srv := srvItem
				if menu.Item(fmt.Sprintf("%s (%s)", srv.Name, srv.ID)).Chosen() {
					draft.grants = append(draft.grants, apitypes.ServiceGrant{
						ServerID: srv.ID,
						Access:   "ro",
					})
					draft.dirty = true
				}
			}
		})
	}
}

func (u *DesktopUI) renderServiceGrantList(
	c *ui.Context,
	draft *ruleDraft,
	state *apitypes.Bootstrap,
	toolsBySrv map[string][]apitypes.Tool,
) {
	if len(draft.grants) == 0 {
		ui.Row(c).FillWidth().Padding(18, 20).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("ops.no-services-granted")).FontSize(12.5).TextColor(SailInkMuted)
		})
		return
	}

	serverByID := make(map[string]apitypes.Server, len(state.Registry.Servers))
	for _, s := range state.Registry.Servers {
		serverByID[s.ID] = s
	}

	for idx := range draft.grants {
		i := idx
		if i >= len(draft.grants) {
			break
		}
		g := draft.grants[i]
		srv, hasSrv := serverByID[g.ServerID]
		srvName := g.ServerID
		if hasSrv && srv.Name != "" {
			srvName = srv.Name
		}
		srvTools := toolsBySrv[g.ServerID]
		isExpanded := draft.expandedServerID == g.ServerID
		isLast := i == len(draft.grants)-1 && !isExpanded

		row := ui.Row(c.Key("grant-row-"+g.ServerID)).
			FillWidth().
			Padding(12, 20).
			Gap(14).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween)
		if !isLast {
			row.BorderWidth(0, 0, 1, 0).BorderColor(SailDivider)
		}

		var removeClicked bool
		row.Children(func() {
			// Anchor 1: Service Name + ID + Cleaned Description Summary
			ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, srvName).FontSize(13.5).FontWeight(600).TextColor(SailInkStrong).SingleLine()
					ui.Text(c, g.ServerID).Font("monospace").FontSize(11.5).TextColor(SailInkFaint).SingleLine()
					if strings.EqualFold(g.Access, "rw") {
						SailBadge(c, "RW", ToneWarning)
					}
				})
				if hasSrv && strings.TrimSpace(srv.Description) != "" {
					SailDescSummary(c, srv.Description, "", 1)
				}
			})

			// Anchor 2 & 3: Tool Subset Expander + RO/RW Toggle + Remove
			ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
				subsetLabel := i18n.T("ops.all-tools-count", len(srvTools))
				if len(g.ToolIDs) > 0 {
					subsetLabel = i18n.T("ops.tool-subset-count", len(g.ToolIDs), len(srvTools))
				}
				if SailSmallButton(c.Key("subset-btn-"+g.ServerID), subsetLabel).Clicked() {
					if isExpanded {
						draft.expandedServerID = ""
					} else {
						draft.expandedServerID = g.ServerID
					}
				}

				accIdx := 0
				if strings.EqualFold(g.Access, "rw") {
					accIdx = 1
				}
				if SailSmallSegmented(c.Key("acc-seg-"+g.ServerID), &accIdx, i18n.T("ops.read-only"), i18n.T("ops.read-write")).
					Label(i18n.T("ops.access-mode-for", srvName)).
					Changed() {
					if accIdx == 1 {
						draft.grants[i].Access = "rw"
					} else {
						draft.grants[i].Access = "ro"
					}
					draft.dirty = true
				}

				if SailSmallButton(c.Key("rm-srv-"+g.ServerID), i18n.T("ops.remove")).Disabled(draft.saving).Clicked() {
					removeClicked = true
				}
			})
		})

		if removeClicked {
			if draft.expandedServerID == g.ServerID {
				draft.expandedServerID = ""
			}
			draft.grants = append(draft.grants[:i], draft.grants[i+1:]...)
			draft.dirty = true
			return
		}

		if isExpanded {
			u.renderGrantToolSubsetDrawer(c.Key("subset-drawer-"+g.ServerID), draft, i, srvTools, i == len(draft.grants)-1)
		}
	}
}

func (u *DesktopUI) renderGrantToolSubsetDrawer(
	c *ui.Context,
	draft *ruleDraft,
	grantIdx int,
	srvTools []apitypes.Tool,
	isLastGrant bool,
) {
	g := &draft.grants[grantIdx]
	drawer := ui.Column(c).
		FillWidth().
		Padding(12, 20).
		Gap(10).
		Background(SailBgSubtle)
	if !isLastGrant {
		drawer.BorderWidth(0, 0, 1, 0).BorderColor(SailDivider)
	}

	drawer.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			modeNote := i18n.T("ops.service-all-tools-open")
			if len(g.ToolIDs) > 0 {
				modeNote = i18n.T("ops.only-selected-tools-open", len(g.ToolIDs))
			}
			ui.Text(c, modeNote).FontSize(12).FontWeight(500).TextColor(SailInkMuted)

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if len(g.ToolIDs) > 0 {
					if SailSmallButton(c.Key("subset-all"), i18n.T("ops.restore-all-tools")).Clicked() {
						g.ToolIDs = nil
						draft.dirty = true
					}
				}
				if len(srvTools) > 0 {
					if SailSmallButton(c.Key("subset-ro"), i18n.T("ops.select-read-only-tools")).Clicked() {
						var roIDs []string
						for _, t := range srvTools {
							if t.ReadOnly {
								roIDs = append(roIDs, t.ID)
							}
						}
						g.ToolIDs = roIDs
						draft.dirty = true
					}
				}
			})
		})

		if len(srvTools) == 0 {
			ui.Text(c, i18n.T("ops.service-has-no-tools")).FontSize(12).TextColor(SailInkFaint)
			return
		}

		for tIdx, toolItem := range srvTools {
			t := toolItem
			checked := len(g.ToolIDs) == 0 || slices.Contains(g.ToolIDs, t.ID)
			tRow := ui.Row(c.Key("subset-tool-"+t.ID)).
				FillWidth().
				Padding(6, 0).
				Gap(10).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween)
			if tIdx < len(srvTools)-1 {
				tRow.BorderWidth(0, 0, 1, 0).BorderColor(SailDivider)
			}
			tRow.Children(func() {
				ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
					if ui.Checkbox(c.Key("chk-"+t.ID), &checked, "").Label(t.Name).Changed() {
						if len(g.ToolIDs) == 0 {
							// Transition from implicit all -> explicit all minus unchecked tool.
							next := make([]string, 0, len(srvTools))
							for _, item := range srvTools {
								if item.ID != t.ID {
									next = append(next, item.ID)
								}
							}
							g.ToolIDs = next
						} else if checked {
							if !slices.Contains(g.ToolIDs, t.ID) {
								g.ToolIDs = append(g.ToolIDs, t.ID)
							}
						} else {
							g.ToolIDs = slices.DeleteFunc(g.ToolIDs, func(id string) bool { return id == t.ID })
						}
						draft.dirty = true
					}
					ui.Text(c, t.Name).Font("monospace").FontSize(12.5).FontWeight(600).TextColor(SailInkStrong).SingleLine()
					SailDescSummary(c, t.Description, "", 1)
				})

				if !t.ReadOnly {
					ui.Row(c).Shrink(0).Gap(6).AlignItems(ui.Center).Children(func() {
						if !strings.EqualFold(g.Access, "rw") {
							ui.Text(c, i18n.T("ops.read-only-blocked")).FontSize(11).TextColor(SailInkFaint).SingleLine()
						}
						SailBadge(c, "RW", ToneWarning)
					})
				}
			})
		}
	})
}

// --- Async Mutations ---

func (u *DesktopUI) toggleScopeEnforceMode(st *reposPageState, enforce bool) {
	if st.modeBusy || u.Client == nil {
		return
	}
	st.modeBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.SetScopeMode(ctx, enforce); err != nil {
			u.updateUI(func() { st.modeBusy = false })
			return err
		}
		_ = u.RefreshSync()
		u.updateUI(func() {
			st.modeBusy = false
		})
		if enforce {
			u.Notify(i18n.T("ops.repo-isolation-enabled"))
		} else {
			u.Notify(i18n.T("ops.switched-to-compat-mode"))
		}
		return nil
	})
}

func (u *DesktopUI) pickAndBindLocalRepo(st *reposPageState) {
	if st.repoBusy || u.Client == nil {
		return
	}
	st.repoBusy = true
	u.RunAsync(func() error {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    u.currentWindow(),
			Title:     i18n.T("ops.pick-local-repo"),
			Directory: true,
		})
		if err != nil {
			u.updateUI(func() { st.repoBusy = false })
			return err
		}
		if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			u.updateUI(func() { st.repoBusy = false })
			return nil
		}
		chosen := strings.TrimSpace(paths[0])
		return u.saveRepoInputAsync(st, apitypes.SaveRepositoryRequest{
			Name: filepath.Base(chosen),
			Path: chosen,
		})
	})
}

func (u *DesktopUI) bindObservedRepo(st *reposPageState, obs apitypes.ObservedRepo) {
	if st.repoBusy || u.Client == nil {
		return
	}
	st.repoBusy = true
	name := strings.TrimSpace(obs.Name)
	if name == "" && obs.Root != "" {
		name = filepath.Base(obs.Root)
	}
	in := apitypes.SaveRepositoryRequest{
		Name:       name,
		RemoteHint: obs.RemoteHint,
	}
	if obs.GitCommonDir != "" {
		in.GitCommonDirs = []string{obs.GitCommonDir}
	} else if obs.Root != "" {
		in.Path = obs.Root
	}

	u.RunAsync(func() error {
		return u.saveRepoInputAsync(st, in)
	})
}

func (u *DesktopUI) saveRepoInputAsync(st *reposPageState, in apitypes.SaveRepositoryRequest) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	saved, err := u.Client.SaveRepository(ctx, in)
	if err != nil {
		u.updateUI(func() { st.repoBusy = false })
		return err
	}
	_ = u.RefreshSync()
	u.updateUI(func() {
		st.repoBusy = false
		if saved.ID != "" {
			st.selectedRepoKey = saved.ID
		}
	})
	u.Notify(i18n.T("ops.repo-bound-toast", saved.Name))
	return nil
}

func (u *DesktopUI) deleteBoundRepository(st *reposPageState, repoID, repoName string) {
	if st.repoBusy || u.Client == nil || repoID == "" {
		return
	}
	st.repoBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.DeleteRepository(ctx, repoID); err != nil {
			u.updateUI(func() { st.repoBusy = false })
			return err
		}
		_ = u.RefreshSync()
		u.updateUI(func() {
			st.repoBusy = false
			if st.selectedRepoKey == repoID {
				st.selectedRepoKey = "*"
			}
			delete(st.drafts, repoID)
		})
		u.Notify(i18n.T("ops.repo-binding-removed-toast", repoName))
		return nil
	})
}

func (u *DesktopUI) resetDraft(rules []apitypes.ScopeRule, draft *ruleDraft, repoKey string) {
	if saved, ok := findScopeRule(rules, repoKey); ok {
		draft.grants = cloneGrants(saved.Grants)
	} else {
		draft.grants = []apitypes.ServiceGrant{}
	}
	draft.dirty = false
	draft.expandedServerID = ""
}

func (u *DesktopUI) saveDraftRuleAsync(st *reposPageState, draft *ruleDraft, repoKey string) {
	if draft.saving || u.Client == nil {
		return
	}
	draft.saving = true
	rule := apitypes.ScopeRule{
		RepoKey: repoKey,
		Grants:  cloneGrants(draft.grants),
	}
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		saved, err := u.Client.SaveScopeRule(ctx, rule)
		if err != nil {
			u.updateUI(func() { draft.saving = false })
			return err
		}
		_ = u.RefreshSync()
		u.updateUI(func() {
			draft.saving = false
			draft.dirty = false
			draft.grants = cloneGrants(saved.Grants)
		})
		u.Notify(i18n.T("ops.scope-rules-saved"))
		return nil
	})
}

func (u *DesktopUI) deleteScopeRuleAsync(st *reposPageState, repoKey, toastMsg string) {
	if u.Client == nil {
		return
	}
	if d, ok := st.drafts[repoKey]; ok {
		d.saving = true
	}
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.DeleteScopeRule(ctx, repoKey); err != nil {
			u.updateUI(func() {
				if d, ok := st.drafts[repoKey]; ok {
					d.saving = false
				}
			})
			return err
		}
		_ = u.RefreshSync()
		u.updateUI(func() {
			delete(st.drafts, repoKey)
		})
		u.Notify(toastMsg)
		return nil
	})
}
