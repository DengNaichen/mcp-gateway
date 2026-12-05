package scope

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func TestMatrixLayoutPersistsOrdersAndHiddenColumns(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	newSvc := func() *Service {
		t.Helper()
		svc, err := New(Options{
			DB:       db.DB,
			Dir:      dir,
			BaseURL:  "http://127.0.0.1:8789",
			Key:      []byte("0123456789abcdef0123456789abcdef"),
			Snapshot: func() registry.Registry { return registry.Registry{} },
		})
		if err != nil {
			t.Fatal(err)
		}
		return svc
	}

	svc := newSvc()
	ctx := context.Background()
	alpha, err := svc.SaveRepository(ctx, SaveRepositoryRequest{Name: "alpha", RootPaths: []string{filepath.Join(dir, "alpha")}})
	if err != nil {
		t.Fatal(err)
	}
	beta, err := svc.SaveRepository(ctx, SaveRepositoryRequest{Name: "beta", RootPaths: []string{filepath.Join(dir, "beta")}})
	if err != nil {
		t.Fatal(err)
	}
	gamma, err := svc.SaveRepository(ctx, SaveRepositoryRequest{Name: "gamma", RootPaths: []string{filepath.Join(dir, "gamma")}})
	if err != nil {
		t.Fatal(err)
	}

	saved, err := svc.SetMatrixLayout(ScopeMatrixLayout{
		RepoOrder:        []string{gamma.ID, alpha.ID, gamma.ID, " "},
		ServiceOrder:     []string{"vercel", "github", "vercel"},
		HiddenServiceIDs: []string{"slack", "mongodb", "slack"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(saved.RepoOrder, []string{gamma.ID, alpha.ID}) {
		t.Fatalf("unexpected repo order: %+v", saved.RepoOrder)
	}
	if !slices.Equal(saved.ServiceOrder, []string{"vercel", "github"}) {
		t.Fatalf("unexpected service order: %+v", saved.ServiceOrder)
	}
	if !slices.Equal(saved.HiddenServiceIDs, []string{"slack", "mongodb"}) {
		t.Fatalf("unexpected hidden services: %+v", saved.HiddenServiceIDs)
	}

	// SetScopeMode must preserve the saved matrix layout.
	if err := svc.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}

	// Reload from SQLite and confirm repository order, layout, and enforce survive restart.
	reloaded := newSvc()
	ov := reloaded.ScopeOverview()
	if !ov.Enforce {
		t.Fatal("expected enforce=true after reload")
	}
	gotIDs := []string{ov.Repositories[0].ID, ov.Repositories[1].ID, ov.Repositories[2].ID}
	wantIDs := []string{gamma.ID, alpha.ID, beta.ID}
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("repositories order after reload = %v, want %v", gotIDs, wantIDs)
	}
	if !slices.Equal(ov.Matrix.ServiceOrder, []string{"vercel", "github"}) ||
		!slices.Equal(ov.Matrix.HiddenServiceIDs, []string{"slack", "mongodb"}) {
		t.Fatalf("matrix layout lost on reload: %+v", ov.Matrix)
	}

	// Deleting a repository prunes it from persisted repo_order.
	if err := reloaded.DeleteRepository(gamma.ID); err != nil {
		t.Fatal(err)
	}
	afterDelete := newSvc().ScopeOverview()
	if !slices.Equal(afterDelete.Matrix.RepoOrder, []string{alpha.ID}) {
		t.Fatalf("deleted repo remained in repo_order: %+v", afterDelete.Matrix.RepoOrder)
	}

	// Invalid IDs are rejected at the boundary.
	if _, err := reloaded.SetMatrixLayout(ScopeMatrixLayout{RepoOrder: []string{"*"}}); err == nil {
		t.Fatal("expected wildcard repo ID to be rejected")
	}
}
