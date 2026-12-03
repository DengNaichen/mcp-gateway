package app

import (
	"context"
	"time"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
)

// fetchReferencedServerCredentials loads credential availability metadata (without secret values)
// for every non-demo server that references ${ENV_VAR} placeholders.
func (u *Core) fetchReferencedServerCredentials(ctx context.Context, servers []apitypes.Server) map[string]apitypes.ServerCredentials {
	if u.Client == nil {
		return nil
	}
	out := map[string]apitypes.ServerCredentials{}
	for _, s := range servers {
		if !serverNeedsCredentialCheck(s) {
			continue
		}
		cred, err := u.Client.ServerCredentials(ctx, s.ID)
		if err != nil {
			continue
		}
		out[s.ID] = cred
	}
	return out
}

type serverCredentialEntry struct {
	creds apitypes.ServerCredentials
	sig   string
}

// serverCredentialCache tracks fetched credential metadata per server along
// with its referenced-env signature and in-flight fetch state.
type serverCredentialCache struct {
	entries map[string]serverCredentialEntry
	busy    map[string]bool
}

func (c *serverCredentialCache) applySnapshot(servers []apitypes.Server, fetched map[string]apitypes.ServerCredentials) {
	if c.entries == nil {
		c.entries = map[string]serverCredentialEntry{}
	}
	active := map[string]bool{}
	for _, s := range servers {
		sig := serverRefsSignature(s)
		if s.Demo || sig == "" {
			continue
		}
		active[s.ID] = true
		if cred, ok := fetched[s.ID]; ok {
			c.entries[s.ID] = serverCredentialEntry{creds: cred, sig: sig}
		}
	}
	for id := range c.entries {
		if !active[id] {
			delete(c.entries, id)
		}
	}
}

func (c *serverCredentialCache) get(serverID, sig string) (apitypes.ServerCredentials, bool) {
	entry, ok := c.entries[serverID]
	if !ok || entry.sig != sig {
		return apitypes.ServerCredentials{}, false
	}
	return entry.creds, true
}

func (c *serverCredentialCache) beginFetch(serverID, sig string) bool {
	if _, ok := c.get(serverID, sig); ok {
		return false
	}
	if c.busy == nil {
		c.busy = map[string]bool{}
	}
	if c.busy[serverID] {
		return false
	}
	c.busy[serverID] = true
	return true
}

func (c *serverCredentialCache) finishFetch(serverID, sig string, cred *apitypes.ServerCredentials) {
	delete(c.busy, serverID)
	if cred == nil {
		return
	}
	if c.entries == nil {
		c.entries = map[string]serverCredentialEntry{}
	}
	c.entries[serverID] = serverCredentialEntry{creds: *cred, sig: sig}
}

func (u *Core) ApplyServerCredentialsSnapshot(servers []apitypes.Server, fetched map[string]apitypes.ServerCredentials) {
	u.credCache.applySnapshot(servers, fetched)
	if u.SelectedCredentials == nil || u.SelectedCredentials.CredentialServerID == "" {
		return
	}
	if cred, ok := fetched[u.SelectedCredentials.CredentialServerID]; ok {
		for _, s := range servers {
			if s.ID == u.SelectedCredentials.CredentialServerID && !s.Demo && serverRefsSignature(s) != "" {
				u.SelectedCredentials.CredentialState = cred
				break
			}
		}
	}
}

func (u *Core) CachedServerCredentials(s apitypes.Server) *apitypes.ServerCredentials {
	sig := serverRefsSignature(s)
	if s.Demo || sig == "" {
		return nil
	}
	if cred, ok := u.credCache.get(s.ID, sig); ok {
		return &cred
	}
	if u.SelectedCredentials != nil && u.SelectedCredentials.CredentialServerID == s.ID &&
		(len(u.SelectedCredentials.CredentialState.Credentials) > 0 || u.SelectedCredentials.CredentialState.OAuth != nil || u.SelectedCredentials.CredentialState.OAuthUpgrade != nil) {
		copyCred := u.SelectedCredentials.CredentialState
		return &copyCred
	}
	return nil
}

// ensureServerCredentialsLoaded lazily fetches credential metadata when u.State was hydrated
// without going through Refresh/RefreshSync (or after server config edits).
func (u *Core) ensureServerCredentialsLoaded(s apitypes.Server) {
	sig := serverRefsSignature(s)
	if u.Client == nil || s.Demo || sig == "" {
		return
	}
	if !u.credCache.beginFetch(s.ID, sig) {
		return
	}
	serverID := s.ID
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cred, err := u.Client.ServerCredentials(ctx, serverID)
		if err != nil {
			u.UpdateUI(func() {
				u.credCache.finishFetch(serverID, sig, nil)
			})
			if apiclient.IsUnauthorized(err) {
				return err
			}
			return nil
		}
		u.UpdateUI(func() {
			u.credCache.finishFetch(serverID, sig, &cred)
			if u.SelectedCredentials != nil && u.SelectedCredentials.CredentialServerID == serverID {
				u.SelectedCredentials.CredentialState = cred
			}
		})
		return nil
	})
}

func (u *Core) ReadinessForServer(s apitypes.Server, srvTools []apitypes.Tool) ServiceReadiness {
	var check apitypes.ConnectionCheck
	hasCheck := false
	var events []apitypes.Event
	if u.State != nil {
		check, hasCheck = u.State.Setup.SourceChecks[s.ID]
		events = u.State.Events
	}
	u.ensureServerCredentialsLoaded(s)
	return EvaluateServiceReadiness(s, srvTools, check, hasCheck, u.CachedServerCredentials(s), events)
}
