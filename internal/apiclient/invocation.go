package apiclient

import (
	"context"
	"net/http"
	"net/url"

	"gatewaylab/internal/apitypes"
)

// CallOption adjusts one request to an invocation route: the catalog, a tool
// schema, discovery or an invocation. These routes honor repository scope, so
// a hook or CLI passes its scope here instead of building the request by hand.
type CallOption func(*callOptions)

type callOptions struct {
	agent     string
	signScope func([]byte) (string, error)
	simScope  *apitypes.SimScope
}

func newCallOptions(opts []CallOption) callOptions {
	var o callOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	return o
}

// WithAgent names the calling client in the agent query parameter. Send the
// agent a scope token was signed for.
func WithAgent(agent string) CallOption {
	return func(o *callOptions) { o.agent = agent }
}

// WithScopeToken sends an already signed scope token as X-Gateway-Scope. A
// token is single-use and bound to the request it was signed for, so sign a
// new one for every call; an empty token sends no header.
func WithScopeToken(token string) CallOption {
	return func(o *callOptions) {
		o.signScope = nil
		if token != "" {
			o.signScope = func([]byte) (string, error) { return token, nil }
		}
	}
}

// WithScopeSigner signs the scope token for this request. sign receives the
// exact JSON body that will be sent, or nil for a request without a body, and
// may return an empty token to send the request unsigned.
func WithScopeSigner(sign func(body []byte) (string, error)) CallOption {
	return func(o *callOptions) { o.signScope = sign }
}

// WithSimScope asks for an administrator's simulated repository scope. An
// empty repoKey selects the full repository view.
func WithSimScope(repoKey string) CallOption {
	return func(o *callOptions) { o.simScope = &apitypes.SimScope{RepoKey: repoKey} }
}

// invocation sends one invocation-route request. A request that carries a
// scope token is never redirected, so the token cannot reach another host.
func (c *Client) invocation(ctx context.Context, method, path string, q url.Values, body, out any, o callOptions) error {
	if o.agent != "" {
		q.Set("agent", o.agent)
	}
	if o.simScope != nil && body == nil {
		q.Set("sim_scope", o.simScope.RepoKey)
	}
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	client := c
	if o.signScope != nil {
		client = c.direct()
	}
	return client.doJSONWithScope(ctx, method, path, body, out, o.signScope)
}

func catalogQuery(actor string, includeDemo bool) url.Values {
	q := url.Values{}
	if actor != "" {
		q.Set("actor", actor)
	}
	if includeDemo {
		q.Set("include_demo", "true")
	}
	return q
}

// CatalogWithOptions calls GET /api/catalog with per-call scope options.
func (c *Client) CatalogWithOptions(ctx context.Context, actor string, includeDemo bool, opts ...CallOption) (apitypes.Catalog, error) {
	var out apitypes.Catalog
	err := c.invocation(ctx, http.MethodGet, "/catalog", catalogQuery(actor, includeDemo), nil, &out, newCallOptions(opts))
	return out, err
}

// CatalogServicesWithOptions calls GET /api/catalog/services with per-call
// scope options.
func (c *Client) CatalogServicesWithOptions(ctx context.Context, actor string, includeDemo bool, opts ...CallOption) (apitypes.ServiceCatalog, error) {
	var out apitypes.ServiceCatalog
	err := c.invocation(ctx, http.MethodGet, "/catalog/services", catalogQuery(actor, includeDemo), nil, &out, newCallOptions(opts))
	return out, err
}

// ToolSchemaWithOptions calls GET /api/tools/{id}/schema with per-call scope
// options.
func (c *Client) ToolSchemaWithOptions(ctx context.Context, toolID, actor string, opts ...CallOption) (apitypes.ToolSchema, error) {
	var out apitypes.ToolSchema
	err := c.invocation(ctx, http.MethodGet, "/tools/"+url.PathEscape(toolID)+"/schema", catalogQuery(actor, false), nil, &out, newCallOptions(opts))
	return out, err
}

// DiscoverWithOptions calls POST /api/discover with per-call scope options and
// decodes the full result. req is sent as given, apart from WithSimScope
// setting its SimScope and SummaryOnly being cleared.
func (c *Client) DiscoverWithOptions(ctx context.Context, req apitypes.DiscoverRequest, opts ...CallOption) (apitypes.DiscoverResult, error) {
	o := newCallOptions(opts)
	req.SummaryOnly = false
	if o.simScope != nil {
		req.SimScope = o.simScope
	}
	var out apitypes.DiscoverResult
	err := c.invocation(ctx, http.MethodPost, "/discover", url.Values{}, req, &out, o)
	return out, err
}

// DiscoverSummaryWithOptions is DiscoverWithOptions with summary_only set: the
// tools come back as capability summaries without their schemas.
func (c *Client) DiscoverSummaryWithOptions(ctx context.Context, req apitypes.DiscoverRequest, opts ...CallOption) (apitypes.DiscoverSummaryResult, error) {
	o := newCallOptions(opts)
	req.SummaryOnly = true
	if o.simScope != nil {
		req.SimScope = o.simScope
	}
	var out apitypes.DiscoverSummaryResult
	err := c.invocation(ctx, http.MethodPost, "/discover", url.Values{}, req, &out, o)
	return out, err
}

// InvokeWithOptions calls POST /api/invoke with per-call scope options.
//
// When policy requires approval the gateway answers 202 Accepted and runs
// nothing. That is not an error: the result carries the approval challenge,
// which PendingApproval reports.
func (c *Client) InvokeWithOptions(ctx context.Context, req apitypes.InvokeRequest, opts ...CallOption) (apitypes.InvokeResult, error) {
	o := newCallOptions(opts)
	if o.simScope != nil {
		req.SimScope = o.simScope
	}
	var out apitypes.InvokeResult
	err := c.invocation(ctx, http.MethodPost, "/invoke", url.Values{}, req, &out, o)
	return out, err
}

// PendingApproval reports an invocation the gateway accepted (202) without
// running it. The challenge names the approval to wait for; once it is
// approved, repeat the same request with ApprovalID set to its approval_id.
// It applies to the results of Invoke, InvokeWithOptions and CLIExec.
func PendingApproval(out apitypes.InvokeResult) (apitypes.ApprovalChallenge, bool) {
	if out.Approval == nil {
		return apitypes.ApprovalChallenge{}, false
	}
	return *out.Approval, true
}
