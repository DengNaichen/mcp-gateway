package apiclient

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gatewaylab/internal/apitypes"
)

type recordedCall struct {
	Method, Path, Query, Scope, Bearer, Body string
}

// invocationServer answers every invocation route and records what it was sent.
func invocationServer(t *testing.T) (*Client, *[]recordedCall) {
	t.Helper()
	calls := &[]recordedCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		*calls = append(*calls, recordedCall{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("X-Gateway-Scope"), r.Header.Get("Authorization"), string(body)})
		switch r.URL.Path {
		case "/api/catalog":
			_, _ = w.Write([]byte(`{"servers":[{"id":"svc"}],"tools":[]}`))
		case "/api/catalog/services":
			_, _ = w.Write([]byte(`{"scope_status":"bound","etag":"e1","services":[]}`))
		case "/api/tools/svc.read/schema":
			_, _ = w.Write([]byte(`{"id":"svc.read","needs_approval":true}`))
		case "/api/discover":
			if bytes.Contains(body, []byte(`"summary_only":true`)) {
				_, _ = w.Write([]byte(`{"id":"d1","status":"selected","tools":[{"id":"svc.read","read_only":true}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"d1","status":"selected","tools":[{"id":"svc.read","input_schema":{"type":"object"},"reason":"match"}]}`))
		case "/api/invoke", "/api/cli/exec":
			// The request names the 202 body it wants back: "accepted:" + body.
			if _, accepted, ok := strings.Cut(r.Header.Get("X-Test-Reply"), "accepted:"); ok {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(accepted))
				return
			}
			if bytes.Contains(body, []byte(`"tool_id":"svc.write"`)) {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"status":"approval_required","tool_id":"svc.write","approval":{"approval_id":"apv_1","expires_in":1800,"message":"wait","summary":"svc.write {}"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"id":"i1","tool_id":"svc.read","protocol":"http","data":{"ok":true}}`))
		case "/api/moved":
			_, _ = w.Write([]byte(`{}`))
		default:
			http.Redirect(w, r, "/api/moved", http.StatusFound)
		}
	}))
	t.Cleanup(srv.Close)
	return New(srv.URL, WithToken("bearer-1")), calls
}

func TestInvocationOptionsCarryScopeAgentAndSimulation(t *testing.T) {
	c, calls := invocationServer(t)
	ctx := context.Background()
	var signed [][]byte
	signer := WithScopeSigner(func(body []byte) (string, error) {
		signed = append(signed, body)
		return "signed-token", nil
	})

	if out, err := c.CatalogWithOptions(ctx, "developer", true, WithAgent("gatewayctl"), signer); err != nil || len(out.Servers) != 1 {
		t.Fatalf("catalog: %+v %v", out, err)
	}
	if out, err := c.CatalogServicesWithOptions(ctx, "", false, WithAgent("codex"), WithScopeToken("presigned")); err != nil || out.ETag != "e1" {
		t.Fatalf("catalog services: %+v %v", out, err)
	}
	if out, err := c.ToolSchemaWithOptions(ctx, "svc.read", "developer", WithSimScope("")); err != nil || out.ID != "svc.read" || !out.NeedsApproval {
		t.Fatalf("tool schema: %+v %v", out, err)
	}
	discover := apitypes.DiscoverRequest{Intent: "read status", Actor: "developer", SummaryOnly: true}
	if out, err := c.DiscoverWithOptions(ctx, discover, signer); err != nil || len(out.Tools) != 1 || out.Tools[0].Reason != "match" || out.Tools[0].InputSchema == nil {
		t.Fatalf("discover: %+v %v", out, err)
	}
	if out, err := c.DiscoverSummaryWithOptions(ctx, apitypes.DiscoverRequest{Intent: "read status"}, WithSimScope("repo-a")); err != nil || len(out.Tools) != 1 || !out.Tools[0].ReadOnly {
		t.Fatalf("discover summary: %+v %v", out, err)
	}
	invoke := apitypes.InvokeRequest{ToolID: "svc.read", Arguments: map[string]any{"id": 1}, Actor: "developer"}
	if out, err := c.InvokeWithOptions(ctx, invoke, WithAgent("gatewayctl"), signer); err != nil || out.ID != "i1" {
		t.Fatalf("invoke: %+v %v", out, err)
	}

	want := []recordedCall{
		{"GET", "/api/catalog", "actor=developer&agent=gatewayctl&include_demo=true", "signed-token", "Bearer bearer-1", ""},
		{"GET", "/api/catalog/services", "agent=codex", "presigned", "Bearer bearer-1", ""},
		{"GET", "/api/tools/svc.read/schema", "actor=developer&sim_scope=", "", "Bearer bearer-1", ""},
		{"POST", "/api/discover", "", "signed-token", "Bearer bearer-1", `{"intent":"read status","actor":"developer"}`},
		{"POST", "/api/discover", "", "", "Bearer bearer-1", `{"intent":"read status","summary_only":true,"sim_scope":{"repo_key":"repo-a"}}`},
		{"POST", "/api/invoke", "agent=gatewayctl", "signed-token", "Bearer bearer-1", `{"tool_id":"svc.read","arguments":{"id":1},"actor":"developer"}`},
	}
	if len(*calls) != len(want) {
		t.Fatalf("recorded %d calls, want %d: %+v", len(*calls), len(want), *calls)
	}
	for i, call := range *calls {
		if call != want[i] {
			t.Errorf("call %d:\n got  %+v\n want %+v", i, call, want[i])
		}
	}
	// The signer sees exactly the bytes that were sent, and nil for a GET.
	if len(signed) != 3 || signed[0] != nil || string(signed[1]) != want[3].Body || string(signed[2]) != want[5].Body {
		t.Fatalf("signed bodies: %q", signed)
	}
}

func TestInvokeSurfacesTheApprovalChallenge(t *testing.T) {
	c, _ := invocationServer(t)
	ctx := context.Background()

	done, err := c.InvokeWithOptions(ctx, apitypes.InvokeRequest{ToolID: "svc.read"})
	if err != nil {
		t.Fatal(err)
	}
	if challenge, pending := PendingApproval(done); pending {
		t.Fatalf("a completed invocation reports a pending approval: %+v", challenge)
	}

	for name, invoke := range map[string]func(apitypes.InvokeRequest) (apitypes.InvokeResult, error){
		"InvokeWithOptions": func(req apitypes.InvokeRequest) (apitypes.InvokeResult, error) {
			return c.InvokeWithOptions(ctx, req, WithScopeToken("presigned"))
		},
		"Invoke": func(req apitypes.InvokeRequest) (apitypes.InvokeResult, error) { return c.Invoke(ctx, req) },
	} {
		out, err := invoke(apitypes.InvokeRequest{ToolID: "svc.write"})
		if err != nil {
			t.Fatalf("%s: a 202 challenge is not an error: %v", name, err)
		}
		challenge, pending := PendingApproval(out)
		if !pending || challenge.ApprovalID != "apv_1" || challenge.ExpiresIn != 1800 || out.Status != "approval_required" || out.Data != nil {
			t.Fatalf("%s: %+v pending=%v result=%+v", name, challenge, pending, out)
		}
	}
}

// replyWith makes the invocation server answer 202 with body.
type replyWith string

func (body replyWith) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.Header.Set("X-Test-Reply", "accepted:"+string(body))
	return http.DefaultTransport.RoundTrip(req)
}

// A 202 says the tool did not run. Every invocation method returns it only
// with an approval to wait for, in either of its two states; a 202 that names
// none is an error, never a completed call.
func TestInvokeRejectsAnAcceptedResponseWithoutAChallenge(t *testing.T) {
	base, _ := invocationServer(t)
	ctx := context.Background()
	methods := map[string]func(*Client) (apitypes.InvokeResult, error){
		"Invoke": func(c *Client) (apitypes.InvokeResult, error) {
			return c.Invoke(ctx, apitypes.InvokeRequest{ToolID: "svc.read"})
		},
		"InvokeScoped": func(c *Client) (apitypes.InvokeResult, error) {
			return c.InvokeScoped(ctx, apitypes.InvokeRequest{ToolID: "svc.read"}, &apitypes.SimScope{RepoKey: "repo-a"})
		},
		"InvokeWithOptions": func(c *Client) (apitypes.InvokeResult, error) {
			return c.InvokeWithOptions(ctx, apitypes.InvokeRequest{ToolID: "svc.read"}, WithAgent("gatewayctl"))
		},
		"InvokeWithOptions signed": func(c *Client) (apitypes.InvokeResult, error) {
			return c.InvokeWithOptions(ctx, apitypes.InvokeRequest{ToolID: "svc.read"}, WithScopeToken("presigned"))
		},
		"CLIExec": func(c *Client) (apitypes.InvokeResult, error) {
			return c.CLIExec(ctx, apitypes.CLIExecRequest{ServiceID: "gh", Argv: []string{"pr", "list"}}, nil)
		},
	}
	client := func(body string) *Client {
		return New(base.baseURL, WithHTTPClient(&http.Client{Transport: replyWith(body)}))
	}
	for name, invoke := range methods {
		for _, status := range []string{"approval_required", "approval_pending"} {
			out, err := invoke(client(`{"status":"` + status + `","tool_id":"svc.read","approval":{"approval_id":"apv_2","expires_in":60}}`))
			challenge, pending := PendingApproval(out)
			if err != nil || !pending || challenge.ApprovalID != "apv_2" || out.Status != status {
				t.Errorf("%s %s: %+v pending=%v err=%v", name, status, out, pending, err)
			}
		}
		for _, body := range []string{
			``,
			`  `,
			`null`,
			`{}`,
			`{"status":"approval_required","tool_id":"svc.read"}`,
			`{"status":"approval_required","approval":null}`,
			`{"status":"approval_required","approval":{}}`,
			`{"status":"approval_pending","approval":{"approval_id":"","expires_in":60}}`,
			`{"status":"approval_pending","approval":{"approval_id":"  ","expires_in":60}}`,
			`{"id":"i1","tool_id":"svc.read","protocol":"http","data":{"ok":true}}`,
		} {
			out, err := invoke(client(body))
			if !errors.Is(err, ErrMalformedApproval) {
				t.Errorf("%s: 202 %q returned %+v, err=%v", name, body, out, err)
			}
			if _, pending := PendingApproval(out); pending || out.Data != nil || out.ID != "" {
				t.Errorf("%s: 202 %q left a usable result: %+v", name, body, out)
			}
		}
		// A body that is not JSON stays a decoding error.
		if out, err := invoke(client(`approval pending`)); err == nil || errors.Is(err, ErrMalformedApproval) {
			t.Errorf("%s: 202 with a non-JSON body returned %+v, err=%v", name, out, err)
		}
		// 200 is unaffected.
		if out, err := invoke(base); err != nil || out.ID != "i1" {
			t.Errorf("%s: completed invocation: %+v err=%v", name, out, err)
		}
	}
}

func TestInvocationOptionsFailClosed(t *testing.T) {
	c, calls := invocationServer(t)
	ctx := context.Background()
	failing := errors.New("scope key unavailable")
	_, err := c.InvokeWithOptions(ctx, apitypes.InvokeRequest{ToolID: "svc.read"}, WithScopeSigner(func([]byte) (string, error) { return "", failing }))
	if !errors.Is(err, failing) || len(*calls) != 0 {
		t.Fatalf("a signing failure must stop the request: %v, calls=%+v", err, *calls)
	}
	// A request that carries a scope token is not redirected.
	var apiErr *APIError
	if _, err := c.ToolSchemaWithOptions(ctx, "elsewhere", "", WithScopeToken("presigned")); !errors.As(err, &apiErr) || apiErr.Status != http.StatusFound {
		t.Fatalf("scoped request followed a redirect: %v", err)
	}
	if len(*calls) != 1 || (*calls)[0].Path != "/api/tools/elsewhere/schema" {
		t.Fatalf("scope token left the first request: %+v", *calls)
	}
	// An empty token sends an unsigned request, as scope "off" does.
	if _, err := c.CatalogWithOptions(ctx, "", false, WithScopeToken("")); err != nil || (*calls)[1].Scope != "" || (*calls)[1].Query != "" {
		t.Fatalf("unsigned request: %v %+v", err, (*calls)[1])
	}
}
