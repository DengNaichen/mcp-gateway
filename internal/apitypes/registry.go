package apitypes

// Server is a registered tool source (PUT /api/servers, POST /api/setup/source).
type Server struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Description   string            `json:"description"`
	Kind          string            `json:"kind"`
	Endpoint      string            `json:"endpoint"`
	Headers       map[string]string `json:"headers,omitempty"`
	Enabled       bool              `json:"enabled"`
	Demo          bool              `json:"demo,omitempty"`
	Transport     string            `json:"transport,omitempty"`
	AutoSync      bool              `json:"auto_sync,omitempty"`
	OAuth         bool              `json:"oauth,omitempty"`
	Command       string            `json:"command,omitempty"`
	CommandSHA256 string            `json:"command_sha256,omitempty"`
	Args          []string          `json:"args,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	WorkDir       string            `json:"work_dir,omitempty"`
	RedactFields  []string          `json:"redact_fields,omitempty"`
	RedactEmails  bool              `json:"redact_emails,omitempty"`
}

// Tool is a registered tool (PUT /api/tools).
type Tool struct {
	ID           string         `json:"id"`
	ServerID     string         `json:"server_id"`
	Name         string         `json:"name"`
	Description  string         `json:"description"`
	Tags         []string       `json:"tags"`
	InputSchema  map[string]any `json:"input_schema"`
	Enabled      bool           `json:"enabled"`
	ReadOnly     bool           `json:"read_only"`
	Method       string         `json:"method,omitempty"`
	Path         string         `json:"path,omitempty"`
	Example      map[string]any `json:"example,omitempty"`
	Adapter      string         `json:"adapter,omitempty"`
	Revision     string         `json:"revision,omitempty"`
	HTTP         *HTTPMapping   `json:"http,omitempty"`
	OutputSchema map[string]any `json:"output_schema,omitempty"`
}

// SavedServer is returned by PUT /api/servers and PATCH /api/servers/{id}.
//
// A save that changes the upstream target (HTTP or remote MCP endpoint; stdio
// command, args or work_dir; CLI command pin) clears every saved credential of
// the server that the request did not supply again, and its OAuth session.
// ClearedCredentials lists the cleared names, never values; the server then
// reports them as missing.
type SavedServer struct {
	Server
	ClearedCredentials []string `json:"cleared_credentials,omitempty"`
	OAuthCleared       bool     `json:"oauth_cleared,omitempty"`
}

// PatchServerRequest is sent to PATCH /api/servers/{id}. A field that is
// omitted or null keeps its current value; a field that is present replaces
// it, so an empty map or list clears it. Unknown fields are rejected.
//
// Saved credentials are pruned when Headers or Env is present and no longer
// references them, and cleared when the patch changes the upstream target
// (see SavedServer). Otherwise every saved credential is kept.
type PatchServerRequest struct {
	Name          *string            `json:"name,omitempty"`
	Description   *string            `json:"description,omitempty"`
	Kind          *string            `json:"kind,omitempty"`
	Endpoint      *string            `json:"endpoint,omitempty"`
	Headers       *map[string]string `json:"headers,omitempty"`
	Enabled       *bool              `json:"enabled,omitempty"`
	Transport     *string            `json:"transport,omitempty"`
	AutoSync      *bool              `json:"auto_sync,omitempty"`
	OAuth         *bool              `json:"oauth,omitempty"`
	Command       *string            `json:"command,omitempty"`
	CommandSHA256 *string            `json:"command_sha256,omitempty"`
	Args          *[]string          `json:"args,omitempty"`
	Env           *map[string]string `json:"env,omitempty"`
	WorkDir       *string            `json:"work_dir,omitempty"`
	RedactFields  *[]string          `json:"redact_fields,omitempty"`
	RedactEmails  *bool              `json:"redact_emails,omitempty"`
	// Credentials is write-only: values for references of the patched
	// definition, saved atomically with it and never returned. An empty
	// value removes that credential. A credential supplied here survives a
	// target change in the same patch.
	Credentials *map[string]string `json:"credentials,omitempty"`
}

// PatchToolRequest is sent to PATCH /api/tools/{id}. A field that is omitted
// or null keeps its current value. Unknown fields are rejected. On a tool of a
// controlled CLI source only Enabled may change.
type PatchToolRequest struct {
	Description *string   `json:"description,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	Enabled     *bool     `json:"enabled,omitempty"`
	ReadOnly    *bool     `json:"read_only,omitempty"`
}

// ToolSchema is the authorized tool returned by GET /api/tools/{id}/schema.
type ToolSchema struct {
	Tool
	NeedsApproval bool `json:"needs_approval,omitempty"`
}

// HTTPMapping is the deterministic HTTP call contract of a tool imported from OpenAPI.
type HTTPMapping struct {
	Parameters []HTTPParameter         `json:"parameters"`
	Body       bool                    `json:"body,omitempty"`
	Responses  map[string]HTTPResponse `json:"responses,omitempty"`
}

type HTTPParameter struct {
	Name    string `json:"name"`
	In      string `json:"in"`
	Style   string `json:"style"`
	Explode bool   `json:"explode"`
}

type HTTPResponse struct {
	MediaType string         `json:"media_type"`
	Schema    map[string]any `json:"schema,omitempty"`
}

// Registry is the full server and tool snapshot.
type Registry struct {
	Servers []Server `json:"servers"`
	Tools   []Tool   `json:"tools"`
}

// ServerList is returned by GET /api/servers.
type ServerList struct {
	Items []Server `json:"items"`
}

// ToolList is the management view returned by GET /api/tools and
// GET /api/servers/{id}/tools. It includes disabled tools.
type ToolList struct {
	Items []Tool `json:"items"`
}

// ToolFilter narrows GET /api/tools. A nil Enabled lists both states.
type ToolFilter struct {
	ServerID string
	Enabled  *bool
}

// SyncServerResult is returned by POST /api/servers/{id}/sync.
type SyncServerResult struct {
	Imported int `json:"imported"`
}

// EnableToolsRequest is sent to POST /api/servers/{id}/tools.
type EnableToolsRequest struct {
	IDs []string `json:"ids"`
}

// Capability is the compact tool summary used by the catalog.
type Capability struct {
	ID            string   `json:"id"`
	ServerID      string   `json:"server_id"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	Tags          []string `json:"tags"`
	ReadOnly      bool     `json:"read_only"`
	NeedsApproval bool     `json:"needs_approval,omitempty"`
}

type CatalogServer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	ToolCount   int    `json:"tool_count"`
}

// Catalog is returned by GET /api/catalog.
type Catalog struct {
	Servers []CatalogServer `json:"servers"`
	Tools   []Capability    `json:"tools"`
}

// ServiceSummary is one authorized service without its tool list.
type ServiceSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	AccessMode  string `json:"access_mode"` // "rw" | "ro"
	ToolCount   int    `json:"tool_count"`
}

// ServiceCatalog is returned by GET /api/catalog/services. ETag changes
// whenever the repository scope or any service summary does.
type ServiceCatalog struct {
	RepoID      string           `json:"repo_id,omitempty"`
	RepoKey     string           `json:"repo_key,omitempty"`
	RepoName    string           `json:"repo_name,omitempty"`
	ScopeStatus string           `json:"scope_status"`
	ETag        string           `json:"etag"`
	Services    []ServiceSummary `json:"services"`
}

// ImportOpenAPIRequest is sent to POST /api/servers/openapi. The server parses
// Spec (OpenAPI 3.0/3.1 JSON or YAML) or, when Spec is empty, downloads SpecURL.
type ImportOpenAPIRequest struct {
	Server       Server   `json:"server"`
	Spec         string   `json:"spec,omitempty"`
	SpecURL      string   `json:"spec_url,omitempty"`
	OperationIDs []string `json:"operation_ids,omitempty"`
}

// ImportOpenAPIResult is returned by POST /api/servers/openapi.
// Re-importing over an existing server with a different endpoint clears its
// saved credentials like any other target change (see SavedServer).
type ImportOpenAPIResult struct {
	Endpoint           string   `json:"endpoint"`
	Imported           int      `json:"imported"`
	ClearedCredentials []string `json:"cleared_credentials,omitempty"`
	OAuthCleared       bool     `json:"oauth_cleared,omitempty"`
}

// SaveCredentialsRequest updates secrets for existing environment references.
// An empty value explicitly removes that reference's saved credential.
type SaveCredentialsRequest struct {
	Values map[string]string `json:"values"`
}
type CredentialStatus struct {
	Name        string `json:"name"`
	Configured  bool   `json:"configured"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}
type OAuthStatus struct {
	Enabled    bool `json:"enabled,omitempty"`
	Authorized bool `json:"authorized,omitempty"`
}
type OAuthUpgradeInfo struct {
	Title    string `json:"title"`
	Endpoint string `json:"endpoint"`
	Homepage string `json:"homepage,omitempty"`
}
type ServerCredentials struct {
	Persistent   bool               `json:"persistent"`
	Credentials  []CredentialStatus `json:"credentials"`
	OAuth        *OAuthStatus       `json:"oauth,omitempty"`
	OAuthUpgrade *OAuthUpgradeInfo  `json:"oauth_upgrade,omitempty"`
}
