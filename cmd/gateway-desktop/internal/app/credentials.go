package app

import "github.com/DengNaichen/mcp-gateway/internal/apitypes"

func (u *Core) CachedServerCredentials(s apitypes.Server) *apitypes.ServerCredentials {
	if u.State == nil || s.Demo {
		return nil
	}
	if source, ok := u.State.Setup.SourceReadiness[s.ID]; ok {
		return &source.Credentials
	}
	return nil
}

func (u *Core) ReadinessForServer(s apitypes.Server) ServiceReadiness {
	if u.State == nil {
		return PresentServiceReadiness(s, apitypes.ServiceReadiness{}, apitypes.ConnectionCheck{}, false)
	}
	check, hasCheck := u.State.Setup.SourceChecks[s.ID]
	return PresentServiceReadiness(s, u.State.Setup.SourceReadiness[s.ID], check, hasCheck)
}
