package repos

import (
	"path/filepath"
	"slices"
	"strings"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/market"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local  *reposPageState
	Market *market.Page
}

type ruleDraft struct {
	grants           []apitypes.ServiceGrant
	Dirty            bool
	expandedServerID string
	Saving           bool
}

type reposPageState struct {
	ViewMode        int    // 0: matrix (default), 1: single repository detail
	SelectedRepoKey string // "*" or ScopeRepository.ID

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

func (u *Page) ReposState() *reposPageState {
	if u.local == nil {
		u.local = &reposPageState{
			SelectedRepoKey: "*",
			drafts:          make(map[string]*ruleDraft),
		}
	}
	return u.local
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

func (st *reposPageState) EnsureDraft(rules []apitypes.ScopeRule, repoKey string) *ruleDraft {
	d, ok := st.drafts[repoKey]
	saved, hasSaved := appstate.FindScopeRule(rules, repoKey)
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
	if !d.Dirty && !d.Saving {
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

func PrimaryRepoPath(repo apitypes.Repository) string {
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
	if r, ok := appstate.FindScopeRule(rules, repoID); ok {
		if len(r.Grants) == 0 {
			return i18n.T("ops.no-service")
		}
		return i18n.T("ops.services-count", len(r.Grants))
	}
	if g, ok := appstate.FindScopeRule(rules, "*"); ok && len(g.Grants) > 0 {
		return i18n.T("ops.inherited-count", len(g.Grants))
	}
	return i18n.T("ops.no-service")
}

func globalDefaultServiceSummary(rules []apitypes.ScopeRule) string {
	if r, ok := appstate.FindScopeRule(rules, "*"); ok && len(r.Grants) > 0 {
		return i18n.T("ops.services-count", len(r.Grants))
	}
	return i18n.T("ops.no-default-service")
}

func (u *Page) RenderRepos(c *ui.Context) {
	if u.State == nil {
		return
	}
	state := u.State
	st := u.ReposState()

	// Consume cross-page selection handoff.
	if repoKey := u.ConsumePendingRepoKey(); repoKey != "" {
		st.SelectedRepoKey = repoKey
		st.ViewMode = 1
	}
	if st.SelectedRepoKey == "" {
		st.SelectedRepoKey = "*"
	}

	// Ensure selected repository still exists if not "*".
	var selectedRepo *apitypes.Repository
	if st.SelectedRepoKey != "*" {
		for i := range state.Scopes.Repositories {
			if state.Scopes.Repositories[i].ID == st.SelectedRepoKey {
				selectedRepo = &state.Scopes.Repositories[i]
				break
			}
		}
		if selectedRepo == nil {
			st.SelectedRepoKey = "*"
		}
	}

	// Render modals.
	u.RenderHookSnippetModal(c)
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
	theme.SailSectionHeader(c, i18n.T("ops.repos-title"), "", func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Padding(4, 10).Radius(6).Background(theme.SailBgSubtle).Children(func() {
			sw := ui.Switch(c.Key("repos-enforce-sw"), &enforceVal).
				Disabled(st.modeBusy).
				Label(i18n.T("ops.enable-repo-isolation"))
			ui.Text(c, i18n.T("ops.enable-repo-isolation")).FontSize(12.5).FontWeight(500).TextColor(theme.SailInkStrong).SingleLine()
			if sw.Changed() {
				u.toggleScopeEnforceMode(st, enforceVal)
			}
		})

		if theme.SailButton(c.Key("repos-hook-btn"), i18n.T("ops.manual-hook-config")).Clicked() {
			u.OpenHookSnippetModal("claude")
		}

		addLbl := i18n.T("ops.add-local-repo")
		if st.repoBusy {
			addLbl = i18n.T("ops.adding")
		}
		if theme.SailPrimaryButton(c.Key("repos-add-repo-btn"), addLbl).Disabled(st.repoBusy).Clicked() {
			u.pickAndBindLocalRepo(st)
		}
	})

	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Segmented(c.Key("repos-view-mode"), &st.ViewMode, i18n.T("ops.matrix-view"), i18n.T("ops.single-repo-detail")).Label(i18n.T("ops.repo-view"))
		if st.ViewMode == 0 {
			u.renderRepoMatrixToolbar(c.Key("repos-matrix-toolbar"), st, state)
		}
	})
	if st.ViewMode == 0 {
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
