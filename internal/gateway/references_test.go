package gateway

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"gatewaylab/internal/access"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/reference"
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
										if err != nil || !out.GeneratedIndex || listErr != nil || !slices.EqualFunc(list.Packs, []reference.Pack{pack}, func(a, b reference.Pack) bool { return a.ID == b.ID }) {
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
