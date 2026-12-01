package tui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"gatewaylab/cmd/gatewayctl/internal/redact"
	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
)

// Request deadlines. apiclient's own 190 s timeout is sized for slow LLM
// discovery; the console needs to notice a dead gateway quickly.
const (
	readTimeout  = 6 * time.Second
	writeTimeout = 12 * time.Second
	slowTimeout  = 30 * time.Second
)

// GatewayAPI is the part of the /api control plane the console uses. Every
// gateway read and write goes through it; the console imports no backend
// package.
type GatewayAPI interface {
	Health(ctx context.Context) (apitypes.Health, error)
	AuthMe(ctx context.Context) (apitypes.AuthMe, error)
	Bootstrap(ctx context.Context) (apitypes.Bootstrap, error)
	SetupStatus(ctx context.Context) (apitypes.SetupStatus, error)

	ListServers(ctx context.Context) ([]apitypes.Server, error)
	GetServer(ctx context.Context, id string) (apitypes.Server, error)
	PatchServer(ctx context.Context, id string, patch apitypes.PatchServerRequest) (apitypes.Server, error)
	ListTools(ctx context.Context, filter apitypes.ToolFilter) ([]apitypes.Tool, error)
	PatchTool(ctx context.Context, id string, patch apitypes.PatchToolRequest) (apitypes.Tool, error)
	Skills(ctx context.Context) ([]apitypes.Skill, error)
	TestSource(ctx context.Context, server apitypes.Server) (apitypes.ConnectionCheck, error)
	SyncServer(ctx context.Context, serverID string) (int, error)

	ServerCredentials(ctx context.Context, id string) (apitypes.ServerCredentials, error)
	SaveServerCredentials(ctx context.Context, id string, values map[string]string) error
	StartServerOAuth(ctx context.Context, serverID string) (apitypes.OAuthStartResponse, error)
	CompleteServerOAuth(ctx context.Context, serverID string, req apitypes.OAuthCompleteRequest) (apitypes.OAuthCompleteResponse, error)

	Approvals(ctx context.Context, status string, limit int) ([]apitypes.Approval, error)
	GetApproval(ctx context.Context, id string) (apitypes.Approval, error)
	Approve(ctx context.Context, id string, req apitypes.ApprovalDecisionRequest) (apitypes.Approval, error)
	Deny(ctx context.Context, id string, req apitypes.ApprovalDecisionRequest) (apitypes.Approval, error)
	QueryEvents(ctx context.Context, filter apitypes.EventFilter) (apitypes.EventPage, error)
	GetEvent(ctx context.Context, id string) (apitypes.Event, error)

	GetScopes(ctx context.Context) (apitypes.ScopeOverview, error)
	SetScopeMode(ctx context.Context, enforce bool) error
	SaveRepository(ctx context.Context, in apitypes.SaveRepositoryRequest) (apitypes.Repository, error)
	SaveScopeRule(ctx context.Context, rule apitypes.ScopeRule) (apitypes.ScopeRule, error)
	GetHookSnippet(ctx context.Context, agent string) (apitypes.ScopeSnippetResponse, error)
	Policies(ctx context.Context) (apitypes.PolicyOverview, error)
	SavePolicyRule(ctx context.Context, rule apitypes.PolicyRule) (apitypes.PolicyRule, error)
	DeletePolicyRule(ctx context.Context, id string) error

	GetSettings(ctx context.Context) (apitypes.SettingsStatus, error)
	ListModelProfiles(ctx context.Context) (apitypes.ModelProfileList, error)
	ActivateModelProfile(ctx context.Context, id string) (apitypes.ModelProfile, error)
	PingModel(ctx context.Context, settings apitypes.Settings, profileID, apiKey string, clearKey bool) (apitypes.PingModelResult, error)
	SaveModelProfileRequest(ctx context.Context, req apitypes.SaveModelProfileRequest) (apitypes.ModelProfile, error)
}

var _ GatewayAPI = (*apiclient.Client)(nil)

// NewAPI wraps c so every call carries a bounded deadline: reads 6 s,
// mutations 12 s, connection checks, syncs and pings 30 s. private lists
// values the client sends on every request (the management token): an
// error whose text echoes one, even escaped, never reaches the screen.
func NewAPI(c *apiclient.Client, private ...string) GatewayAPI {
	return bounded{c: c, private: slices.DeleteFunc(slices.Clone(private), func(s string) bool { return s == "" })}
}

type bounded struct {
	c       *apiclient.Client
	private []string
}

func call[T any](b bounded, ctx context.Context, d time.Duration, fn func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	v, err := fn(ctx)
	return v, b.guard(err)
}

func call0(b bounded, ctx context.Context, d time.Duration, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	return b.guard(fn(ctx))
}

// guard replaces the display text of an error that echoes a private value.
// The original stays wrapped so status codes still classify it.
func (b bounded) guard(err error) error {
	if err == nil || len(b.private) == 0 {
		return err
	}
	text := err.Error()
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) {
		text += " " + apiErr.Message + " " + apiErr.Detail + " " + apiErr.Code
	}
	if redact.Leaks(text, b.private...) {
		return redactedError{text: redact.ErrPrivate.Error(), err: err}
	}
	return err
}

func (b bounded) Health(ctx context.Context) (apitypes.Health, error) {
	return call(b, ctx, readTimeout, b.c.Health)
}
func (b bounded) AuthMe(ctx context.Context) (apitypes.AuthMe, error) {
	return call(b, ctx, readTimeout, b.c.AuthMe)
}
func (b bounded) Bootstrap(ctx context.Context) (apitypes.Bootstrap, error) {
	return call(b, ctx, readTimeout, b.c.Bootstrap)
}
func (b bounded) SetupStatus(ctx context.Context) (apitypes.SetupStatus, error) {
	return call(b, ctx, readTimeout, b.c.SetupStatus)
}
func (b bounded) ListServers(ctx context.Context) ([]apitypes.Server, error) {
	return call(b, ctx, readTimeout, b.c.ListServers)
}
func (b bounded) GetServer(ctx context.Context, id string) (apitypes.Server, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.Server, error) { return b.c.GetServer(ctx, id) })
}
func (b bounded) PatchServer(ctx context.Context, id string, p apitypes.PatchServerRequest) (apitypes.Server, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.Server, error) { return b.c.PatchServer(ctx, id, p) })
}
func (b bounded) ListTools(ctx context.Context, f apitypes.ToolFilter) ([]apitypes.Tool, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) ([]apitypes.Tool, error) { return b.c.ListTools(ctx, f) })
}
func (b bounded) PatchTool(ctx context.Context, id string, p apitypes.PatchToolRequest) (apitypes.Tool, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.Tool, error) { return b.c.PatchTool(ctx, id, p) })
}
func (b bounded) Skills(ctx context.Context) ([]apitypes.Skill, error) {
	return call(b, ctx, readTimeout, b.c.Skills)
}
func (b bounded) TestSource(ctx context.Context, s apitypes.Server) (apitypes.ConnectionCheck, error) {
	return call(b, ctx, slowTimeout, func(ctx context.Context) (apitypes.ConnectionCheck, error) { return b.c.TestSource(ctx, s) })
}
func (b bounded) SyncServer(ctx context.Context, id string) (int, error) {
	return call(b, ctx, slowTimeout, func(ctx context.Context) (int, error) { return b.c.SyncServer(ctx, id) })
}
func (b bounded) ServerCredentials(ctx context.Context, id string) (apitypes.ServerCredentials, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.ServerCredentials, error) { return b.c.ServerCredentials(ctx, id) })
}
func (b bounded) SaveServerCredentials(ctx context.Context, id string, values map[string]string) error {
	return call0(b, ctx, writeTimeout, func(ctx context.Context) error { return b.c.SaveServerCredentials(ctx, id, values) })
}
func (b bounded) StartServerOAuth(ctx context.Context, id string) (apitypes.OAuthStartResponse, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.OAuthStartResponse, error) { return b.c.StartServerOAuth(ctx, id) })
}
func (b bounded) CompleteServerOAuth(ctx context.Context, id string, r apitypes.OAuthCompleteRequest) (apitypes.OAuthCompleteResponse, error) {
	return call(b, ctx, slowTimeout, func(ctx context.Context) (apitypes.OAuthCompleteResponse, error) {
		return b.c.CompleteServerOAuth(ctx, id, r)
	})
}
func (b bounded) Approvals(ctx context.Context, status string, limit int) ([]apitypes.Approval, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) ([]apitypes.Approval, error) { return b.c.Approvals(ctx, status, limit) })
}
func (b bounded) GetApproval(ctx context.Context, id string) (apitypes.Approval, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.Approval, error) { return b.c.GetApproval(ctx, id) })
}
func (b bounded) Approve(ctx context.Context, id string, r apitypes.ApprovalDecisionRequest) (apitypes.Approval, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.Approval, error) { return b.c.Approve(ctx, id, r) })
}
func (b bounded) Deny(ctx context.Context, id string, r apitypes.ApprovalDecisionRequest) (apitypes.Approval, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.Approval, error) { return b.c.Deny(ctx, id, r) })
}
func (b bounded) QueryEvents(ctx context.Context, f apitypes.EventFilter) (apitypes.EventPage, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.EventPage, error) { return b.c.QueryEvents(ctx, f) })
}
func (b bounded) GetEvent(ctx context.Context, id string) (apitypes.Event, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.Event, error) { return b.c.GetEvent(ctx, id) })
}
func (b bounded) GetScopes(ctx context.Context) (apitypes.ScopeOverview, error) {
	return call(b, ctx, readTimeout, b.c.GetScopes)
}
func (b bounded) SetScopeMode(ctx context.Context, enforce bool) error {
	return call0(b, ctx, writeTimeout, func(ctx context.Context) error { return b.c.SetScopeMode(ctx, enforce) })
}
func (b bounded) SaveRepository(ctx context.Context, in apitypes.SaveRepositoryRequest) (apitypes.Repository, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.Repository, error) { return b.c.SaveRepository(ctx, in) })
}
func (b bounded) SaveScopeRule(ctx context.Context, r apitypes.ScopeRule) (apitypes.ScopeRule, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.ScopeRule, error) { return b.c.SaveScopeRule(ctx, r) })
}
func (b bounded) GetHookSnippet(ctx context.Context, agent string) (apitypes.ScopeSnippetResponse, error) {
	return call(b, ctx, readTimeout, func(ctx context.Context) (apitypes.ScopeSnippetResponse, error) {
		return b.c.GetHookSnippet(ctx, agent)
	})
}
func (b bounded) Policies(ctx context.Context) (apitypes.PolicyOverview, error) {
	return call(b, ctx, readTimeout, b.c.Policies)
}
func (b bounded) SavePolicyRule(ctx context.Context, r apitypes.PolicyRule) (apitypes.PolicyRule, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.PolicyRule, error) { return b.c.SavePolicyRule(ctx, r) })
}
func (b bounded) DeletePolicyRule(ctx context.Context, id string) error {
	return call0(b, ctx, writeTimeout, func(ctx context.Context) error { return b.c.DeletePolicyRule(ctx, id) })
}
func (b bounded) GetSettings(ctx context.Context) (apitypes.SettingsStatus, error) {
	return call(b, ctx, readTimeout, b.c.GetSettings)
}
func (b bounded) ListModelProfiles(ctx context.Context) (apitypes.ModelProfileList, error) {
	return call(b, ctx, readTimeout, b.c.ListModelProfiles)
}
func (b bounded) ActivateModelProfile(ctx context.Context, id string) (apitypes.ModelProfile, error) {
	return call(b, ctx, writeTimeout, func(ctx context.Context) (apitypes.ModelProfile, error) { return b.c.ActivateModelProfile(ctx, id) })
}
func (b bounded) PingModel(ctx context.Context, s apitypes.Settings, profileID, apiKey string, clearKey bool) (apitypes.PingModelResult, error) {
	return call(b, ctx, slowTimeout, func(ctx context.Context) (apitypes.PingModelResult, error) {
		return b.c.PingModel(ctx, s, profileID, apiKey, clearKey)
	})
}
func (b bounded) SaveModelProfileRequest(ctx context.Context, r apitypes.SaveModelProfileRequest) (apitypes.ModelProfile, error) {
	return call(b, ctx, slowTimeout, func(ctx context.Context) (apitypes.ModelProfile, error) { return b.c.SaveModelProfileRequest(ctx, r) })
}

// isTransportError reports a failure to reach the gateway at all, as
// opposed to an HTTP error the gateway returned.
func isTransportError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) {
		return false
	}
	var apiErr *apiclient.APIError
	return !errors.As(err, &apiErr)
}

// apiStatus returns the HTTP status and stable code of a gateway error.
func apiStatus(err error) (int, string) {
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) {
		return apiErr.Status, apiErr.Code
	}
	return 0, ""
}

func isForbidden(err error) bool {
	status, _ := apiStatus(err)
	return status == http.StatusForbidden || apiclient.IsUnauthorized(err)
}

// errText renders a gateway error for display: sanitized, single line.
// Requests that carried private input use privateErrText instead.
func errText(err error) string {
	if err == nil {
		return ""
	}
	var red redactedError
	if errors.As(err, &red) {
		return red.text
	}
	msg := err.Error()
	var apiErr *apiclient.APIError
	if errors.As(err, &apiErr) && apiErr.Detail != "" && apiErr.Detail != apiErr.Message {
		msg += ": " + apiErr.Detail
	}
	if errors.Is(err, context.DeadlineExceeded) {
		msg = "request timed out"
	}
	return sanitizeLine(msg)
}

// privateErrText renders the failure of a request that carried private
// input: a credential value, an API key, an OAuth callback URL. The
// gateway's message is never shown, because an upstream error can reflect
// any part of the input (a code, a state, a short or escaped value); only
// the HTTP status and the stable error code are.
func privateErrText(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.DeadlineExceeded):
		return "request timed out"
	case isTransportError(err):
		return "gateway unreachable"
	}
	status, code := apiStatus(err)
	text := fmt.Sprintf("gateway returned HTTP %d", status)
	if code = safeCode(code); code != "" {
		text += " (" + code + ")"
	}
	return text
}

// safeCode keeps an error code only if it is a plain identifier.
func safeCode(code string) string {
	if len(code) > 64 {
		return ""
	}
	for _, c := range code {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.') {
			return ""
		}
	}
	return code
}

// redactedError carries a display text decided before the error reached the
// model. It unwraps to the original error so status codes still classify
// it; its text is the only thing ever shown.
type redactedError struct {
	text string
	err  error
}

func (e redactedError) Error() string { return e.text }
func (e redactedError) Unwrap() error { return e.err }
