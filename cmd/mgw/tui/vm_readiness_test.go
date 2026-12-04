package tui

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"gatewaylab/internal/apitypes"
)

func TestReadinessStatesFoldIntoFourBuckets(t *testing.T) {
	now := fixedNow
	passed := apitypes.ConnectionCheck{Status: "ok", CheckedAt: now.Add(-time.Hour)}
	tool := func(enabled bool) []apitypes.Tool {
		return []apitypes.Tool{{ID: "svc.t", ServerID: "svc", Enabled: enabled}}
	}
	refs := apitypes.Server{ID: "svc", Name: "Svc", Kind: "mcp", Transport: "http", Enabled: true, Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}
	plain := apitypes.Server{ID: "svc", Name: "Svc", Kind: "mcp", Transport: "http", Enabled: true}
	oauth := apitypes.Server{ID: "svc", Name: "Svc", Kind: "mcp", Transport: "http", Enabled: true, OAuth: true}
	invokeFail := func(at time.Time, msg string) []apitypes.Event {
		d, _ := json.Marshal(map[string]string{"error": msg})
		return []apitypes.Event{{ID: "e", Kind: "invoke", Title: "svc.t", Status: "error", Time: at, Detail: d}}
	}
	tests := []struct {
		name   string
		server apitypes.Server
		tools  []apitypes.Tool
		check  *apitypes.ConnectionCheck
		creds  *apitypes.ServerCredentials
		events []apitypes.Event
		kind   readinessKind
		bucket bucket
	}{
		{"ready", plain, tool(true), &passed, nil, nil, readyOK, bucketReady},
		{"disabled wins over missing credentials", apitypes.Server{ID: "svc", Headers: refs.Headers}, tool(true), &passed, &apitypes.ServerCredentials{Credentials: []apitypes.CredentialStatus{{Name: "TOKEN"}}}, nil, readyDisabled, bucketDisabled},
		{"demo", apitypes.Server{ID: "svc", Demo: true, Enabled: true}, nil, nil, nil, nil, readyDemo, bucketDisabled},
		{"missing credential", refs, tool(true), &passed, &apitypes.ServerCredentials{Credentials: []apitypes.CredentialStatus{{Name: "TOKEN"}}}, nil, readyMissingCreds, bucketAttention},
		{"missing credential from check error before status loads", refs, tool(true), &apitypes.ConnectionCheck{Status: "error", Detail: "gateway process environment is missing: TOKEN", CheckedAt: now}, nil, nil, readyMissingCreds, bucketAttention},
		{"oauth not signed in", oauth, tool(true), &passed, &apitypes.ServerCredentials{OAuth: &apitypes.OAuthStatus{Enabled: true}}, nil, readyOAuthRequired, bucketAttention},
		{"failed check", plain, tool(true), &apitypes.ConnectionCheck{Status: "error", Message: "dial tcp: refused", CheckedAt: now}, nil, nil, readyConnError, bucketAttention},
		{"upstream failure after a passing check", plain, tool(true), &passed, nil, invokeFail(now, "upstream: 502"), readyInvokeError, bucketAttention},
		{"caller mistake never marks the service down", plain, tool(true), &passed, nil, invokeFail(now, "参数不符合工具 schema: missing query"), readyOK, bucketReady},
		{"scope rejection is the caller's problem", plain, tool(true), &passed, nil, invokeFail(now, "scope_required"), readyOK, bucketReady},
		{"newer passing check supersedes an older failure", plain, tool(true), &passed, nil, invokeFail(now.Add(-2*time.Hour), "upstream: 502"), readyOK, bucketReady},
		{"never checked", plain, tool(true), nil, nil, nil, readyUnverified, bucketPending},
		{"stale check", plain, tool(true), &apitypes.ConnectionCheck{Status: "ok", Stale: true, CheckedAt: now}, nil, nil, readyUnverified, bucketPending},
		{"no open tools", plain, tool(false), &passed, nil, nil, readyNoOpenTools, bucketPending},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var check apitypes.ConnectionCheck
			if tt.check != nil {
				check = *tt.check
			}
			r := evaluateReadiness(tt.server, tt.tools, check, tt.check != nil, tt.creds, invokeRecords(tt.events))
			if r.Kind != tt.kind || r.Bucket() != tt.bucket {
				t.Fatalf("got kind %d bucket %v (%q), want kind %d bucket %v", r.Kind, r.Bucket(), r.Summary, tt.kind, tt.bucket)
			}
		})
	}
}

func TestTriageOrdersBucketsAndNames(t *testing.T) {
	servers := []apitypes.Server{
		{ID: "z", Name: "zeta", Kind: "mcp", Enabled: true},
		{ID: "a", Name: "Alpha", Kind: "mcp", Enabled: true},
		{ID: "off", Name: "Off", Enabled: false},
		{ID: "bad", Name: "Bad", Kind: "mcp", Enabled: true},
		{ID: "demo", Name: "Demo", Demo: true, Enabled: true},
	}
	tools := []apitypes.Tool{{ID: "z.t", ServerID: "z", Enabled: true}, {ID: "a.t", ServerID: "a", Enabled: true}, {ID: "bad.t", ServerID: "bad", Enabled: true}}
	ok := apitypes.ConnectionCheck{Status: "ok", CheckedAt: fixedNow}
	setup := apitypes.SetupStatus{SourceChecks: map[string]apitypes.ConnectionCheck{"z": ok, "a": ok, "bad": {Status: "error", CheckedAt: fixedNow}}}
	b := triage(servers, tools, setup, nil, nil)
	names := func(rows []serviceRow) []string {
		var out []string
		for _, r := range rows {
			out = append(out, r.Server.ID)
		}
		return out
	}
	if got := names(b[bucketAttention]); !slices.Equal(got, []string{"bad"}) {
		t.Fatalf("attention = %v", got)
	}
	if got := names(b[bucketReady]); !slices.Equal(got, []string{"a", "z"}) {
		t.Fatalf("ready = %v, want case-insensitive name order", got)
	}
	if got := names(b[bucketDisabled]); !slices.Equal(got, []string{"off"}) {
		t.Fatalf("disabled = %v; demo services are not listed", got)
	}
}

func TestReferencedEnvVarsAndMissingParse(t *testing.T) {
	s := apitypes.Server{Headers: map[string]string{"A": "Bearer ${TOKEN}", "B": "$HOST/x"}, Env: map[string]string{"C": "${TOKEN}"}}
	if got := referencedEnvVars(s); !slices.Equal(got, []string{"HOST", "TOKEN"}) {
		t.Fatalf("referencedEnvVars = %v", got)
	}
	if got := missingVarsFromError("exec: gateway process environment is missing: B, A, B; retry"); !slices.Equal(got, []string{"A", "B"}) {
		t.Fatalf("missingVarsFromError = %v", got)
	}
}
