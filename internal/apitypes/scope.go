package apitypes

// ScopeMatrixLayout persists repository row order, service column order, and hidden service columns.
type ScopeMatrixLayout struct {
	RepoOrder        []string `json:"repo_order"`
	ServiceOrder     []string `json:"service_order"`
	HiddenServiceIDs []string `json:"hidden_service_ids"`
}

// ScopeOverview is returned by GET /api/scopes and embedded in the bootstrap.
type ScopeOverview struct {
	Enforce      bool              `json:"enforce"`
	HookBinPath  string            `json:"hook_bin_path"`
	Repositories []Repository      `json:"repositories"`
	Rules        []ScopeRule       `json:"rules"`
	Observed     []ObservedRepo    `json:"observed"`
	Matrix       ScopeMatrixLayout `json:"matrix"`
}

type Repository struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	GitCommonDirs []string `json:"git_common_dirs"`
	RootPaths     []string `json:"root_paths"`
	RemoteHint    string   `json:"remote_hint"`
	CreatedAt     string   `json:"created_at"`
}

// ServiceGrant grants one service with access "rw" or "ro" and an optional tool subset.
type ServiceGrant struct {
	ServerID string   `json:"server_id"`
	Access   string   `json:"access"`
	ToolIDs  []string `json:"tool_ids"`
}

// ScopeRule binds repo_key to service grants (PUT /api/scopes/rules).
type ScopeRule struct {
	RepoKey   string         `json:"repo_key"`
	Grants    []ServiceGrant `json:"grants"`
	UpdatedAt string         `json:"updated_at"`
}

type ObservedRepo struct {
	Fingerprint  string `json:"fingerprint"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Root         string `json:"root"`
	GitCommonDir string `json:"git_common_dir"`
	RemoteHint   string `json:"remote_hint"`
	LastAgent    string `json:"last_agent"`
	LastSeen     string `json:"last_seen"`
	RequestCount int    `json:"request_count"`
}

// ScopeSnippetResponse is returned by GET /api/scopes/snippets.
type ScopeSnippetResponse struct {
	Agent        string `json:"agent"`
	ConfigPath   string `json:"config_path"`
	MCPURL       string `json:"mcp_url"`
	HookBinPath  string `json:"hook_bin_path"`
	Instructions string `json:"instructions"`
	Snippet      string `json:"snippet"`
}

// SimScope simulates a repository scope for control-plane testing.
type SimScope struct {
	RepoKey string `json:"repo_key"`
}

// EventScope is the scope decision recorded on a discovery or invocation.
type EventScope struct {
	Agent        string `json:"agent"`
	RepoID       string `json:"repo_id"`
	RepoName     string `json:"repo_name"`
	Kind         string `json:"kind,omitempty"`
	Root         string `json:"root"`
	GitCommonDir string `json:"git_common_dir,omitempty"`
	RemoteHint   string `json:"remote_hint,omitempty"`
	MatchedRule  string `json:"matched_rule"`
	Status       string `json:"status"`
}

// ScopeModeRequest is sent to PUT /api/scopes/mode and echoed back.
type ScopeModeRequest struct {
	Enforce bool `json:"enforce"`
}

// SaveRepositoryRequest is sent to PUT /api/scopes/repositories.
type SaveRepositoryRequest struct {
	ID            string   `json:"id,omitempty"`
	Name          string   `json:"name,omitempty"`
	Path          string   `json:"path,omitempty"`
	GitCommonDirs []string `json:"git_common_dirs,omitempty"`
	RootPaths     []string `json:"root_paths,omitempty"`
	RemoteHint    string   `json:"remote_hint,omitempty"`
}
