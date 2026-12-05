package api

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

func (g *server) findServer(id string) (registry.Server, error) {
	servers := g.registry.Servers()
	i := slices.IndexFunc(servers, func(s registry.Server) bool { return s.ID == id })
	if i < 0 {
		return registry.Server{}, gateway.ServerNotFound()
	}
	return servers[i], nil
}

// managedTools is the management view: every tool matching the filter,
// including disabled ones and ones no caller is authorized to see.
func (g *server) managedTools(serverID string, enabled *bool) []registry.Tool {
	out := []registry.Tool{}
	for _, t := range g.registry.Snapshot().Tools {
		if (serverID == "" || t.ServerID == serverID) && (enabled == nil || t.Enabled == *enabled) {
			out = append(out, t)
		}
	}
	return out
}

func (g *server) registerServers(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/servers", func(w http.ResponseWriter, r *http.Request) {
		respond(noStore(w), 200, wireServerList(g.registry.Servers()))
	})
	mux.HandleFunc("GET /api/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		s, err := g.findServer(r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		respond(noStore(w), 200, wireServer(s))
	})
	mux.HandleFunc("GET /api/servers/{id}/tools", func(w http.ResponseWriter, r *http.Request) {
		s, err := g.findServer(r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		respond(noStore(w), 200, wireToolList(g.managedTools(s.ID, nil)))
	})
	mux.HandleFunc("GET /api/tools", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var enabled *bool
		if q.Has("enabled") {
			switch q.Get("enabled") {
			case "true", "false":
				value := q.Get("enabled") == "true"
				enabled = &value
			default:
				fail(w, invalid("enabled 必须为 true 或 false"))
				return
			}
		}
		respond(noStore(w), 200, wireToolList(g.managedTools(q.Get("server_id"), enabled)))
	})
	mux.HandleFunc("PUT /api/servers", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.Server
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		saved, err := g.gw.SaveServerDefinition(domainServer(in))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireSavedServer(saved))
	})
	mux.HandleFunc("PATCH /api/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.PatchServerRequest
		if err := decodeStrict(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		saved, err := g.gw.PatchServer(r.PathValue("id"), gateway.ServerPatch(in))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireSavedServer(saved))
	})
	mux.HandleFunc("GET /api/servers/{id}/credentials", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		statuses, err := g.gw.ServerCredentials(id)
		if err != nil {
			fail(w, err)
			return
		}
		oauth, upgrade, err := g.gw.ServerOAuthInfo(id)
		if err != nil {
			fail(w, err)
			return
		}
		var out apitypes.ServerCredentials
		out.Persistent = g.credentialsPersistent
		out.Credentials = []apitypes.CredentialStatus{}
		for _, status := range statuses {
			out.Credentials = append(out.Credentials, apitypes.CredentialStatus{Name: status.Name, Configured: status.Configured, Saved: status.Saved, Environment: status.Environment})
		}
		if oauth != nil {
			out.OAuth = &apitypes.OAuthStatus{Enabled: oauth.Enabled, Authorized: oauth.Authorized}
		}
		if upgrade != nil {
			out.OAuthUpgrade = &apitypes.OAuthUpgradeInfo{Title: upgrade.Title, Endpoint: upgrade.Endpoint, Homepage: upgrade.Homepage}
		}
		respond(w, 200, out)
	})
	mux.HandleFunc("PUT /api/servers/{id}/credentials", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.SaveCredentialsRequest
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := g.gw.SetServerCredentials(r.PathValue("id"), in.Values); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Saved{Saved: true})
	})
	mux.HandleFunc("POST /api/servers/{id}/oauth/start", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.OAuthStartRequest
		if err := decodeOAuth(w, r, &in, true); err != nil {
			fail(w, err)
			return
		}
		result, err := g.gw.StartServerOAuth(r.Context(), r.PathValue("id"))
		if err != nil {
			failOAuth(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, 200, wireOAuthStart(result))
	})
	mux.HandleFunc("POST /api/servers/{id}/oauth/complete", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.OAuthCompleteRequest
		if err := decodeOAuth(w, r, &in, false); err != nil {
			fail(w, err)
			return
		}
		id := r.PathValue("id")
		if err := g.gw.CompleteServerOAuth(r.Context(), id, in.SessionID, gateway.OAuthCompleteInput{CallbackURL: in.CallbackURL, Code: in.Code, State: in.State, Iss: in.Iss}); err != nil {
			failOAuth(w, err)
			return
		}
		respond(w, 200, apitypes.OAuthCompleteResponse{Authorized: true, ServerID: id})
	})
	mux.HandleFunc("DELETE /api/servers/{id}/oauth", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.ClearServerOAuth(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Deleted{Deleted: true})
	})
	mux.HandleFunc("DELETE /api/servers/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.DeleteServer(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Deleted{Deleted: true})
	})

	mux.HandleFunc("POST /api/servers/{id}/sync", func(w http.ResponseWriter, r *http.Request) {
		n, err := g.gw.ImportMCP(r.Context(), r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.SyncServerResult{Imported: n})
	})
	mux.HandleFunc("POST /api/servers/openapi", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.ImportOpenAPIRequest
		// A 4 MB document can grow when JSON-escaped; the gateway enforces 4 MB itself.
		if _, err := decodeRawLimit(w, r, &in, 8<<20); err != nil {
			fail(w, err)
			return
		}
		result, err := g.gw.ImportOpenAPI(r.Context(), domainServer(in.Server), []byte(in.Spec), in.SpecURL, in.OperationIDs)
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.ImportOpenAPIResult{Imported: result.Imported, Endpoint: result.Endpoint, ClearedCredentials: result.ClearedCredentials, OAuthCleared: result.OAuthCleared})
	})
	mux.HandleFunc("PUT /api/tools", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.Tool
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := g.gw.SaveTool(domainTool(in)); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, in)
	})
	mux.HandleFunc("PATCH /api/tools/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.PatchToolRequest
		if err := decodeStrict(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		saved, err := g.gw.PatchTool(r.PathValue("id"), gateway.ToolPatch(in))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireTool(saved))
	})
	mux.HandleFunc("DELETE /api/tools/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.DeleteTool(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Deleted{Deleted: true})
	})
}

func failOAuth(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, context.Canceled):
		err = problem(http.StatusRequestTimeout, "OAuth 请求已取消", nil)
	case errors.Is(err, context.DeadlineExceeded):
		err = problem(http.StatusGatewayTimeout, "OAuth 请求超时", nil)
	}
	fail(w, err)
}
