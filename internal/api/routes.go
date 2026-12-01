package api

import "gatewaylab/internal/apitypes"

// apiRoutes documents every /api route registered by handler(): its request
// body and its success responses, as apitypes values. docs/api/openapi.json is
// generated from this table, and contract_test.go keeps the table, the mux and
// each handler's decode/respond types in agreement. Error responses are always
// apitypes.Error and are added by the generator.
var apiRoutes = []route{
	{Method: "GET", Path: "/api/health", Summary: "Liveness and instance identity", Public: true, Responses: ok(apitypes.Health{})},
	{Method: "GET", Path: "/api/bootstrap", Summary: "Everything the control plane needs for its first screen", Responses: ok(apitypes.Bootstrap{})},
	{Method: "GET", Path: "/api/events", Summary: "Recent activity", Responses: ok([]apitypes.Event{})},
	{Method: "GET", Path: "/api/events/query", Summary: "Query audit activity with cursor pagination", Authenticated: true, LocalAdminOnly: true, Query: []query{
		{"actor", "string", "Actor ID. Shared non-admin callers are restricted to their own ID"},
		{"repo_id", "string", "Repository ID"},
		{"service_id", "string", "Service ID"},
		{"protocol", "string", "Service protocol"},
		{"action", "string", "Exact tool action"},
		{"skill_id", "string", "Declared skill ID"},
		{"decision", "string", "Policy effect"},
		{"status", "string", "Event status"},
		{"q", "string", "Substring of title, action, or service ID"},
		{"kind", "string", "Event kind, such as discover, invoke or approval"},
		{"approval_id", "string", "Approval ID"},
		{"rule_id", "string", "Policy rule ID"},
		{"limit", "integer", "Page size. Default 100, maximum 500"},
		{"before", "string", "next_cursor of the preceding page, an RFC3339Nano timestamp or a time|id cursor. Returns older events, newest first"},
		{"after", "string", "Follows the log: returns events in the order they were committed and always sets next_cursor. Pass that next_cursor back to read each event committed since exactly once. Also takes an RFC3339Nano timestamp or a time|id cursor as a starting point"},
	}, Responses: ok(apitypes.EventPage{})},
	{Method: "GET", Path: "/api/events/{id}", Summary: "One audit event with its full detail", Authenticated: true, LocalAdminOnly: true, Responses: ok(apitypes.Event{})},

	{Method: "GET", Path: "/api/approvals", Summary: "List recent approvals, pending first", Query: []query{{"status", "string", "Approval status"}, {"limit", "integer", "Page size. Default 100, maximum 500"}}, Responses: ok([]apitypes.Approval{})},
	{Method: "GET", Path: "/api/approvals/{id}", Summary: "One approval", Responses: ok(apitypes.Approval{})},
	{Method: "POST", Path: "/api/approvals/{id}/approve", Summary: "Approve a pending request for one execution", Request: apitypes.ApprovalDecisionRequest{}, OptionalBody: true, Responses: ok(apitypes.Approval{})},
	{Method: "POST", Path: "/api/approvals/{id}/deny", Summary: "Deny a pending request", Request: apitypes.ApprovalDecisionRequest{}, OptionalBody: true, Responses: ok(apitypes.Approval{})},

	{Method: "GET", Path: "/api/policies", Summary: "Policy rules and repository baseline enforcement", Responses: ok(apitypes.PolicyOverview{})},
	{Method: "PUT", Path: "/api/policies/rules", Summary: "Create or update a deny or approval rule", Request: apitypes.PolicyRule{}, Responses: ok(apitypes.PolicyRule{})},
	{Method: "DELETE", Path: "/api/policies/rules/{id}", Summary: "Delete a policy rule", Responses: ok(apitypes.Deleted{})},
	{Method: "POST", Path: "/api/policies/evaluate", Summary: "Simulate a policy decision without executing a tool or recording activity", Request: apitypes.PolicyEvaluateRequest{}, Responses: ok(apitypes.PolicyEvaluateResult{})},

	{Method: "GET", Path: "/api/skills", Summary: "List caller-declared skill admission rules", Responses: ok([]apitypes.Skill{})},
	{Method: "PUT", Path: "/api/skills", Summary: "Save a caller-declared skill allowlist", Request: apitypes.Skill{}, Responses: ok(apitypes.Skill{})},
	{Method: "DELETE", Path: "/api/skills/{id}", Summary: "Delete a caller-declared skill allowlist", Responses: ok(apitypes.Deleted{})},

	{Method: "GET", Path: "/api/auth/me", Summary: "The caller's identity", Authenticated: true, Responses: ok(apitypes.AuthMe{})},
	{Method: "POST", Path: "/api/auth/login", Summary: "Exchange an access token for a session cookie (shared mode)", Public: true, Request: apitypes.LoginRequest{}, Responses: ok(apitypes.LoginResult{})},
	{Method: "POST", Path: "/api/auth/logout", Summary: "End the session", Authenticated: true, Responses: ok(apitypes.SignedOut{})},

	{Method: "GET", Path: "/api/catalog", Summary: "Authorized services and tool summaries", Invocation: true, Query: []query{actorQuery, simScopeQuery, {"include_demo", "boolean", "Include demo services"}}, Responses: ok(apitypes.Catalog{})},
	{Method: "GET", Path: "/api/catalog/services", Summary: "Authorized service summaries with a change-detection etag", Invocation: true, Query: []query{actorQuery, simScopeQuery, {"include_demo", "boolean", "Include demo services"}}, Responses: ok(apitypes.ServiceCatalog{})},
	{Method: "GET", Path: "/api/tools/{id}/schema", Summary: "Full definition of one authorized tool", Invocation: true, Query: []query{actorQuery, simScopeQuery}, Responses: ok(apitypes.ToolSchema{})},
	{Method: "POST", Path: "/api/discover", Summary: "Route an intent to a small set of authorized tools", Invocation: true, Request: apitypes.DiscoverRequest{}, Responses: ok(oneOf{apitypes.DiscoverResult{}, apitypes.DiscoverSummaryResult{}})},
	{Method: "POST", Path: "/api/invoke", Summary: "Invoke a registered tool", Invocation: true, Request: apitypes.InvokeRequest{}, Responses: map[int]any{200: apitypes.InvokeResult{}, 202: apitypes.InvokeResult{}}},
	{Method: "POST", Path: "/api/cli/exec", Summary: "Invoke a controlled GitHub CLI tool", Invocation: true, Request: apitypes.CLIExecRequest{}, Responses: map[int]any{200: apitypes.InvokeResult{}, 202: apitypes.InvokeResult{}}},

	{Method: "GET", Path: "/api/servers", Summary: "List registered tool sources", Responses: ok(apitypes.ServerList{})},
	{Method: "GET", Path: "/api/servers/{id}", Summary: "One registered tool source", Responses: ok(apitypes.Server{})},
	{Method: "PUT", Path: "/api/servers", Summary: "Create or replace a tool source", Request: apitypes.Server{}, Responses: ok(apitypes.Server{})},
	{Method: "PATCH", Path: "/api/servers/{id}", Summary: "Update the given fields of a tool source; omitted fields and their saved credentials are kept", Request: apitypes.PatchServerRequest{}, Responses: ok(apitypes.Server{})},
	{Method: "POST", Path: "/api/servers/openapi", Summary: "Register an HTTP source and the tools generated from its OpenAPI document", Request: apitypes.ImportOpenAPIRequest{}, Responses: ok(apitypes.ImportOpenAPIResult{})},
	{Method: "GET", Path: "/api/servers/{id}/credentials", Summary: "Read credential availability without secret values", Responses: ok(apitypes.ServerCredentials{})},
	{Method: "PUT", Path: "/api/servers/{id}/credentials", Summary: "Save or clear service credentials", Request: apitypes.SaveCredentialsRequest{}, Responses: ok(apitypes.Saved{})},
	{Method: "POST", Path: "/api/servers/{id}/oauth/start", Summary: "Start OAuth login and return a browser authorization URL", Request: apitypes.OAuthStartRequest{}, OptionalBody: true, Responses: ok(apitypes.OAuthStartResponse{})},
	{Method: "POST", Path: "/api/servers/{id}/oauth/complete", Summary: "Complete OAuth login with a pasted callback URL or code and state", Request: apitypes.OAuthCompleteRequest{}, Responses: ok(apitypes.OAuthCompleteResponse{})},
	{Method: "DELETE", Path: "/api/servers/{id}/oauth", Summary: "Clear a service's cached and saved OAuth session", Responses: ok(apitypes.Deleted{})},
	{Method: "DELETE", Path: "/api/servers/{id}", Summary: "Delete a service, its tools and saved credentials", Responses: ok(apitypes.Deleted{})},

	{Method: "POST", Path: "/api/servers/{id}/sync", Summary: "Re-read an MCP source's tools/list", Responses: ok(apitypes.SyncServerResult{})},
	{Method: "GET", Path: "/api/servers/{id}/tools", Summary: "Management view of a source's tools, enabled and disabled", Responses: ok(apitypes.ToolList{})},
	{Method: "POST", Path: "/api/servers/{id}/tools", Summary: "Choose which of a source's tools are enabled", Request: apitypes.EnableToolsRequest{}, Responses: ok(apitypes.Saved{})},
	{Method: "GET", Path: "/api/tools", Summary: "Management view of every registered tool, enabled and disabled", Query: []query{{"server_id", "string", "Only tools of this source"}, {"enabled", "boolean", "Only enabled (true) or disabled (false) tools"}}, Responses: ok(apitypes.ToolList{})},
	{Method: "PUT", Path: "/api/tools", Summary: "Create or replace a tool", Request: apitypes.Tool{}, Responses: ok(apitypes.Tool{})},
	{Method: "PATCH", Path: "/api/tools/{id}", Summary: "Update the given fields of one tool without touching its siblings", Request: apitypes.PatchToolRequest{}, Responses: ok(apitypes.Tool{})},
	{Method: "DELETE", Path: "/api/tools/{id}", Summary: "Delete one tool", Responses: ok(apitypes.Deleted{})},

	{Method: "GET", Path: "/api/setup/status", Summary: "Onboarding progress", Responses: ok(apitypes.SetupStatus{})},
	{Method: "POST", Path: "/api/setup/source", Summary: "Save a source and test its connection", Request: apitypes.Server{}, Responses: map[int]any{200: apitypes.ConnectionCheck{}, 400: apitypes.Error{}}},
	{Method: "POST", Path: "/api/setup/model", Summary: "Save model settings and try a routing request", Request: apitypes.SetupModelRequest{}, Responses: ok(apitypes.DiscoverResult{})},
	{Method: "POST", Path: "/api/model/ping", Summary: "Test model connectivity without saving", Request: apitypes.PingModelRequest{}, Responses: ok(apitypes.PingModelResult{})},
	{Method: "GET", Path: "/api/settings", Summary: "The active model settings", Responses: ok(apitypes.SettingsStatus{})},
	{Method: "PUT", Path: "/api/settings", Summary: "Save the active model settings", Request: apitypes.SaveSettingsRequest{}, Responses: ok(apitypes.Saved{})},
	{Method: "GET", Path: "/api/model-profiles", Summary: "List saved model profiles", Responses: ok(apitypes.ModelProfileList{})},
	{Method: "PUT", Path: "/api/model-profiles", Summary: "Create or update a model profile after a passing connectivity check (skip_ping saves without it; keep_active leaves the active profile unchanged)", Request: apitypes.SaveModelProfileRequest{}, Responses: ok(apitypes.ModelProfile{})},
	{Method: "POST", Path: "/api/model-profiles/{id}/activate", Summary: "Make a model profile active", Responses: ok(apitypes.ModelProfile{})},
	{Method: "DELETE", Path: "/api/model-profiles/{id}", Summary: "Delete a model profile", Responses: ok(apitypes.Deleted{})},

	{Method: "GET", Path: "/api/market", Summary: "Search installable MCP servers", Query: []query{{"q", "string", "Search text"}}, Responses: ok(apitypes.MarketSearchResult{})},
	{Method: "GET", Path: "/api/market/icon", Summary: "Proxied market icon", Query: []query{{"id", "string", "Market server ID"}, {"url", "string", "Icon URL"}}, Responses: ok(binary{"image/*"})},
	{Method: "POST", Path: "/api/market/install", Summary: "Install a market server", Request: apitypes.InstallMarketRequest{}, Responses: ok(apitypes.InstallMarketResult{})},

	{Method: "GET", Path: "/api/scopes", Summary: "Repository scopes, rules and observed repositories", Responses: ok(apitypes.ScopeOverview{})},
	{Method: "PUT", Path: "/api/scopes/mode", Summary: "Turn scope enforcement on or off", Request: apitypes.ScopeModeRequest{}, Responses: ok(apitypes.ScopeModeRequest{})},
	{Method: "PUT", Path: "/api/scopes/repositories", Summary: "Create or update a repository", Request: apitypes.SaveRepositoryRequest{}, Responses: ok(apitypes.Repository{})},
	{Method: "DELETE", Path: "/api/scopes/repositories/{id}", Summary: "Delete a repository", Responses: ok(apitypes.Deleted{})},
	{Method: "PUT", Path: "/api/scopes/rules", Summary: "Create or replace a scope rule", Request: apitypes.ScopeRule{}, Responses: ok(apitypes.ScopeRule{})},
	{Method: "DELETE", Path: "/api/scopes/rules", Summary: "Delete a scope rule", Query: []query{{"repo_key", "string", "Rule repository key"}}, Responses: ok(apitypes.Deleted{})},
	{Method: "GET", Path: "/api/scopes/snippets", Summary: "Hook configuration snippet for an agent", Query: []query{{"agent", "string", "Agent key"}}, Responses: ok(apitypes.ScopeSnippetResponse{})},

	{Method: "GET", Path: "/api/maintenance", Summary: "Maintenance runtime, sources and recent runs", Responses: ok(apitypes.MaintenanceStatus{})},
	{Method: "PUT", Path: "/api/maintenance/sources", Summary: "Create or update a maintenance source", Request: apitypes.MaintenanceSource{}, Responses: ok(apitypes.Saved{})},
	{Method: "GET", Path: "/api/maintenance/sources/{id}/acceptance", Summary: "A source's acceptance suite", Responses: ok(apitypes.AcceptanceSuite{})},
	{Method: "PUT", Path: "/api/maintenance/sources/{id}/acceptance", Summary: "Replace a source's acceptance suite", Request: apitypes.AcceptanceSuite{}, Responses: ok(apitypes.Saved{})},
	{Method: "POST", Path: "/api/maintenance/sources/{id}/run", Summary: "Start a maintenance run", Request: apitypes.RunMaintenanceRequest{}, OptionalBody: true, Responses: map[int]any{202: apitypes.MaintenanceRun{}}},
	{Method: "POST", Path: "/api/maintenance/sources/{id}/webhook/{provider}", Summary: "Repository event webhook (authenticated by the provider signature)", Public: true, Request: rawBody{"application/json"}, Responses: map[int]any{200: apitypes.WebhookResult{}, 202: apitypes.WebhookResult{}}},
	{Method: "GET", Path: "/api/maintenance/runs/{id}", Summary: "A run and its tool changes", Responses: ok(apitypes.MaintenanceRunDetails{})},
	{Method: "GET", Path: "/api/maintenance/runs/{id}/artifacts/{name}", Summary: "One run artifact", Responses: ok(apitypes.MaintenanceArtifact{})},
	{Method: "POST", Path: "/api/maintenance/runs/{id}/cancel", Summary: "Cancel a run", Responses: ok(apitypes.Cancelled{})},
	{Method: "POST", Path: "/api/maintenance/runs/{id}/publish", Summary: "Publish a run's tools", Responses: ok(apitypes.Published{})},
	{Method: "POST", Path: "/api/maintenance/runs/{id}/rollback", Summary: "Roll back to a run's baseline", Responses: ok(apitypes.RolledBack{})},
}

type route struct {
	Method, Path, Summary string
	// Public routes skip shared-mode authentication.
	Public bool
	// Authenticated routes are open to any authenticated principal (including non-admin) in shared mode.
	Authenticated bool
	// LocalAdminOnly also protects this route with the configured local admin token.
	LocalAdminOnly bool
	// Invocation routes are open to non-admin principals and honor repository
	// scope (?agent= and X-Gateway-Scope).
	Invocation bool
	Query      []query
	// Request is the JSON body type; nil when the route reads no body.
	Request any
	// OptionalBody routes accept an empty body as the zero Request.
	OptionalBody bool
	Responses    map[int]any
}

type query struct{ Name, Type, Description string }

func (r route) requiresAdmin() bool      { return !r.Public && !r.Invocation && !r.Authenticated }
func (r route) requiresLocalAdmin() bool { return r.LocalAdminOnly || r.requiresAdmin() }

// oneOf documents a response whose shape depends on the request.
type oneOf []any

// binary documents a non-JSON response body.
type binary struct{ MediaType string }

// rawBody documents a request body passed through unparsed (webhook payloads).
type rawBody struct{ MediaType string }

var actorQuery = query{"actor", "string", "Simulated identity in local mode; ignored when the caller is authenticated"}
var simScopeQuery = query{"sim_scope", "string", "Administrator simulation repository key. An explicitly empty value selects the full repository view."}

func ok(body any) map[int]any { return map[int]any{200: body} }
