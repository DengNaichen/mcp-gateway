// Package apiclient provides a typed HTTP client for the gateway /api control plane.
package apiclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

const (
	defaultTimeout  = 190 * time.Second
	maxResponseSize = 8 << 20
	maxIconSize     = 1 << 20
)

// ErrUnauthorized indicates the shared gateway rejected a request with HTTP 401.
var ErrUnauthorized = errors.New("需要登录授权")

// APIError represents an HTTP error payload returned by the gateway backend.
type APIError struct {
	Status     int
	Message    string
	Detail     string
	Code       string
	RetryAfter time.Duration
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// IsUnauthorized reports whether err is or wraps ErrUnauthorized or HTTP 401.
func IsUnauthorized(err error) bool {
	if errors.Is(err, ErrUnauthorized) {
		return true
	}
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == http.StatusUnauthorized
}

// Option configures a Client created by New.
type Option func(*Client)

// WithTimeout overrides the underlying HTTP client timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if d > 0 && c.httpClient != nil {
			c.httpClient.Timeout = d
		}
	}
}

// WithHTTPClient replaces the underlying *http.Client used by Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

// Client is a strongly-typed HTTP client for the local gateway control plane.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// New creates a Client targeting baseURL.
func New(baseURL string, opts ...Option) *Client {
	c := &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: defaultTimeout,
			Transport: &http.Transport{
				Proxy: nil,
			},
		},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Client) newRequest(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+"/api"+path, body)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	return req, nil
}

// pathSegment escapes id as one path segment. The segments "." and ".." are
// valid registry IDs but mean path navigation when sent as they are: the
// gateway's router resolves them away and the request reaches another route.
func pathSegment(id string) string {
	switch id {
	case ".":
		return "%2E"
	case "..":
		return "%2E%2E"
	}
	return url.PathEscape(id)
}

func parseAPIError(resp *http.Response, respBytes []byte) *APIError {
	var errBody apitypes.Error
	_ = json.Unmarshal(respBytes, &errBody)
	msg := errBody.Error
	if msg == "" {
		if resp.StatusCode == http.StatusUnauthorized {
			msg = ErrUnauthorized.Error()
		} else {
			msg = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}
	var retryAfter time.Duration
	if sec, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && sec > 0 {
		retryAfter = time.Duration(sec) * time.Second
	} else if errBody.RetryAfterSeconds > 0 {
		retryAfter = time.Duration(errBody.RetryAfterSeconds) * time.Second
	}
	return &APIError{
		Status:     resp.StatusCode,
		Message:    msg,
		Detail:     errBody.Detail,
		Code:       errBody.Code,
		RetryAfter: retryAfter,
	}
}

// direct returns a copy of c that does not follow redirects, so a request and
// its scope header are never forwarded to a redirect target.
func (c *Client) direct() *Client {
	direct := *c
	hc := *c.httpClient
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	direct.httpClient = &hc
	return &direct
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	return c.doJSONWithScope(ctx, method, path, body, out, nil)
}

func doJSONValue[T any](c *Client, ctx context.Context, method, path string, body any) (T, error) {
	var out T
	err := c.doJSON(ctx, method, path, body, &out)
	return out, err
}

func (c *Client) doJSONWithScope(ctx context.Context, method, path string, body any, out any, signScope func([]byte) (string, error)) error {
	_, err := c.exchange(ctx, method, path, body, out, signScope)
	return err
}

// exchange sends one JSON request and decodes a 2xx response into out. It also
// returns the HTTP status, for the routes where two successes mean different
// things.
func (c *Client) exchange(ctx context.Context, method, path string, body any, out any, signScope func([]byte) (string, error)) (int, error) {
	var bodyReader io.Reader
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return 0, fmt.Errorf("encode request: %w", err)
		}
		bodyReader = bytes.NewReader(raw)
	}
	var scopeToken string
	if signScope != nil {
		var err error
		scopeToken, err = signScope(raw)
		if err != nil {
			return 0, err
		}
	}
	req, err := c.newRequest(ctx, method, path, bodyReader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	if scopeToken != "" {
		req.Header.Set("X-Gateway-Scope", scopeToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()

	return resp.StatusCode, decodeJSONResponse(resp, out, path == "/auth/login", signScope != nil && method == http.MethodGet)
}

func decodeJSONResponse(resp *http.Response, out any, login, requireOK bool) error {
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusUnauthorized && !login {
		return fmt.Errorf("%w: %w", ErrUnauthorized, parseAPIError(resp, respBytes))
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 || (requireOK && resp.StatusCode != http.StatusOK) {
		return parseAPIError(resp, respBytes)
	}

	if out != nil && len(bytes.TrimSpace(respBytes)) > 0 {
		if err := json.Unmarshal(respBytes, out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

// Health calls GET /api/health: liveness, build identity and instance ID. It
// needs no credentials, so it also tells an old gateway from an unreachable one.
func (c *Client) Health(ctx context.Context) (apitypes.Health, error) {
	return doJSONValue[apitypes.Health](c, ctx, http.MethodGet, "/health", nil)
}

func (c *Client) Bootstrap(ctx context.Context) (apitypes.Bootstrap, error) {
	boot, _, err := c.BootstrapConditional(ctx, "")
	if err != nil {
		return apitypes.Bootstrap{}, err
	}
	return *boot, nil
}

// BootstrapConditional returns a nil snapshot when the supplied ETag is current.
func (c *Client) BootstrapConditional(ctx context.Context, etag string) (*apitypes.Bootstrap, string, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/bootstrap", nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	tag := resp.Header.Get("ETag")
	if resp.StatusCode == http.StatusNotModified && etag != "" {
		return nil, tag, nil
	}
	var boot apitypes.Bootstrap
	if err := decodeJSONResponse(resp, &boot, false, true); err != nil {
		return nil, "", err
	}
	return &boot, tag, nil
}

func (c *Client) Events(ctx context.Context) ([]apitypes.Event, error) {
	return doJSONValue[[]apitypes.Event](c, ctx, http.MethodGet, "/events", nil)
}

// SetupStatus reads onboarding progress and current service readiness.
func (c *Client) SetupStatus(ctx context.Context) (apitypes.SetupStatus, error) {
	return doJSONValue[apitypes.SetupStatus](c, ctx, http.MethodGet, "/setup/status", nil)
}

func (c *Client) SaveSettings(ctx context.Context, settings apitypes.Settings, apiKey string, clearKey bool) error {
	payload := apitypes.SaveSettingsRequest{Settings: settings, KeyUpdate: apitypes.KeyUpdate{APIKey: apiKey, ClearKey: clearKey}}
	return c.doJSON(ctx, http.MethodPut, "/settings", payload, nil)
}

func (c *Client) PingModel(ctx context.Context, settings apitypes.Settings, profileID, apiKey string, clearKey bool) (apitypes.PingModelResult, error) {
	payload := apitypes.PingModelRequest{Settings: settings, ProfileID: profileID, KeyUpdate: apitypes.KeyUpdate{APIKey: apiKey, ClearKey: clearKey}}
	return doJSONValue[apitypes.PingModelResult](c, ctx, http.MethodPost, "/model/ping", payload)
}

func (c *Client) SaveModelProfile(ctx context.Context, profile apitypes.ModelProfile, apiKey string, clearKey bool) (apitypes.ModelProfile, error) {
	return c.SaveModelProfileRequest(ctx, apitypes.SaveModelProfileRequest{ModelProfile: profile, KeyUpdate: apitypes.KeyUpdate{APIKey: apiKey, ClearKey: clearKey}})
}

// SaveModelProfileRequest calls PUT /api/model-profiles with the full request,
// including SkipPing (save without the connectivity check) and KeepActive
// (save without switching the active profile).
func (c *Client) SaveModelProfileRequest(ctx context.Context, req apitypes.SaveModelProfileRequest) (apitypes.ModelProfile, error) {
	return doJSONValue[apitypes.ModelProfile](c, ctx, http.MethodPut, "/model-profiles", req)
}

func (c *Client) ActivateModelProfile(ctx context.Context, id string) (apitypes.ModelProfile, error) {
	return doJSONValue[apitypes.ModelProfile](c, ctx, http.MethodPost, "/model-profiles/"+pathSegment(id)+"/activate", nil)
}

func (c *Client) DeleteModelProfile(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/model-profiles/"+pathSegment(id), nil, nil)
}

func (c *Client) TestModel(ctx context.Context, settings apitypes.Settings, apiKey string, clearKey bool, intent string) (apitypes.DiscoverResult, error) {
	payload := apitypes.SetupModelRequest{Settings: settings, KeyUpdate: apitypes.KeyUpdate{APIKey: apiKey, ClearKey: clearKey}, Intent: intent}
	return doJSONValue[apitypes.DiscoverResult](c, ctx, http.MethodPost, "/setup/model", payload)
}

func (c *Client) MarketServers(ctx context.Context, query string) (apitypes.MarketSearchResult, error) {
	path := "/market"
	if q := strings.TrimSpace(query); q != "" {
		path += "?q=" + url.QueryEscape(q)
	}
	return doJSONValue[apitypes.MarketSearchResult](c, ctx, http.MethodGet, path, nil)
}

func (c *Client) InstallMarketServer(ctx context.Context, req apitypes.InstallMarketRequest) (apitypes.InstallMarketResult, error) {
	return doJSONValue[apitypes.InstallMarketResult](c, ctx, http.MethodPost, "/market/install", req)
}

func (c *Client) MarketIcon(ctx context.Context, id, iconURL string) ([]byte, string, error) {
	q := url.Values{}
	if id != "" {
		q.Set("id", id)
	}
	if iconURL != "" {
		q.Set("url", iconURL)
	}
	req, err := c.newRequest(ctx, http.MethodGet, "/market/icon?"+q.Encode(), nil)
	if err != nil {
		return nil, "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
		if resp.StatusCode == http.StatusUnauthorized {
			return nil, "", fmt.Errorf("%w: %w", ErrUnauthorized, parseAPIError(resp, respBytes))
		}
		return nil, "", parseAPIError(resp, respBytes)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxIconSize))
	if err != nil {
		return nil, "", err
	}
	return b, resp.Header.Get("Content-Type"), nil
}

func (c *Client) TestSource(ctx context.Context, server apitypes.Server) (apitypes.ConnectionCheck, error) {
	return doJSONValue[apitypes.ConnectionCheck](c, ctx, http.MethodPost, "/setup/source", server)
}

func (c *Client) SaveServer(ctx context.Context, server apitypes.Server) (apitypes.SavedServer, error) {
	return doJSONValue[apitypes.SavedServer](c, ctx, http.MethodPut, "/servers", server)
}

func (c *Client) SyncServer(ctx context.Context, serverID string) (int, error) {
	out, err := doJSONValue[apitypes.SyncServerResult](c, ctx, http.MethodPost, "/servers/"+pathSegment(serverID)+"/sync", struct{}{})
	return out.Imported, err
}

func (c *Client) EnableServerTools(ctx context.Context, serverID string, toolIDs []string) error {
	if toolIDs == nil {
		toolIDs = []string{}
	}
	return c.doJSON(ctx, http.MethodPost, "/servers/"+pathSegment(serverID)+"/tools", apitypes.EnableToolsRequest{IDs: toolIDs}, nil)
}

func (c *Client) SaveTool(ctx context.Context, tool apitypes.Tool) (apitypes.Tool, error) {
	return doJSONValue[apitypes.Tool](c, ctx, http.MethodPut, "/tools", tool)
}

func (c *Client) Discover(ctx context.Context, req apitypes.DiscoverRequest) (apitypes.DiscoverResult, error) {
	return c.DiscoverScoped(ctx, req, nil)
}

func (c *Client) DiscoverScoped(ctx context.Context, req apitypes.DiscoverRequest, sim *apitypes.SimScope) (apitypes.DiscoverResult, error) {
	req.SimScope = sim
	return doJSONValue[apitypes.DiscoverResult](c, ctx, http.MethodPost, "/discover", req)
}

func (c *Client) Invoke(ctx context.Context, req apitypes.InvokeRequest) (apitypes.InvokeResult, error) {
	return c.InvokeScoped(ctx, req, nil)
}

func (c *Client) InvokeScoped(ctx context.Context, req apitypes.InvokeRequest, sim *apitypes.SimScope) (apitypes.InvokeResult, error) {
	req.SimScope = sim
	return c.invokeResult(ctx, "/invoke", req, callOptions{})
}

func (c *Client) GetScopes(ctx context.Context) (apitypes.ScopeOverview, error) {
	return doJSONValue[apitypes.ScopeOverview](c, ctx, http.MethodGet, "/scopes", nil)
}

func (c *Client) SetScopeMode(ctx context.Context, enforce bool) error {
	return c.doJSON(ctx, http.MethodPut, "/scopes/mode", apitypes.ScopeModeRequest{Enforce: enforce}, nil)
}

func (c *Client) SetScopeMatrixLayout(ctx context.Context, layout apitypes.ScopeMatrixLayout) (apitypes.ScopeMatrixLayout, error) {
	if layout.RepoOrder == nil {
		layout.RepoOrder = []string{}
	}
	if layout.ServiceOrder == nil {
		layout.ServiceOrder = []string{}
	}
	if layout.HiddenServiceIDs == nil {
		layout.HiddenServiceIDs = []string{}
	}
	return doJSONValue[apitypes.ScopeMatrixLayout](c, ctx, http.MethodPut, "/scopes/matrix", layout)
}

func (c *Client) SaveRepository(ctx context.Context, in apitypes.SaveRepositoryRequest) (apitypes.Repository, error) {
	return doJSONValue[apitypes.Repository](c, ctx, http.MethodPut, "/scopes/repositories", in)
}

func (c *Client) DeleteRepository(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/scopes/repositories/"+pathSegment(id), nil, nil)
}

func (c *Client) SaveScopeRule(ctx context.Context, rule apitypes.ScopeRule) (apitypes.ScopeRule, error) {
	if rule.Grants == nil {
		rule.Grants = []apitypes.ServiceGrant{}
	}
	return doJSONValue[apitypes.ScopeRule](c, ctx, http.MethodPut, "/scopes/rules", rule)
}

func (c *Client) DeleteScopeRule(ctx context.Context, repoKey string) error {
	q := url.Values{}
	q.Set("repo_key", repoKey)
	return c.doJSON(ctx, http.MethodDelete, "/scopes/rules?"+q.Encode(), nil, nil)
}

func (c *Client) GetHookSnippet(ctx context.Context, agent string) (apitypes.ScopeSnippetResponse, error) {
	q := url.Values{}
	q.Set("agent", agent)
	return doJSONValue[apitypes.ScopeSnippetResponse](c, ctx, http.MethodGet, "/scopes/snippets?"+q.Encode(), nil)
}

func (c *Client) Catalog(ctx context.Context, includeDemo bool) (apitypes.Catalog, error) {
	q := url.Values{}
	if includeDemo {
		q.Set("include_demo", "true")
	}
	path := "/catalog"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return doJSONValue[apitypes.Catalog](c, ctx, http.MethodGet, path, nil)
}

// CatalogServices calls GET /api/catalog/services: the authorized services
// without their tools, with an etag that changes when the summary does.
func (c *Client) CatalogServices(ctx context.Context, includeDemo bool) (apitypes.ServiceCatalog, error) {
	return doJSONValue[apitypes.ServiceCatalog](c, ctx, http.MethodGet, catalogServicesPath(url.Values{}, includeDemo), nil)
}

// CatalogServicesWithScope is CatalogServices for a client hook: scopeToken is
// sent as X-Gateway-Scope and agent names the client the token was signed for.
// A scope token is single-use, so sign a new one for every call.
func (c *Client) CatalogServicesWithScope(ctx context.Context, agent, scopeToken string, includeDemo bool) (apitypes.ServiceCatalog, error) {
	q := url.Values{}
	if agent != "" {
		q.Set("agent", agent)
	}
	var out apitypes.ServiceCatalog
	err := c.direct().doJSONWithScope(ctx, http.MethodGet, catalogServicesPath(q, includeDemo), nil, &out, func([]byte) (string, error) { return scopeToken, nil })
	return out, err
}

func catalogServicesPath(q url.Values, includeDemo bool) string {
	if includeDemo {
		q.Set("include_demo", "true")
	}
	path := "/catalog/services"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return path
}

func (c *Client) ToolSchema(ctx context.Context, toolID string) (apitypes.ToolSchema, error) {
	return c.ToolSchemaScoped(ctx, toolID, nil)
}

func (c *Client) ToolSchemaScoped(ctx context.Context, toolID string, simScope *apitypes.SimScope) (apitypes.ToolSchema, error) {
	path := "/tools/" + pathSegment(toolID) + "/schema"
	q := url.Values{}
	if simScope != nil {
		q.Set("sim_scope", simScope.RepoKey)
	}
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return doJSONValue[apitypes.ToolSchema](c, ctx, http.MethodGet, path, nil)
}

// ImportOpenAPI asks the gateway to register server and the tools generated
// from an OpenAPI 3.0/3.1 document: specBytes when given, otherwise the
// document the gateway downloads from specURL.
func (c *Client) ImportOpenAPI(ctx context.Context, server apitypes.Server, specBytes []byte, specURL string, operationIDs []string) (apitypes.ImportOpenAPIResult, error) {
	req := apitypes.ImportOpenAPIRequest{Server: server, Spec: string(specBytes), SpecURL: strings.TrimSpace(specURL), OperationIDs: operationIDs}
	return doJSONValue[apitypes.ImportOpenAPIResult](c, ctx, http.MethodPost, "/servers/openapi", req)
}

func (c *Client) Maintenance(ctx context.Context) (apitypes.MaintenanceStatus, error) {
	return doJSONValue[apitypes.MaintenanceStatus](c, ctx, http.MethodGet, "/maintenance", nil)
}

func (c *Client) SaveMaintenanceSource(ctx context.Context, src apitypes.MaintenanceSource) error {
	return c.doJSON(ctx, http.MethodPut, "/maintenance/sources", src, nil)
}

func (c *Client) GetAcceptance(ctx context.Context, serverID string) (apitypes.AcceptanceSuite, error) {
	return doJSONValue[apitypes.AcceptanceSuite](c, ctx, http.MethodGet, "/maintenance/sources/"+pathSegment(serverID)+"/acceptance", nil)
}

func (c *Client) SaveAcceptance(ctx context.Context, serverID string, suite apitypes.AcceptanceSuite) error {
	return c.doJSON(ctx, http.MethodPut, "/maintenance/sources/"+pathSegment(serverID)+"/acceptance", suite, nil)
}

func (c *Client) RunMaintenance(ctx context.Context, serverID string, force bool) (apitypes.MaintenanceRun, error) {
	return doJSONValue[apitypes.MaintenanceRun](c, ctx, http.MethodPost, "/maintenance/sources/"+pathSegment(serverID)+"/run", apitypes.RunMaintenanceRequest{Force: force})
}

// GetMaintenanceRun returns the run of GET /api/maintenance/runs/{id} without
// its tool changes; GetMaintenanceRunDetails returns both.
func (c *Client) GetMaintenanceRun(ctx context.Context, runID string) (apitypes.MaintenanceRun, error) {
	resp, err := c.GetMaintenanceRunDetails(ctx, runID)
	return resp.Run, err
}

// GetMaintenanceRunDetails calls GET /api/maintenance/runs/{id}: the run and
// the tool changes it proposes.
func (c *Client) GetMaintenanceRunDetails(ctx context.Context, runID string) (apitypes.MaintenanceRunDetails, error) {
	return doJSONValue[apitypes.MaintenanceRunDetails](c, ctx, http.MethodGet, "/maintenance/runs/"+pathSegment(runID), nil)
}

// GetMaintenanceArtifact calls GET /api/maintenance/runs/{id}/artifacts/{name}.
// name is a key of the run's Artifacts.
func (c *Client) GetMaintenanceArtifact(ctx context.Context, runID, name string) (apitypes.MaintenanceArtifact, error) {
	return doJSONValue[apitypes.MaintenanceArtifact](c, ctx, http.MethodGet, "/maintenance/runs/"+pathSegment(runID)+"/artifacts/"+pathSegment(name), nil)
}

func (c *Client) CancelMaintenanceRun(ctx context.Context, runID string) error {
	return c.doJSON(ctx, http.MethodPost, "/maintenance/runs/"+pathSegment(runID)+"/cancel", struct{}{}, nil)
}

// PublishMaintenanceRun approves a ready run. req.Tools may override each
// candidate tool's visibility and description.
func (c *Client) PublishMaintenanceRun(ctx context.Context, runID string, req apitypes.PublishMaintenanceRequest) error {
	return c.doJSON(ctx, http.MethodPost, "/maintenance/runs/"+pathSegment(runID)+"/publish", req, nil)
}

// DismissMaintenanceRun keeps the current tools and closes a ready run.
func (c *Client) DismissMaintenanceRun(ctx context.Context, runID string) error {
	return c.doJSON(ctx, http.MethodPost, "/maintenance/runs/"+pathSegment(runID)+"/dismiss", struct{}{}, nil)
}

func (c *Client) RollbackMaintenanceRun(ctx context.Context, runID string) error {
	return c.doJSON(ctx, http.MethodPost, "/maintenance/runs/"+pathSegment(runID)+"/rollback", struct{}{}, nil)
}

func (c *Client) ServerCredentials(ctx context.Context, id string) (apitypes.ServerCredentials, error) {
	return doJSONValue[apitypes.ServerCredentials](c, ctx, http.MethodGet, "/servers/"+pathSegment(id)+"/credentials", nil)
}
func (c *Client) SaveServerCredentials(ctx context.Context, id string, values map[string]string) error {
	return c.doJSON(ctx, http.MethodPut, "/servers/"+pathSegment(id)+"/credentials", apitypes.SaveCredentialsRequest{Values: values}, nil)
}
func (c *Client) ClearServerOAuth(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/servers/"+pathSegment(id)+"/oauth", nil, nil)
}

func (c *Client) StartServerOAuth(ctx context.Context, serverID string) (apitypes.OAuthStartResponse, error) {
	return doJSONValue[apitypes.OAuthStartResponse](c.direct(), ctx, http.MethodPost, "/servers/"+pathSegment(serverID)+"/oauth/start", nil)
}

func (c *Client) CompleteServerOAuth(ctx context.Context, serverID string, req apitypes.OAuthCompleteRequest) (apitypes.OAuthCompleteResponse, error) {
	return doJSONValue[apitypes.OAuthCompleteResponse](c.direct(), ctx, http.MethodPost, "/servers/"+pathSegment(serverID)+"/oauth/complete", req)
}
