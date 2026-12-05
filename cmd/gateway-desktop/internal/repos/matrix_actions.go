package repos

import (
	"context"
	"slices"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (u *Page) hideMatrixService(st *reposPageState, state *apitypes.Bootstrap, allServers []apitypes.Server, serverID string) {
	nextHidden := slices.Clone(state.Scopes.Matrix.HiddenServiceIDs)
	if !slices.Contains(nextHidden, serverID) {
		nextHidden = append(nextHidden, serverID)
	}
	u.updateMatrixLayout(st, state, nil, currentServerIDs(allServers), nextHidden, true)
}

func (u *Page) updateMatrixLayout(
	st *reposPageState,
	state *apitypes.Bootstrap,
	repoOrder []string,
	serviceOrder []string,
	hiddenServiceIDs []string,
	replaceHidden bool,
) {
	if st.matrixBusy || u.Client == nil || state == nil {
		return
	}
	next := apitypes.ScopeMatrixLayout{
		RepoOrder:        slices.Clone(state.Scopes.Matrix.RepoOrder),
		ServiceOrder:     slices.Clone(state.Scopes.Matrix.ServiceOrder),
		HiddenServiceIDs: slices.Clone(state.Scopes.Matrix.HiddenServiceIDs),
	}
	if repoOrder != nil {
		next.RepoOrder = slices.Clone(repoOrder)
	}
	if serviceOrder != nil {
		next.ServiceOrder = slices.Clone(serviceOrder)
	}
	if replaceHidden {
		next.HiddenServiceIDs = slices.Clone(hiddenServiceIDs)
	}
	if next.RepoOrder == nil {
		next.RepoOrder = []string{}
	}
	if next.ServiceOrder == nil {
		next.ServiceOrder = []string{}
	}
	if next.HiddenServiceIDs == nil {
		next.HiddenServiceIDs = []string{}
	}

	st.matrixBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := u.Client.SetScopeMatrixLayout(ctx, next)
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() { st.matrixBusy = false })
		return err
	})
}

func (u *Page) ToggleRepoMatrixGrant(st *reposPageState, repoKey, serverID string, enabled bool) {
	if u.Client == nil || u.State == nil {
		return
	}
	draft := st.EnsureDraft(u.State.Scopes.Rules, repoKey)
	if draft.Saving || draft.Dirty {
		return
	}
	// Materialize inherited defaults before editing a single cell. An empty rule
	// must remain explicit so disabling the last service cannot restore inheritance.
	grants := cloneGrants(RepoMatrixGrants(u.State.Scopes, repoKey))
	grants = slices.DeleteFunc(grants, func(g apitypes.ServiceGrant) bool { return g.ServerID == serverID })
	if enabled {
		grants = append(grants, apitypes.ServiceGrant{ServerID: serverID, Access: "ro"})
	}
	draft.Saving = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_, err := u.Client.SaveScopeRule(ctx, apitypes.ScopeRule{RepoKey: repoKey, Grants: grants})
		if err == nil {
			err = u.RefreshSync()
		}
		u.UpdateUI(func() { draft.Saving = false })
		return err
	})
}
