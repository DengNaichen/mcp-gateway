package repos

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo"
)

func (u *Page) toggleScopeEnforceMode(st *reposPageState, enforce bool) {
	if st.modeBusy || u.Client == nil {
		return
	}
	st.modeBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.SetScopeMode(ctx, enforce); err != nil {
			u.UpdateUI(func() { st.modeBusy = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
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

func (u *Page) pickAndBindLocalRepo(st *reposPageState) {
	if st.repoBusy || u.Client == nil {
		return
	}
	st.repoBusy = true
	u.RunAsync(func() error {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    u.CurrentWindow(),
			Title:     i18n.T("ops.pick-local-repo"),
			Directory: true,
		})
		if err != nil {
			u.UpdateUI(func() { st.repoBusy = false })
			return err
		}
		if len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			u.UpdateUI(func() { st.repoBusy = false })
			return nil
		}
		chosen := strings.TrimSpace(paths[0])
		return u.saveRepoInputAsync(st, apitypes.SaveRepositoryRequest{
			Name: filepath.Base(chosen),
			Path: chosen,
		})
	})
}

func (u *Page) bindObservedRepo(st *reposPageState, obs apitypes.ObservedRepo) {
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

func (u *Page) saveRepoInputAsync(st *reposPageState, in apitypes.SaveRepositoryRequest) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	saved, err := u.Client.SaveRepository(ctx, in)
	if err != nil {
		u.UpdateUI(func() { st.repoBusy = false })
		return err
	}
	_ = u.RefreshSync()
	u.UpdateUI(func() {
		st.repoBusy = false
		if saved.ID != "" {
			st.SelectedRepoKey = saved.ID
		}
	})
	u.Notify(i18n.T("ops.repo-bound-toast", saved.Name))
	return nil
}

func (u *Page) deleteBoundRepository(st *reposPageState, repoID, repoName string) {
	if st.repoBusy || u.Client == nil || repoID == "" {
		return
	}
	st.repoBusy = true
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.DeleteRepository(ctx, repoID); err != nil {
			u.UpdateUI(func() { st.repoBusy = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			st.repoBusy = false
			if st.SelectedRepoKey == repoID {
				st.SelectedRepoKey = "*"
			}
			delete(st.drafts, repoID)
		})
		u.Notify(i18n.T("ops.repo-binding-removed-toast", repoName))
		return nil
	})
}

func (u *Page) resetDraft(rules []apitypes.ScopeRule, draft *ruleDraft, repoKey string) {
	if saved, ok := appstate.FindScopeRule(rules, repoKey); ok {
		draft.grants = cloneGrants(saved.Grants)
	} else {
		draft.grants = []apitypes.ServiceGrant{}
	}
	draft.Dirty = false
	draft.expandedServerID = ""
}

func (u *Page) saveDraftRuleAsync(st *reposPageState, draft *ruleDraft, repoKey string) {
	if draft.Saving || u.Client == nil {
		return
	}
	draft.Saving = true
	rule := apitypes.ScopeRule{
		RepoKey: repoKey,
		Grants:  cloneGrants(draft.grants),
	}
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		saved, err := u.Client.SaveScopeRule(ctx, rule)
		if err != nil {
			u.UpdateUI(func() { draft.Saving = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			draft.Saving = false
			draft.Dirty = false
			draft.grants = cloneGrants(saved.Grants)
		})
		u.Notify(i18n.T("ops.scope-rules-saved"))
		return nil
	})
}

func (u *Page) deleteScopeRuleAsync(st *reposPageState, repoKey, toastMsg string) {
	if u.Client == nil {
		return
	}
	if d, ok := st.drafts[repoKey]; ok {
		d.Saving = true
	}
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := u.Client.DeleteScopeRule(ctx, repoKey); err != nil {
			u.UpdateUI(func() {
				if d, ok := st.drafts[repoKey]; ok {
					d.Saving = false
				}
			})
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			delete(st.drafts, repoKey)
		})
		u.Notify(toastMsg)
		return nil
	})
}
