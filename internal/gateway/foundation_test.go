package gateway

import (
	"errors"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func TestRegistryOperationsDoNotAcquirePublicationConfigMutex(t *testing.T) {
	g, _, err := New(t.TempDir(), "http://127.0.0.1:8789")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	g.publicationConfigMu.Lock()
	done := make(chan error, 1)
	go func() {
		_ = g.registry.Snapshot()
		done <- g.registry.SaveServer(registry.Server{ID: "independent", Name: "Independent", Kind: "http", Endpoint: "https://example.com"})
	}()
	select {
	case err := <-done:
		g.publicationConfigMu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		g.publicationConfigMu.Unlock()
		<-done
		t.Fatal("registry acquired the publication/config mutex")
	}
}

func TestInitializationFailureReleasesDataDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GATEWAY_MODEL_BASE_URL", "invalid")
	if g, _, err := New(dir, "http://127.0.0.1:8789"); err == nil {
		_ = g.Close()
		t.Fatal("expected model settings failure")
	}
	t.Setenv("GATEWAY_MODEL_BASE_URL", "")
	g, _, err := New(dir, "http://127.0.0.1:8789")
	if err != nil {
		t.Fatalf("initialization leaked lock: %v", err)
	}
	if other, _, err := New(dir, "http://127.0.0.1:8790"); !errors.Is(err, store.ErrLocked) {
		if other != nil {
			_ = other.Close()
		}
		t.Fatalf("expected locked gateway: %v", err)
	}
	if err := g.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, _, err := New(dir, "http://127.0.0.1:8790")
	if err != nil {
		t.Fatalf("close leaked lock: %v", err)
	}
	_ = reopened.Close()
}
