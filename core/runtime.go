package core

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
)

type Identity struct {
	Principal policy.Principal
	Scope     request.EventScope
	Session   string
	Trace     tooltrace.Correlation
}

// NewSnapshot returns a local-routing view with the default discovery limit.
func NewSnapshot(r registry.Registry) Snapshot {
	return Snapshot{Catalog: r, Routing: routing.Options{Local: true}, MaxTools: 5}
}

// Snapshot is an immutable view for one principal and declared skill.
// The zero scope mode enforces the supplied grants.
type Snapshot struct {
	Catalog registry.Registry
	// PreparedCatalog replaces Catalog when supplied. Reuse it across requests
	// until the tool or service configuration changes.
	PreparedCatalog *catalog.Snapshot
	Rules           []policy.Rule
	Mode            policy.ScopeMode
	RuleKey         string
	Grants          []policy.BaselineGrant
	Skill           policy.SkillAdmission
	Routing         routing.Options
	Model           string
	Client          routing.Client
	MaxTools        int
}

func (s Snapshot) validateRules() error {
	for _, rule := range s.Rules {
		if rule.Enabled {
			if err := policy.ValidateRule(rule); err != nil {
				return err
			}
		}
	}
	return nil
}
func (s Snapshot) tool(id string) (registry.Tool, bool) {
	if s.PreparedCatalog != nil {
		return s.PreparedCatalog.Tool(id)
	}
	i := slices.IndexFunc(s.Catalog.Tools, func(t registry.Tool) bool { return t.ID == id })
	if i < 0 {
		return registry.Tool{}, false
	}
	return s.Catalog.Tools[i], true
}

func (s Snapshot) server(id string) (registry.Server, bool) {
	if s.PreparedCatalog != nil {
		return s.PreparedCatalog.Server(id)
	}
	i := slices.IndexFunc(s.Catalog.Servers, func(server registry.Server) bool { return server.ID == id })
	if i < 0 {
		return registry.Server{}, false
	}
	return s.Catalog.Servers[i], true
}

func (s Snapshot) Authorize(id Identity, t registry.Tool, skill string) policy.Decision {
	return policy.Evaluate(s.policyInput(id, t, skill), s.Rules)
}

func (s Snapshot) AuthorizeWithoutTrace(id Identity, t registry.Tool, skill string) policy.Decision {
	return policy.EvaluateWithoutTrace(s.policyInput(id, t, skill), s.Rules)
}

func (s Snapshot) policyInput(id Identity, t registry.Tool, skill string) policy.Input {
	return policy.Input{
		Principal:       id.Principal,
		Available:       t.Enabled,
		ScopeMode:       s.Mode,
		RepoID:          id.Scope.RepoID,
		BaselineRuleKey: s.RuleKey,
		BaselineGrants:  s.Grants,
		ServiceID:       t.ServerID,
		ToolID:          t.ID,
		ReadOnly:        t.ReadOnly,
		SkillID:         skill,
		Skill:           s.Skill,
	}
}

// SnapshotReader calls use synchronously once and returns its error. The view
// and its maps and slices must stay immutable until the request completes,
// including after use returns. A host may attach its read transaction to
// the callback context to order approval claims and configuration publication.
// Model, credential and upstream calls run after this callback returns.
type SnapshotReader func(ctx context.Context, id Identity, skill string, use func(context.Context, Snapshot) error) error

// Credentials are scoped to this request's verified identity and service.
// BearerToken supplies per-user OAuth for remote MCP or HTTP. ExtraSecrets may
// read refreshed tokens after a managed upstream call for response redaction.
type Credentials struct {
	// RateLimitKey identifies an upstream quota shared by multiple principals.
	// When empty, each principal has a separate quota.
	RateLimitKey string
	// Transport can provide mTLS, an egress proxy or another per-user transport.
	Transport    http.RoundTripper
	Lookup       func(string) string
	BearerToken  string
	ExtraSecrets func() []string
	// ManagedMCPGeneration binds a host-managed MCP call to its configuration snapshot.
	ManagedMCPGeneration uint64
}

type Event struct {
	ID, TraceID, ErrorCode string
	Duration               time.Duration
	ServiceFailure         bool
	Subject                string
	Kind, Status, Title    string
	Started                time.Time
	Meta                   request.AuditMeta
	Detail                 any
}

// ManagedTools supplies host-owned CLI, adapter and stateful MCP sessions.
// Remote HTTP and ordinary remote MCP are dispatched by the runtime.
type ManagedTools interface {
	ResolveCommand(command, workDir string) string
	ValidateCLI(registry.Server, registry.Tool, map[string]any) error
	Call(context.Context, Identity, registry.Server, registry.Tool, Credentials, map[string]any) (any, error)
}

type Options struct {
	// DiscoverAuditTitle optionally redacts an intent for the audit sink.
	// By default discovery events carry only the operation name.
	DiscoverAuditTitle func(string) string
	// UpstreamImplementation identifies the client when dialing a remote MCP server.
	// Empty Name and Version fields default to "mcp-gateway-core" and "1".
	UpstreamImplementation mcp.Implementation
	// UpstreamTimeout limits tool execution after authorization and credential lookup.
	// Non-positive values use 45 seconds. A shorter caller deadline takes precedence.
	UpstreamTimeout time.Duration
	// UpstreamRetry sets the maximum total attempts, including the first. One disables retries.
	// Zero uses GATEWAY_UPSTREAM_MAX_ATTEMPTS, defaulting to two.
	UpstreamRetry int

	// UpstreamTransport is shared by credential-independent HTTP and pooled MCP connections.
	UpstreamTransport http.RoundTripper
	// MaxMCPSessions bounds live and retiring sessions. Zero preserves unlimited capacity.
	MaxMCPSessions int

	ResolveIdentity func(context.Context) (Identity, error)
	ReadSnapshot    SnapshotReader
	Credentials     func(context.Context, Identity, registry.Server) (Credentials, error)
	// A nil backend denies requests that require an approval or present an approval ID.
	Approvals approval.Backend
	// Audit runs synchronously before the operation returns and may be called
	// concurrently by other requests. The host owns event persistence.
	Audit   func(context.Context, Event)
	Tracer  *tooltrace.Recorder
	Managed ManagedTools
	// ErrorDetail optionally supplies a host-redacted diagnostic for discovery audit events.
	// The default records stable codes and safe diagnostics.
	ErrorDetail func(error) string
}

type Runtime struct {
	argsDigests argumentDigests
	budgets     remote.Budgets
	opts        Options
	mcpPool     remote.MCPPool
}

// Close releases the runtime's upstream MCP sessions.
func (g *Runtime) Close() { g.mcpPool.Close() }

// InvalidateMCP closes connections for a service after a host configuration
// or credential change. Old in-flight snapshots cannot refill the pool.
func (g *Runtime) InvalidateMCP(serverID string) { g.mcpPool.Invalidate(serverID) }

func New(opts Options) (*Runtime, error) {
	if opts.ResolveIdentity == nil || opts.ReadSnapshot == nil || opts.Credentials == nil || opts.Audit == nil || opts.Tracer == nil {
		return nil, errors.New("gateway core requires identity, snapshots, credentials, audit and tracing")
	}
	if opts.UpstreamImplementation.Name == "" {
		opts.UpstreamImplementation.Name = "mcp-gateway-core"
	}
	if opts.UpstreamImplementation.Version == "" {
		opts.UpstreamImplementation.Version = "1"
	}
	if opts.UpstreamTimeout <= 0 {
		opts.UpstreamTimeout = 45 * time.Second
	}
	if opts.DiscoverAuditTitle == nil {
		opts.DiscoverAuditTitle = func(string) string { return "discover_tools" }
	}
	return &Runtime{opts: opts, mcpPool: remote.MCPPool{MaxSessions: opts.MaxMCPSessions}}, nil
}

func newID() string { return uuid.NewString() }
