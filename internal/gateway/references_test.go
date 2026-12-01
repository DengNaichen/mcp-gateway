package gateway

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"gatewaylab/internal/access"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
	"gatewaylab/internal/store"
)

func TestReferencePermissionMatrix(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()

	for _, mode := range []struct {
		name              string
		mode              scope.EvalMode
		repo              string
		enforce, resolved bool
	}{
		{"bypass", scope.ModeBypass, "", false, true},
		{"compat unsigned", scope.ModeCompatUnscoped, "", false, true},
		{"compat bound", scope.ModeCompatUnscoped, "R", false, true},
		{"compat unbound", scope.ModeCompatUnscoped, "", false, true},
		{"enforced bound", scope.ModeEnforced, "R", true, true},
		{"enforced unbound", scope.ModeEnforced, "", true, true},
		{"enforced missing", scope.ModeEnforced, "", true, false},
	} {
		t.Run(mode.name, func(t *testing.T) {
			if err := g.scope.SetScopeMode(mode.enforce); err != nil {
				t.Fatal(err)
			}
			for _, shared := range []bool{false, true} {
				g.access = nil
				if shared {
					g.access = &access.Policy{}
				}
				for _, refs := range [][]string{nil, {"*"}, {"p"}, {"q"}} {
					for _, admin := range []bool{false, true} {
						ctx := access.WithPrincipal(t.Context(), access.Principal{ID: "caller", Admin: admin, References: refs})
						if mode.resolved {
							ctx = scope.WithRequestScope(ctx, scope.ResolvedRequestScope{Mode: mode.mode, Event: scope.EventScope{RepoID: mode.repo, Status: mode.name}})
						}
						for _, repo := range []string{"*", "R", "S"} {
							for _, enabled := range []bool{false, true} {
								name := fmt.Sprintf("shared=%t/refs=%v/admin=%t/repo=%s/enabled=%t", shared, refs, admin, repo, enabled)
								t.Run(name, func(t *testing.T) {
									pack := reference.Pack{ID: "p", Name: "Pack", Enabled: enabled, Repos: []string{repo}}
									if err := store.ReferencePacks[reference.Pack](g.db).Put(pack.ID, pack); err != nil {
										t.Fatal(err)
									}
									want := enabled && (!shared || slices.Contains(refs, "*") || slices.Contains(refs, "p")) && (mode.mode == scope.ModeBypass || repo == "*" || repo == mode.repo)
									// Read and list must enforce the same predicate for each cell.
									out, err := g.ReadReference(ctx, ReadReferenceRequest{Pack: pack.ID})
									list, listErr := g.ReadReference(ctx, ReadReferenceRequest{})
									switch {
									case !mode.resolved:
										var direct, listScope *scope.Error
										if !errors.As(err, &direct) || !errors.As(listErr, &listScope) ||
											!errors.Is(direct, scope.ErrForbidden) || direct.Code != "scope_required" || listScope.Code != direct.Code {
											t.Fatalf("missing scope: read=%v list=%v", err, listErr)
										}
									case want:
										if err != nil || !out.GeneratedIndex || listErr != nil || !slices.Equal(list.Packs, []reference.PackSummary{pack.Summary()}) {
											t.Fatalf("visible read=%+v %v list=%+v %v", out, err, list, listErr)
										}
									default:
										var missing *fault.Error
										if !errors.As(err, &missing) || missing.Kind != fault.NotFound || missing.Code != "reference_not_found" || listErr != nil || len(list.Packs) != 0 {
											t.Fatalf("hidden read=%+v %v list=%+v %v", out, err, list, listErr)
										}
									}
								})
							}
						}
					}
				}
			}
		})
	}
}

func TestReferenceImportUsesCredentialSources(t *testing.T) {
	t.Setenv("GATEWAY_AUTH_FILE", "")
	const (
		envKey     = "REF_STAGE3_SERVICE_CREDENTIAL"
		envValue   = "fixture-environment-credential"
		savedValue = "fixture-saved-service-credential"
		modelKey   = "fixture-model-credential"
		oauthValue = "fixture-oauth-refresh-credential"
	)
	t.Setenv(envKey, envValue)
	t.Setenv("GATEWAY_MODEL_API_KEY", modelKey)
	g, _, err := New(t.TempDir(), "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	server := registry.Server{
		ID: "reference-test", Kind: "mcp", Endpoint: "https://upstream.example/mcp", OAuth: true,
		Headers: map[string]string{"Accept": "application/json", "Authorization": "Bearer ${" + envKey + "}", "X-Home": "${HOME}"},
	}
	// Include a persisted literal header, allowed in catalogs loaded from disk.
	if err := g.registry.Update(func(snapshot registry.Registry) (registry.Registry, error) {
		snapshot.Servers = append(snapshot.Servers, server)
		return snapshot, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.SetServerCredentials(server.ID, map[string]string{envKey: savedValue}); err != nil {
		t.Fatal(err)
	}
	oauthKey := fmt.Sprintf("oauth/%s/%x", server.ID, sha256.Sum256([]byte(server.Endpoint)))
	g.credentials.Set(oauthKey, `{"token":{"refresh_token":"`+oauthValue+`"}}`)
	if !slices.Contains(g.knownSecrets(), "application/json") {
		t.Fatal("literal headers were removed from the broader audit redaction set")
	}

	pack, err := g.ImportReferencePackWithMetadata(reference.Pack{ID: "docs", Name: "Docs", Enabled: true, Repos: []string{"*"}},
		[]reference.DocInput{{Path: "index.md", Content: "# Example\nAccept: application/json\nLocal home: " + os.Getenv("HOME")}})
	if err != nil || pack.Pack.DocCount != 1 {
		t.Fatalf("ordinary content rejected: %+v %v", pack, err)
	}
	for _, secret := range []string{savedValue, envValue, modelKey, oauthValue} {
		_, err := g.ImportReferencePack("docs", []reference.DocInput{{Path: "index.md", Content: "# Example\n" + secret}})
		var app *fault.Error
		if !errors.As(err, &app) || app.Kind != fault.Invalid ||
			!strings.Contains(app.Error(), "index.md:2: secret detected (known_secret)") || strings.Contains(app.Error(), secret) {
			t.Fatalf("unexpected credential detection error: %v", err)
		}
	}
	packs, err := g.ReferencePacks()
	if err != nil || len(packs) != 1 || packs[0].Revision != pack.Pack.Revision {
		t.Fatalf("rejected import changed snapshot state: %+v %v", packs, err)
	}
}
