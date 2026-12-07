package gateway

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

type credentialBackend struct {
	data []byte
	fail bool
}

func (b *credentialBackend) Load() ([]byte, error) { return bytes.Clone(b.data), nil }
func (b *credentialBackend) Save(data []byte) error {
	if b.fail {
		return errors.New("keychain locked")
	}
	b.data = bytes.Clone(data)
	return nil
}

func TestCredentialsSurviveRestartAndRemainIsolated(t *testing.T) {
	t.Setenv("GATEWAY_MODEL_API_KEY", "")
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "")
	dir := t.TempDir()
	b := &credentialBackend{}
	open := func() *Gateway {
		g, _, err := NewWithOptions(dir, "http://127.0.0.1:8789", Options{CredentialBackend: b})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g := open()
	defaultID := g.model.ModelProfiles()[0].ID
	first, err := g.SaveModelProfile(model.ModelProfile{ID: defaultID, BaseURL: "https://model.example/v1", Model: "jev-a", MaxTools: 4, TimeoutSeconds: 30}, "model-secret-one", false)
	if err != nil {
		t.Fatal(err)
	}
	second, err := g.SaveModelProfile(model.ModelProfile{BaseURL: "https://model.example/v1", Model: "jev-b", MaxTools: 4, TimeoutSeconds: 30}, "model-secret-two", false)
	if err != nil {
		t.Fatal(err)
	}
	var seen string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer upstream.Close()
	for _, id := range []string{"one", "two"} {
		s := registry.Server{ID: id, Name: id, Kind: "http", Enabled: true, Endpoint: upstream.URL, Headers: map[string]string{"Authorization": "Bearer ${SHARED_TOKEN}"}}
		if err := g.SaveServer(s); err != nil {
			t.Fatal(err)
		}
		if err := g.SetServerCredentials(id, map[string]string{"SHARED_TOKEN": "upstream-secret-" + id}); err != nil {
			t.Fatal(err)
		}
		if err := g.registry.SaveTool(registry.Tool{ID: id + ".read", ServerID: id, Name: "read", Description: "read test", Enabled: true, ReadOnly: true, InputSchema: map[string]any{"type": "object"}, Method: "GET", Path: "/"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	g = open()
	defer func() { _ = g.Close() }()
	_, key := g.model.RuntimeConfig()
	if key != "model-secret-two" {
		t.Fatal("active model key not restored")
	}
	if _, err := g.ActivateModelProfile(first.ID); err != nil {
		t.Fatal(err)
	}
	_, key = g.model.RuntimeConfig()
	if key != "model-secret-one" {
		t.Fatal("profile keys mixed")
	}
	for _, id := range []string{"one", "two"} {
		if _, err := g.Runtime.Invoke(context.Background(), core.InvokeRequest{ToolID: id + ".read"}); err != nil {
			t.Fatal(err)
		}
		if seen != "Bearer upstream-secret-"+id {
			t.Fatal("server credential not applied or isolated")
		}
	}
	if err := g.SetServerCredentials("one", map[string]string{"UNREFERENCED": "bad"}); err == nil {
		t.Fatal("accepted unrelated secret")
	}
	b.fail = true
	if err := g.SetServerCredentials("one", map[string]string{"SHARED_TOKEN": "replacement"}); err == nil {
		t.Fatal("keychain failure hidden")
	}
	b.fail = false
	if g.lookupServerEnv("one", "SHARED_TOKEN") != "upstream-secret-one" {
		t.Fatal("failed update changed key")
	}
	t.Setenv("SHARED_TOKEN", "temporary-override")
	if g.lookupServerEnv("one", "SHARED_TOKEN") != "temporary-override" {
		t.Fatal("environment did not override")
	}
	t.Setenv("SHARED_TOKEN", "")
	if err := g.SetServerCredentials("one", map[string]string{"SHARED_TOKEN": ""}); err != nil {
		t.Fatal(err)
	}
	if err := g.DeleteServer("two"); err != nil {
		t.Fatal(err)
	}
	if err := g.DeleteModelProfile(second.ID); err != nil {
		t.Fatal(err)
	}
	cfg, _ := g.model.RuntimeConfig()
	if err := g.SaveSettings(cfg, "", true); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	g = open()
	_, key = g.model.RuntimeConfig()
	if key != "" {
		t.Fatal("cleared model key restored")
	}
	if g.lookupServerEnv("one", "SHARED_TOKEN") != "" || len(g.credentials.Prefix("server/two/")) != 0 || g.credentials.Get("model/"+second.ID) != "" {
		t.Fatal("deleted secret restored")
	}
	// Inspect actual SQLite files, including the WAL while the database is open.
	paths, err := filepath.Glob(filepath.Join(dir, "gateway.db*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"model-secret-one", "model-secret-two", "upstream-secret-one", "upstream-secret-two"} {
			if bytes.Contains(data, []byte(secret)) {
				t.Fatalf("secret leaked into %s", path)
			}
		}
	}
}

func TestModelEnvironmentOverrideIsNotPersisted(t *testing.T) {
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "")
	t.Setenv("GATEWAY_MODEL_API_KEY", "")
	dir := t.TempDir()
	backend := &credentialBackend{}
	open := func() *Gateway {
		g, _, err := NewWithOptions(dir, "http://127.0.0.1:0", Options{CredentialBackend: backend})
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	g := open()
	cfg, _ := g.model.RuntimeConfig()
	if err := g.SaveSettings(cfg, "saved-model-key", false); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_MODEL_API_KEY", "temporary-model-key")
	g = open()
	cfg, key := g.model.RuntimeConfig()
	if key != "temporary-model-key" {
		t.Fatal("model env did not override")
	}
	if err := g.SaveSettings(cfg, "", false); err != nil {
		t.Fatal(err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_MODEL_API_KEY", "")
	g = open()
	defer func() { _ = g.Close() }()
	_, key = g.model.RuntimeConfig()
	if key != "saved-model-key" {
		t.Fatal("temporary environment replaced saved key")
	}
}

func TestServerHeadersCannotExpandGatewayProcessSecrets(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	t.Setenv("GATEWAY_EXECUTION_MODE", "local")
	for _, variable := range []string{"GATEWAY_ADMIN_TOKEN", "GATEWAY_MODEL_API_KEY", "GATEWAY_TOKEN", "gAtEwAy_mixed"} {
		t.Setenv(variable, "private-gateway-process-value")
	}
	t.Setenv("M0_EXTERNAL_TOKEN", "external-override")
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_AUTH_FILE", "private-gateway-process-value")
	t.Cleanup(func() { _ = g.Close() })
	headers := make(chan http.Header, 2)
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers <- r.Header.Clone()
		respond(w, 200, map[string]bool{"ok": true})
	}))
	t.Cleanup(host.Close)
	server := registry.Server{
		ID: "fixture", Name: "Fixture", Kind: "http", Enabled: true, Endpoint: host.URL,
		Headers: map[string]string{
			"X-Admin": "${GATEWAY_ADMIN_TOKEN}", "X-Model": "${GATEWAY_MODEL_API_KEY}",
			"X-Auth": "${GATEWAY_AUTH_FILE}", "X-Token": "${GATEWAY_TOKEN}", "X-Mixed": "${gAtEwAy_mixed}",
		},
		Env: map[string]string{"ADMIN": "${GATEWAY_ADMIN_TOKEN}", "MODEL": "${GATEWAY_MODEL_API_KEY}"},
	}
	if err := g.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	tool := registry.Tool{
		ID: "fixture.read", ServerID: server.ID, Name: "read", Description: "Read", Enabled: true, ReadOnly: true,
		InputSchema: map[string]any{"type": "object"}, Method: "GET", Path: "/",
	}
	if err := g.registry.SaveTool(tool); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: tool.ID}); err == nil ||
		!strings.Contains(err.Error(), "Upstream credentials are not configured") ||
		strings.Contains(err.Error(), "private-gateway-process-value") {
		t.Fatalf("expected the invocation to reject unavailable credentials: %v", err)
	}
	select {
	case <-headers:
		t.Fatal("invocation sent a request with unavailable credentials")
	default:
	}
	status, err := g.ServerCredentials(server.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range status {
		if entry.Environment || entry.Configured {
			t.Errorf("%s reports a blocked process variable as usable", entry.Name)
		}
	}
	saved := map[string]string{}
	for _, entry := range status {
		saved[entry.Name] = "service-owned-value"
	}
	if err := g.SetServerCredentials(server.ID, saved); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Runtime.Invoke(t.Context(), core.InvokeRequest{ToolID: tool.ID}); err != nil {
		t.Fatal(err)
	}
	got := <-headers
	for header := range server.Headers {
		if got.Get(header) != "service-owned-value" {
			t.Errorf("%s did not use the explicit service credential", header)
		}
	}
	if g.lookupServerSecretOnly(server.ID, "M0_EXTERNAL_TOKEN") != "" ||
		g.lookupServerSecretOnly("another-service", "GATEWAY_ADMIN_TOKEN") != "" {
		t.Fatal("credential-only lookup consulted process environment or another service")
	}
	if g.lookupServerEnv(server.ID, "M0_EXTERNAL_TOKEN") != "external-override" {
		t.Fatal("ordinary process environment fallback failed")
	}

	t.Run("maintenance adapter", func(t *testing.T) {
		if _, err := exec.LookPath("node"); err != nil {
			t.Skip("Node.js is required for adapter tests")
		}
		dir := t.TempDir()
		draft := tool
		draft.Enabled = false
		draft.Adapter = "fixture.mjs"
		const script = `
import fs from 'node:fs';
const { headers, env } = JSON.parse(fs.readFileSync(0, 'utf8'));
console.log(JSON.stringify({isolated:
  Object.keys(headers).length === 5 && Object.keys(env).length === 2 &&
  Object.values({...headers, ...env}).every(value => value === 'acceptance-test')
}));
`
		if err := os.WriteFile(filepath.Join(dir, draft.Adapter), []byte(script), 0600); err != nil {
			t.Fatal(err)
		}
		report := g.maintenance.EvaluateAcceptance(t.Context(), maintenance.MaintenanceRun{
			ServerID: server.ID, Server: server, Before: []registry.Tool{draft}, Tools: []registry.Tool{draft},
			AcceptanceInput: &maintenance.AcceptanceSuite{Contracts: []maintenance.ContractCase{{
				Name: "synthetic credentials only", ToolID: draft.ID, Expected: []byte(`{"isolated":true}`),
			}}},
		}, dir)
		if !report.Passed {
			t.Fatalf("adapter acceptance did not receive only synthetic credentials: %+v", report)
		}
	})
}

// blockingBackend holds the next credential write open, with the credential
// write lock held, until the test releases it.
type blockingBackend struct {
	credentialBackend
	entered, release chan struct{}
}

func (b *blockingBackend) Save(data []byte) error {
	if b.entered != nil {
		entered, release := b.entered, b.release
		b.entered, b.release = nil, nil
		close(entered)
		<-release
	}
	return b.credentialBackend.Save(data)
}

// hold arms the backend and returns a channel closed once a write is parked
// and the function that lets it finish.
func (b *blockingBackend) hold() (<-chan struct{}, func()) {
	b.entered, b.release = make(chan struct{}), make(chan struct{})
	release := b.release
	return b.entered, func() { close(release) }
}

func newBlockingGateway(t *testing.T) (*Gateway, *blockingBackend) {
	t.Helper()
	t.Setenv("GATEWAY_AUTH_FILE", "")
	t.Setenv("GATEWAY_CREDENTIAL_STORE", "")
	b := &blockingBackend{}
	g, _, err := NewWithOptions(t.TempDir(), "http://127.0.0.1:8789", Options{CredentialBackend: b})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	return g, b
}

func registeredServer(t *testing.T, g *Gateway, id string) registry.Server {
	t.Helper()
	for _, s := range g.registry.Servers() {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("server %s is not registered", id)
	return registry.Server{}
}

// mustStayBlocked fails when done completes while another writer still holds
// the lock it has to wait for.
func mustStayBlocked(t *testing.T, done <-chan error, what string) {
	t.Helper()
	select {
	case err := <-done:
		t.Fatalf("%s did not wait for the writer in progress (err=%v)", what, err)
	case <-time.After(100 * time.Millisecond):
	}
}

// A partial update saves the definition it read merged with its changes. An
// OpenAPI import replaces that definition, so the two must not interleave: an
// import landing in between would be half overwritten by the stale merge.
func TestPatchServerSerializesWithOpenAPIImport(t *testing.T) {
	g, b := newBlockingGateway(t)
	old := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://old.example.com", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${TOKEN_A}", "X-Old": "${TOKEN_B}"}}
	if err := g.saveServerCredentials(old, map[string]string{"TOKEN_B": "secret-b"}); err != nil {
		t.Fatal(err)
	}
	imported := registry.Server{ID: "api", Name: "Imported", Endpoint: "https://new.example.com", Enabled: true,
		Headers: map[string]string{"X-New": "${TOKEN_N}"}}
	const spec = `{"openapi":"3.0.0","info":{"title":"t","version":"1"},"paths":{"/items":{"get":{"operationId":"listItems","summary":"List items","responses":{"200":{"description":"ok"}}}}}}`

	// Dropping X-Old prunes TOKEN_B, so the update parks in the credential
	// write after it read the definition and before it saves the merge.
	parked, release := b.hold()
	name, headers := "Renamed", map[string]string{"Authorization": "Bearer ${TOKEN_A}"}
	patched := make(chan error, 1)
	go func() {
		_, err := g.PatchServer("api", ServerPatch{Name: &name, Headers: &headers})
		patched <- err
	}()
	<-parked
	importDone := make(chan error, 1)
	go func() {
		_, err := g.ImportOpenAPI(context.Background(), imported, []byte(spec), "", nil)
		importDone <- err
	}()
	mustStayBlocked(t, importDone, "the OpenAPI import")
	release()
	if err := <-patched; err != nil {
		t.Fatal(err)
	}
	if err := <-importDone; err != nil {
		t.Fatal(err)
	}

	got := registeredServer(t, g, "api")
	if got.Name != "Imported" || got.Endpoint != imported.Endpoint || !maps.Equal(got.Headers, imported.Headers) {
		t.Fatalf("the partial update overwrote the import with the definition it read earlier: %+v", got)
	}
	if !slices.ContainsFunc(g.registry.Snapshot().Tools, func(tool registry.Tool) bool { return tool.ServerID == "api" }) {
		t.Fatal("the import registered no tools")
	}
}

// A credential saved for a reference that a concurrent update removes must not
// outlive the reference: bringing the reference back finds it unset.
func TestRemovedCredentialReferenceStaysUnsetWhenReAdded(t *testing.T) {
	both := map[string]string{"Authorization": "Bearer ${TOKEN_A}", "X-Tenant": "${TOKEN_B}"}
	onlyA := map[string]string{"Authorization": "Bearer ${TOKEN_A}"}
	setup := func(t *testing.T) (*Gateway, *blockingBackend) {
		g, b := newBlockingGateway(t)
		source := registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true, Headers: both}
		if err := g.saveServerCredentials(source, map[string]string{"TOKEN_A": "secret-a"}); err != nil {
			t.Fatal(err)
		}
		return g, b
	}
	patchHeaders := func(g *Gateway, headers map[string]string) error {
		_, err := g.PatchServer("api", ServerPatch{Headers: &headers})
		return err
	}
	// requireUnset re-adds the X-Tenant reference and reports what it finds.
	requireUnset := func(t *testing.T, g *Gateway) {
		t.Helper()
		if key := g.credentials.Get(credentialPrefix("api") + "TOKEN_B"); key != "" {
			t.Fatal("the credential of the removed reference is still stored")
		}
		if err := patchHeaders(g, both); err != nil {
			t.Fatal(err)
		}
		statuses, err := g.ServerCredentials("api")
		if err != nil {
			t.Fatal(err)
		}
		for _, status := range statuses {
			if status.Saved != (status.Name == "TOKEN_A") {
				t.Fatalf("after re-adding the reference: %+v", statuses)
			}
		}
		if len(statuses) != 2 {
			t.Fatalf("references after re-adding: %+v", statuses)
		}
	}

	t.Run("credential save arrives during the removal", func(t *testing.T) {
		g, b := setup(t)
		// Removing every header prunes TOKEN_A, which parks the update inside
		// the credential write lock after it listed the stored keys.
		parked, release := b.hold()
		patched := make(chan error, 1)
		go func() { patched <- patchHeaders(g, map[string]string{}) }()
		<-parked
		saved := make(chan error, 1)
		go func() { saved <- g.SetServerCredentials("api", map[string]string{"TOKEN_B": "secret-b"}) }()
		mustStayBlocked(t, saved, "the credential save")
		release()
		if err := <-patched; err != nil {
			t.Fatal(err)
		}
		if err := <-saved; err == nil {
			t.Fatal("a credential was saved for a reference the configuration no longer has")
		}
		if err := patchHeaders(g, onlyA); err != nil {
			t.Fatal(err)
		}
		if err := g.SetServerCredentials("api", map[string]string{"TOKEN_A": "secret-a"}); err != nil {
			t.Fatal(err)
		}
		requireUnset(t, g)
	})
	t.Run("removal arrives during the credential save", func(t *testing.T) {
		g, b := setup(t)
		parked, release := b.hold()
		saved := make(chan error, 1)
		go func() { saved <- g.SetServerCredentials("api", map[string]string{"TOKEN_B": "secret-b"}) }()
		<-parked
		patched := make(chan error, 1)
		go func() { patched <- patchHeaders(g, onlyA) }()
		mustStayBlocked(t, patched, "the reference removal")
		release()
		if err := <-saved; err != nil {
			t.Fatal(err)
		}
		if err := <-patched; err != nil {
			t.Fatal(err)
		}
		requireUnset(t, g)
	})
	t.Run("deleting the source", func(t *testing.T) {
		g, b := setup(t)
		parked, release := b.hold()
		saved := make(chan error, 1)
		go func() { saved <- g.SetServerCredentials("api", map[string]string{"TOKEN_B": "secret-b"}) }()
		<-parked
		deleted := make(chan error, 1)
		go func() { deleted <- g.DeleteServer("api") }()
		mustStayBlocked(t, deleted, "the delete")
		release()
		if err := errors.Join(<-saved, <-deleted); err != nil {
			t.Fatal(err)
		}
		if keys := g.credentials.Prefix(credentialPrefix("api")); len(keys) != 0 {
			t.Fatalf("deleting the source left credentials behind: %v", keys)
		}
		if err := g.SaveServer(registry.Server{ID: "api", Name: "API", Kind: "http", Endpoint: "https://api.example.com", Enabled: true, Headers: both}); err != nil {
			t.Fatal(err)
		}
		statuses, err := g.ServerCredentials("api")
		if err != nil || slices.ContainsFunc(statuses, func(s CredentialStatus) bool { return s.Saved }) {
			t.Fatalf("a re-created source inherited credentials: %+v err=%v", statuses, err)
		}
	})
}

func TestBuiltinGitHubReplacesStoredPATWithOAuth(t *testing.T) {
	g, _ := newBlockingGateway(t)
	legacy := registry.Server{ID: "github", Name: "GitHub", Kind: "mcp", Transport: "http", Endpoint: catalog.GitHubMCPEndpoint, Enabled: true,
		Headers: map[string]string{"authorization": "Bearer ${GITHUB_TOKEN}", "X-Other": "${OTHER}"}, Env: map[string]string{"GITHUB_TOKEN": "${GITHUB_TOKEN}"}}
	repo := store.Registry(g.db)
	old := g.registry.Snapshot()
	old.Servers = append(old.Servers, legacy)
	if err := repo.Save(old); err != nil {
		t.Fatal(err)
	}
	tokenKey := credentialPrefix("github") + "GITHUB_TOKEN"
	otherKey := credentialPrefix("github") + "OTHER"
	if err := g.credentials.Update(map[string]string{tokenKey: "old-token", otherKey: "keep"}, nil); err != nil {
		t.Fatal(err)
	}

	if err := g.loadRegistry(); err != nil {
		t.Fatal(err)
	}
	s := registeredServer(t, g, "github")
	if !s.OAuth || len(s.Headers) != 1 || s.Headers["X-Other"] != "${OTHER}" || len(s.Env) != 0 ||
		g.credentials.Get(tokenKey) != "" || g.credentials.Get(otherKey) != "keep" {
		t.Fatalf("unexpected GitHub definition after reopening: %+v", s)
	}

	// Editing the built-in definition can't reintroduce manual authentication.
	saved, err := g.SaveServerDefinition(legacy)
	if err != nil || !saved.Server.OAuth || len(saved.Server.Headers) != 1 {
		t.Fatalf("GitHub OAuth invariant failed on save: %+v, %v", saved.Server, err)
	}
}
