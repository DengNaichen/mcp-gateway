package api

import (
	"net/http"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func (g *server) registerBootstrap(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		build := buildinfo.Current()
		respond(w, 200, apitypes.Health{Status: "ok", Version: build.Version, Channel: build.Channel, Application: build.Identifier, InstanceID: g.instanceID, DataIdentity: buildinfo.DataIdentity(g.dataDir)})
	})
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		settings, key := g.model.Config()
		registry, setup, err := g.gw.SetupSnapshot()
		if err != nil {
			fail(w, err)
			return
		}
		rows, pending, err := g.gw.Approvals(r.Context(), "", 50)
		if err != nil {
			fail(w, err)
			return
		}
		skills, err := g.gw.Skills()
		if err != nil {
			fail(w, err)
			return
		}
		toolDefaults := make(map[string]apitypes.ToolDefaults)
		for _, tool := range registry.Tools {
			if tool.Defaults != nil {
				toolDefaults[tool.ID] = apitypes.ToolDefaults(*tool.Defaults)
			}
		}
		respond(w, 200, apitypes.Bootstrap{
			Skills:                mapSlice(skills, wireSkill),
			Approvals:             mapSlice(rows, wireApproval),
			PendingApprovals:      pending,
			Registry:              wireRegistry(registry),
			ToolDefaults:          toolDefaults,
			Settings:              apitypes.Settings(settings),
			KeyConfigured:         key,
			CredentialsPersistent: g.credentialsPersistent,
			Profiles:              mapSlice(g.model.ModelProfiles(), wireProfile),
			Events:                mapSlice(g.activity.Recent(), wireEvent),
			Pulse:                 mapSlice(g.activity.Pulse(time.Now()), wirePulseBucket),
			MCPURL:                g.baseURL + "/mcp",
			Setup:                 wireSetup(setup),
			Scopes:                wireScopeOverview(g.scope.ScopeOverview()),
			Policies:              wirePolicyOverview(g.gw.PolicyOverview()),
		})
	})
}
