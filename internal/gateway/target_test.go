package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

func ptr[T any](v T) *T { return &v }

// requireCredentials checks which credentials the server reports as saved.
func requireCredentials(t *testing.T, g *Gateway, id string, want map[string]string) {
	t.Helper()
	statuses, err := g.ServerCredentials(id)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range statuses {
		value, ok := want[s.Name]
		if s.Saved != ok || g.lookupServerSecretOnly(id, s.Name) != value {
			t.Fatalf("credential %s: saved=%v configured=%v, want saved=%v", s.Name, s.Saved, s.Configured, ok)
		}
		if !ok && s.Configured {
			t.Fatalf("credential %s still configured after it was cleared", s.Name)
		}
	}
}

func TestTargetChangeClearsSavedCredentials(t *testing.T) {
	t.Setenv("TOKEN", "")
	t.Setenv("OTHER", "")
	httpSource := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}", "X-Other": "${OTHER}"}}
	stdioSource := registry.Server{ID: "api", Name: "API", Kind: "mcp", Transport: "stdio", Command: "/bin/sh", Args: []string{"server.sh"}, Enabled: true,
		Env: map[string]string{"TOKEN": "${TOKEN}", "OTHER": "${OTHER}"}}
	remoteSource := registry.Server{ID: "api", Name: "API", Kind: "mcp", Transport: "http", Endpoint: "https://mcp.example.com/mcp", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}", "X-Other": "${OTHER}"}}
	for name, tc := range map[string]struct {
		source registry.Server
		patch  ServerPatch
	}{
		"http endpoint":      {httpSource, ServerPatch{Endpoint: ptr("https://elsewhere.example.com")}},
		"mcp endpoint":       {remoteSource, ServerPatch{Endpoint: ptr("https://elsewhere.example.com/mcp")}},
		"stdio command":      {stdioSource, ServerPatch{Command: ptr("/bin/cat")}},
		"stdio args":         {stdioSource, ServerPatch{Args: &[]string{"other.sh"}}},
		"stdio work_dir":     {stdioSource, ServerPatch{WorkDir: ptr("/tmp")}},
		"mcp transport":      {remoteSource, ServerPatch{Transport: ptr("stdio"), Command: ptr("/bin/sh"), Env: &map[string]string{"TOKEN": "${TOKEN}", "OTHER": "${OTHER}"}}},
		"stdio to remote":    {stdioSource, ServerPatch{Transport: ptr("http"), Endpoint: ptr("https://mcp.example.com/mcp"), Command: ptr(""), Args: &[]string{}, Headers: &map[string]string{"Authorization": "Bearer ${TOKEN}", "X-Other": "${OTHER}"}}},
		"http kind to mcp":   {httpSource, ServerPatch{Kind: ptr("mcp")}},
		"http transport":     {httpSource, ServerPatch{Transport: ptr("http")}},
		"mcp transport \"\"": {remoteSource, ServerPatch{Transport: ptr("")}},
	} {
		t.Run(name, func(t *testing.T) {
			g, _ := newBlockingGateway(t)
			if err := g.saveServerCredentials(tc.source, map[string]string{"TOKEN": "test-only-token", "OTHER": "test-only-other"}); err != nil {
				t.Fatal(err)
			}
			if err := g.credentials.Update(map[string]string{"oauth/api/session": `{"token":"test-only-oauth"}`, "oauth/other/session": "keep"}, nil); err != nil {
				t.Fatal(err)
			}
			saved, err := g.PatchServer("api", tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(saved.ClearedCredentials, []string{"OTHER", "TOKEN"}) || !saved.OAuthCleared {
				t.Fatalf("cleared=%v oauth=%v", saved.ClearedCredentials, saved.OAuthCleared)
			}
			requireCredentials(t, g, "api", nil)
			if keys := g.credentials.Prefix("oauth/api/"); len(keys) != 0 {
				t.Fatalf("OAuth session of the old target kept: %v", keys)
			}
			if g.credentials.Get("oauth/other/session") != "keep" {
				t.Fatal("another server's OAuth session was cleared")
			}
		})
	}
}

// Fields the transport does not use, and metadata, are not the target.
func TestNonTargetEditsKeepCredentials(t *testing.T) {
	t.Setenv("TOKEN", "")
	httpSource := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}
	stdioSource := registry.Server{ID: "api", Name: "API", Kind: "mcp", Transport: "stdio", Command: "/bin/sh", Enabled: true,
		Env: map[string]string{"TOKEN": "${TOKEN}"}}
	for name, tc := range map[string]struct {
		source registry.Server
		patch  ServerPatch
	}{
		"name":          {httpSource, ServerPatch{Name: ptr("Renamed")}},
		"description":   {httpSource, ServerPatch{Description: ptr("New description")}},
		"enabled":       {httpSource, ServerPatch{Enabled: ptr(false)}},
		"redact fields": {httpSource, ServerPatch{RedactFields: &[]string{"user.ssn"}}},
		"redact emails": {httpSource, ServerPatch{RedactEmails: ptr(true)}},
		"headers":       {httpSource, ServerPatch{Headers: &map[string]string{"X-Token": "${TOKEN}"}}},
		"stdio env":     {stdioSource, ServerPatch{Env: &map[string]string{"TOKEN": "${TOKEN}", "MODE": "${MODE}"}}},
		"stdio name":    {stdioSource, ServerPatch{Name: ptr("Renamed")}},
	} {
		t.Run(name, func(t *testing.T) {
			g, _ := newBlockingGateway(t)
			if err := g.saveServerCredentials(tc.source, map[string]string{"TOKEN": "test-only-token"}); err != nil {
				t.Fatal(err)
			}
			saved, err := g.PatchServer("api", tc.patch)
			if err != nil {
				t.Fatal(err)
			}
			if len(saved.ClearedCredentials) != 0 || saved.OAuthCleared {
				t.Fatalf("cleared=%v oauth=%v", saved.ClearedCredentials, saved.OAuthCleared)
			}
			requireCredentials(t, g, "api", map[string]string{"TOKEN": "test-only-token"})
		})
	}
}

func TestTargetChangeKeepsCredentialsSuppliedWithIt(t *testing.T) {
	t.Setenv("TOKEN", "")
	t.Setenv("OTHER", "")
	g, _ := newBlockingGateway(t)
	source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}", "X-Other": "${OTHER}"}}
	if err := g.saveServerCredentials(source, map[string]string{"TOKEN": "test-only-old", "OTHER": "test-only-other"}); err != nil {
		t.Fatal(err)
	}
	saved, err := g.PatchServer("api", ServerPatch{Endpoint: ptr("https://new.example.com"), Credentials: &map[string]string{"TOKEN": "test-only-new"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.ClearedCredentials, []string{"OTHER"}) {
		t.Fatalf("cleared=%v", saved.ClearedCredentials)
	}
	requireCredentials(t, g, "api", map[string]string{"TOKEN": "test-only-new"})

	// A supplied credential must belong to the patched definition.
	if _, err := g.PatchServer("api", ServerPatch{Endpoint: ptr("https://third.example.com"), Credentials: &map[string]string{"UNRELATED": "x"}}); err == nil {
		t.Fatal("accepted a credential the definition does not reference")
	}
	if got := registeredServer(t, g, "api"); got.Endpoint != "https://new.example.com" {
		t.Fatalf("rejected patch was committed: %s", got.Endpoint)
	}
}

// Clearing and the configuration commit are one atomic change.
func TestTargetChangeIsAtomic(t *testing.T) {
	t.Setenv("TOKEN", "")
	source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}
	t.Run("credential write fails", func(t *testing.T) {
		g, b := newBlockingGateway(t)
		if err := g.saveServerCredentials(source, map[string]string{"TOKEN": "test-only-token"}); err != nil {
			t.Fatal(err)
		}
		b.fail = true
		if _, err := g.PatchServer("api", ServerPatch{Endpoint: ptr("https://new.example.com")}); err == nil {
			t.Fatal("credential write failure hidden")
		}
		b.fail = false
		if got := registeredServer(t, g, "api"); got.Endpoint != source.Endpoint {
			t.Fatalf("configuration committed without clearing credentials: %s", got.Endpoint)
		}
		requireCredentials(t, g, "api", map[string]string{"TOKEN": "test-only-token"})
	})
	t.Run("configuration commit fails", func(t *testing.T) {
		g, b := newBlockingGateway(t)
		if err := g.saveServerCredentials(source, map[string]string{"TOKEN": "test-only-token"}); err != nil {
			t.Fatal(err)
		}
		// Registry validation rejects the endpoint after the credentials were
		// written: they must be restored in the backend too.
		if _, err := g.PatchServer("api", ServerPatch{Endpoint: ptr("ftp://new.example.com")}); err == nil {
			t.Fatal("invalid endpoint accepted")
		}
		requireCredentials(t, g, "api", map[string]string{"TOKEN": "test-only-token"})
		var persisted map[string]string
		if err := json.Unmarshal(b.data, &persisted); err != nil || persisted[credentialPrefix("api")+"TOKEN"] != "test-only-token" {
			t.Fatalf("backend not rolled back: err=%v", err)
		}
	})
}

// After the endpoint moves, the old secret is never sent to the new target.
func TestRetargetedHTTPSourceDoesNotSendOldCredential(t *testing.T) {
	t.Setenv("TOKEN", "")
	var mu sync.Mutex
	seen := map[string]string{}
	listen := func(name string) *httptest.Server {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			seen[name] = r.Header.Get("Authorization")
			mu.Unlock()
			_, _ = w.Write([]byte(`{"ok":true}`))
		}))
		t.Cleanup(srv.Close)
		return srv
	}
	oldTarget, newTarget := listen("old"), listen("new")
	g, _ := newBlockingGateway(t)
	source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: oldTarget.URL, Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}
	if err := g.saveServerCredentials(source, map[string]string{"TOKEN": "test-only-token"}); err != nil {
		t.Fatal(err)
	}
	if err := g.registry.SaveTool(registry.Tool{ID: "api.read", ServerID: "api", Name: "read", Description: "read test", Enabled: true, ReadOnly: true, InputSchema: map[string]any{"type": "object"}, Method: "GET", Path: "/"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Runtime.Invoke(context.Background(), core.InvokeRequest{ToolID: "api.read"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.PatchServer("api", ServerPatch{Endpoint: &newTarget.URL}); err != nil {
		t.Fatal(err)
	}
	_, _ = g.Runtime.Invoke(context.Background(), core.InvokeRequest{ToolID: "api.read"})
	mu.Lock()
	defer mu.Unlock()
	if seen["old"] != "Bearer test-only-token" {
		t.Fatalf("baseline call did not carry the credential: %q", seen["old"])
	}
	if strings.Contains(seen["new"], "test-only-token") {
		t.Fatal("the saved credential was sent to the new target")
	}
}

// Re-importing an OpenAPI document over an existing source goes through the
// same target check as every other save.
func TestOpenAPIReimportClearsCredentialsOnNewEndpoint(t *testing.T) {
	t.Setenv("TOKEN", "")
	const spec = `{"openapi":"3.0.0","info":{"title":"t","version":"1"},"paths":{"/items":{"get":{"operationId":"listItems","summary":"List items","responses":{"200":{"description":"ok"}}}}}}`
	g, b := newBlockingGateway(t)
	source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN}"}}
	if err := g.saveServerCredentials(source, map[string]string{"TOKEN": "test-only-token"}); err != nil {
		t.Fatal(err)
	}
	same, err := g.ImportOpenAPI(context.Background(), source, []byte(spec), "", nil)
	if err != nil || len(same.ClearedCredentials) != 0 {
		t.Fatalf("same endpoint: cleared=%v err=%v", same.ClearedCredentials, err)
	}
	requireCredentials(t, g, "api", map[string]string{"TOKEN": "test-only-token"})

	// A failed credential write leaves both the definition and its tools.
	moved := source
	moved.Endpoint = "https://elsewhere.example.com"
	b.fail = true
	if _, err := g.ImportOpenAPI(context.Background(), moved, []byte(spec), "", nil); err == nil {
		t.Fatal("credential write failure hidden")
	}
	b.fail = false
	if got := registeredServer(t, g, "api"); got.Endpoint != source.Endpoint {
		t.Fatalf("import committed without clearing credentials: %s", got.Endpoint)
	}

	result, err := g.ImportOpenAPI(context.Background(), moved, []byte(spec), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.ClearedCredentials, []string{"TOKEN"}) || result.Imported != 1 {
		t.Fatalf("cleared=%v imported=%d", result.ClearedCredentials, result.Imported)
	}
	requireCredentials(t, g, "api", nil)
	if got := registeredServer(t, g, "api"); got.Endpoint != moved.Endpoint {
		t.Fatalf("endpoint not imported: %s", got.Endpoint)
	}
}

// One target definition binds approvals and credentials alike.
func TestTargetFingerprintCoversOnlyTransportFields(t *testing.T) {
	httpSource := registry.Server{ID: "api", Kind: "http", Endpoint: "https://api.example.com"}
	stdio := registry.Server{ID: "api", Kind: "mcp", Transport: "stdio", Command: "/bin/sh", Args: []string{"a"}, WorkDir: "/tmp"}
	cli := registry.Server{ID: "gh", Kind: "cli", Command: "/usr/bin/gh", CommandSHA256: "AB"}
	same := func(a, b registry.Server) bool {
		return approval.TargetFingerprint(a, resolveCommand) == approval.TargetFingerprint(b, resolveCommand)
	}
	with := func(s registry.Server, edit func(*registry.Server)) registry.Server {
		s.Args = slices.Clone(s.Args)
		edit(&s)
		return s
	}
	for name, ok := range map[string]bool{
		"http ignores command":      same(httpSource, with(httpSource, func(s *registry.Server) { s.Command, s.Args, s.WorkDir = "/bin/sh", []string{"x"}, "/tmp" })),
		"http ignores headers":      same(httpSource, with(httpSource, func(s *registry.Server) { s.Headers = map[string]string{"A": "${B}"} })),
		"http transport as written": !same(httpSource, with(httpSource, func(s *registry.Server) { s.Transport = "http" })),
		"http endpoint":             !same(httpSource, with(httpSource, func(s *registry.Server) { s.Endpoint = "https://x.example.com" })),
		"stdio ignores endpoint":    same(stdio, with(stdio, func(s *registry.Server) { s.Endpoint = "https://x.example.com" })),
		"stdio ignores env":         same(stdio, with(stdio, func(s *registry.Server) { s.Env = map[string]string{"A": "${B}"} })),
		"stdio empty args":          same(with(stdio, func(s *registry.Server) { s.Args = nil }), with(stdio, func(s *registry.Server) { s.Args = []string{} })),
		"stdio command":             !same(stdio, with(stdio, func(s *registry.Server) { s.Command = "/bin/cat" })),
		"stdio args":                !same(stdio, with(stdio, func(s *registry.Server) { s.Args[0] = "b" })),
		"stdio work_dir":            !same(stdio, with(stdio, func(s *registry.Server) { s.WorkDir = "/" })),
		"cli pin case":              same(cli, with(cli, func(s *registry.Server) { s.CommandSHA256 = "ab" })),
		"cli pin":                   !same(cli, with(cli, func(s *registry.Server) { s.CommandSHA256 = "cd" })),
		"cli command":               !same(cli, with(cli, func(s *registry.Server) { s.Command = "/tmp/gh" })),
		"kind":                      !same(httpSource, with(httpSource, func(s *registry.Server) { s.Kind = "mcp" })),
		"relative command resolves": same(with(stdio, func(s *registry.Server) { s.Command = "sh"; s.WorkDir = "" }), with(stdio, func(s *registry.Server) { s.Command = resolveCommand("sh", ""); s.WorkDir = "" })),
	} {
		if !ok {
			t.Error(name)
		}
	}
}
