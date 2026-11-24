package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/access"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/workspace"
)

func TestReferenceRESTAndMCP(t *testing.T) {
	t.Setenv("GATEWAY_EXECUTION_MODE", "docker")
	t.Setenv("OWNER_TOKEN", adminTestToken)
	t.Setenv("READER_TOKEN", readerTestToken)
	t.Setenv("OTHER_TOKEN", writerTestToken)
	data := t.TempDir()
	authFile := filepath.Join(data, "auth.json")
	principal := access.Principal{ID: "owner", Groups: []string{"developer"}, Servers: []string{"*"}, Admin: true}
	reader := access.Principal{ID: "reader", Groups: []string{"developer"}, Servers: []string{"*"}, References: []string{"*"}}
	other := access.Principal{ID: "other", Groups: []string{"developer"}, Servers: []string{"*"}}
	if err := writeJSON(authFile, map[string]any{"principals": []access.PrincipalConfig{
		{Principal: principal, TokenEnv: "OWNER_TOKEN"}, {Principal: reader, TokenEnv: "READER_TOKEN"}, {Principal: other, TokenEnv: "OTHER_TOKEN"},
	}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_AUTH_FILE", authFile)
	g, svcs, err := gateway.New(data, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	h := Handler(g, svcs)
	call := func(token, method, route, body, signedDir string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost"+route, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if signedDir != "" {
			argsHash, _, _, err := workspace.CanonicalArgsHashJSON([]byte(body), workspace.CurrentContextField())
			if err != nil {
				t.Fatal(err)
			}
			signed, err := workspace.SignToken(scopeKey(t, data), workspace.Claims{
				Agent: "gatewayctl", Cwd: signedDir, Op: "read_reference", ArgsHash: argsHash,
			})
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-Gateway-Scope", signed)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const read = "/api/references/read"
	bound := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "bound"), "", false)
	unbound := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "unbound"), "", false)
	info, err := workspace.Identify(t.Context(), bound)
	if err != nil {
		t.Fatal(err)
	}
	repo := decodeM1Response[apitypes.Repository](t, call(adminTestToken, "PUT", "/api/scopes/repositories",
		`{"name":"bound","git_common_dirs":["`+info.CommonDir+`"]}`, ""), 200)
	for _, pack := range []reference.Pack{
		{ID: "p", Name: "Pack", Enabled: true, Repos: []string{repo.ID}},
		{ID: "disabled", Name: "Disabled", Enabled: false, Repos: []string{"*"}},
		{ID: "global", Name: "Global", Enabled: true, Repos: []string{"*"}},
	} {
		if _, err := g.SaveReferencePack(pack); err != nil {
			t.Fatal(err)
		}
	}
	testBody := "# Body\n[related](other.md)\nthird\n"
	nfd, nfc := "topic/cafe\u0301.md", "topic/café.md"
	imported, err := g.ImportReferencePack("p", []reference.DocInput{
		{Path: "README.md", Content: "# README\n"}, {Path: "index.md", Content: "# Index\n"}, {Path: nfd, Content: testBody},
	})
	if err != nil || imported.Pack.DocCount != 3 {
		t.Fatalf("imported=%+v err=%v", imported, err)
	}
	repeated, err := g.ImportReferencePack("p", []reference.DocInput{
		{Path: nfc, Content: testBody}, {Path: "index.md", Content: "# Index\n"}, {Path: "README.md", Content: "# README\n"},
	})
	if err != nil || !repeated.Unchanged || repeated.Pack.Revision != imported.Pack.Revision {
		t.Fatalf("canonical import not idempotent: %+v %v", repeated, err)
	}
	const generic404 = "{\"error\":\"Reference not found\",\"code\":\"reference_not_found\"}\n"
	for _, enforce := range []bool{false, true} {
		if err := svcs.Scope.SetScopeMode(enforce); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ token, body, dir string }{
			{readerTestToken, `{"pack":"missing"}`, bound},
			{readerTestToken, `{"pack":"disabled"}`, bound},
			{writerTestToken, `{"pack":"p"}`, bound},
			{adminTestToken, `{"pack":"p"}`, bound},
			{readerTestToken, `{"pack":"p"}`, unbound},
			{readerTestToken, `{"pack":"p","path":"missing.md"}`, bound},
			{readerTestToken, `{"pack":"p","path":"../secret.md"}`, bound},
		} {
			rec := call(tc.token, "POST", read, tc.body, tc.dir)
			if rec.Code != 404 || rec.Body.String() != generic404 {
				t.Fatalf("enforce=%t body=%s => %d %s", enforce, tc.body, rec.Code, rec.Body)
			}
		}
		entry := decodeM1Response[apitypes.ReadReferenceResult](t, call(readerTestToken, "POST", read, `{"pack":"p"}`, bound), 200)
		if entry.Path != "index.md" || entry.Markdown != "# Index\n" {
			t.Fatalf("entry = %+v", entry)
		}
		for _, rel := range []string{nfd, nfc} {
			page := decodeM1Response[apitypes.ReadReferenceResult](t, call(readerTestToken, "POST", read, `{"pack":"p","path":"`+rel+`","offset":2,"limit":1}`, bound), 200)
			if page.Path != nfc || page.Markdown != "[related](other.md)\n" || page.NextOffset != 3 || page.Revision != imported.Pack.Revision {
				t.Fatalf("page = %+v", page)
			}
		}
		unsigned := call(readerTestToken, "POST", read, `{"pack":"p"}`, "")
		if enforce {
			if unsigned.Code != 403 || !strings.Contains(unsigned.Body.String(), "scope_required") {
				t.Fatalf("enforced unsigned read = %d %s", unsigned.Code, unsigned.Body)
			}
		} else if unsigned.Code != 404 || unsigned.Body.String() != generic404 {
			t.Fatalf("compat unsigned read = %d %s", unsigned.Code, unsigned.Body)
		}
	}
	if rec := call(readerTestToken, "GET", "/api/references", "", ""); rec.Code != 403 {
		t.Fatalf("reader reached control plane: %d %s", rec.Code, rec.Body)
	}
	if rec := call(readerTestToken, "POST", read, `{"pack":"p","sim_scope":{}}`, ""); rec.Code != 403 || !strings.Contains(rec.Body.String(), "scope_invalid") {
		t.Fatalf("non-admin simulation = %d %s", rec.Code, rec.Body)
	}
	if rec := call(adminTestToken, "POST", read, `{"pack":"p","sim_scope":{}}`, ""); rec.Code != 404 || rec.Body.String() != generic404 {
		t.Fatalf("admin simulation bypassed identity: %d %s", rec.Code, rec.Body)
	}

	host := httptest.NewServer(h)
	defer host.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "ref-test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   host.URL + "/mcp?agent=codex",
		HTTPClient: &http.Client{Transport: headerTransport{headers: map[string]string{"Authorization": "Bearer " + readerTestToken}, base: http.DefaultTransport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	args := signMCPArgs(t, data, "codex", bound, false, "read_reference", map[string]any{"pack": "p", "path": nfd, "limit": 2})
	out, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_reference", Arguments: args})
	if err != nil || out.IsError || len(out.Content) != 1 {
		t.Fatalf("MCP read = %+v %v", out, err)
	}
	text, ok := out.Content[0].(*mcp.TextContent)
	if !ok || !strings.HasSuffix(text.Text, "# Body\n[related](other.md)\n") || !strings.Contains(text.Text, "lines 1-2/3 · next_offset=3 -->") {
		t.Fatalf("MCP text = %+v", text)
	}
	structured, err := json.Marshal(out.StructuredContent)
	if err != nil || !strings.Contains(string(structured), `"next_offset":3`) || strings.Contains(string(structured), "markdown") {
		t.Fatalf("MCP structured = %s, %v", structured, err)
	}
	if err := toolCallErr(session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_reference", Arguments: map[string]any{"pack": "p"}})); err == nil || !strings.Contains(err.Error(), "scope_required") {
		t.Fatalf("unsigned MCP read: %v", err)
	}

	const audits = "/api/events/query?protocol=reference&limit=100"
	adminEvents := decodeM1Response[apitypes.EventPage](t, call(adminTestToken, "GET", audits, "", ""), 200)
	reasons := map[string]bool{}
	for _, event := range adminEvents.Items {
		reasons[event.RuleID] = true
		if event.Kind != "reference" || event.Protocol != "reference" || event.Action != "read" ||
			strings.Contains(string(event.Detail), "# Body") || strings.Contains(string(event.Detail), "markdown") {
			t.Fatalf("invalid reference audit: %+v", event)
		}
	}
	for _, reason := range []string{"scope:*", "scope:" + repo.ID, "identity", "pack_disabled", "not_found"} {
		if !reasons[reason] {
			t.Errorf("missing audit reason %q", reason)
		}
	}
	readerEvents := decodeM1Response[apitypes.EventPage](t, call(readerTestToken, "GET", audits, "", ""), 200)
	for _, event := range readerEvents.Items {
		if event.Actor != "reader" || (event.Decision == "deny" && event.RuleID != "") {
			t.Fatalf("reader received privileged audit evidence: %+v", event)
		}
	}
}
