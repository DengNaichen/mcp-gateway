package gateway

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/contractmock"
)

func TestOAuthDiscoveryReleasesConfigurationLock(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	once := sync.OnceFunc(func() { close(entered) })
	peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		// A cancelled probe may send a separate MCP cancellation notification.
		// Only block the original probe.
		if r.Header.Get("Mcp-Method") == "notifications/cancelled" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		once()
		select {
		case <-release:
		case <-r.Context().Done():
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer peer.Close()
	g, _, err := NewWithOptions(t.TempDir(), "http://localhost", Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	defer close(release)
	server := registry.Server{ID: "pending", Name: "Pending", Kind: "mcp", OAuth: true, Endpoint: peer.URL}
	if err := g.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	start := make(chan error, 1)
	go func() { _, err := g.StartServerOAuth(ctx, server.ID); start <- err }()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("discovery did not reach the upstream")
	}
	writer := make(chan error, 1)
	go func() {
		other := server
		other.ID = "unrelated"
		writer <- g.SaveServer(other)
	}()
	select {
	case err := <-writer:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("unrelated configuration write blocked on discovery")
	}
	if !g.publicationConfigMu.TryRLock() {
		t.Fatal("configuration reader blocked on discovery")
	}
	g.publicationConfigMu.RUnlock()
	if err := g.DeleteServer(server.ID); err != nil {
		t.Fatal(err)
	}
	if err := <-start; err == nil || ctx.Err() != nil {
		t.Fatalf("delete during discovery: %v", err)
	}
}

func TestOAuthCancellationDuringLogin(t *testing.T) {
	for _, action := range []string{"logout", "delete", "change endpoint", "patch endpoint", "close", "logout after token save"} {
		t.Run(action, func(t *testing.T) {
			provider, _ := contractmock.OAuthMCP()
			defer provider.Close()
			blocked := make(chan struct{})
			entered := sync.OnceFunc(func() { close(blocked) })
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				block := r.URL.Path == "/token"
				if action == "logout after token save" {
					block = r.URL.Path == "/mcp" && r.Header.Get("Authorization") != "" && r.Header.Get("Mcp-Method") != "notifications/cancelled"
				}
				if block {
					_, _ = io.Copy(io.Discard, r.Body)
					entered()
					<-r.Context().Done()
					return
				}
				provider.Config.Handler.ServeHTTP(w, r)
			}))
			defer peer.Close()
			g, _, err := NewWithOptions(t.TempDir(), "http://localhost", Options{})
			if err != nil {
				t.Fatal(err)
			}
			if action != "close" {
				defer g.Close()
			}
			server := registry.Server{ID: "remote", Name: "Remote", Kind: "mcp", OAuth: true, Endpoint: peer.URL + "/mcp"}
			if err := g.SaveServer(server); err != nil {
				t.Fatal(err)
			}
			start, err := g.StartServerOAuth(t.Context(), server.ID)
			if err != nil {
				t.Fatal(err)
			}
			auth, err := url.Parse(start.AuthorizationURL)
			if err != nil {
				t.Fatal("invalid authorization URL")
			}
			complete := make(chan error, 1)
			go func() {
				complete <- g.CompleteServerOAuth(t.Context(), server.ID, start.SessionID, OAuthCompleteInput{Code: "auth-code-xyz", State: auth.Query().Get("state")})
			}()
			select {
			case <-blocked:
			case <-time.After(5 * time.Second):
				t.Fatal("login did not reach the expected request")
			}
			if action == "logout after token save" && !g.upstream.HasOAuthSession(server) {
				t.Fatal("MCP handshake began without a saved credential")
			}
			switch action {
			case "logout", "logout after token save":
				err = g.ClearServerOAuth(server.ID)
			case "delete":
				err = g.DeleteServer(server.ID)
			case "change endpoint":
				edited := server
				edited.Endpoint = provider.URL + "/mcp"
				err = g.SaveServer(edited)
			case "patch endpoint":
				endpoint := provider.URL + "/mcp"
				_, err = g.PatchServer(server.ID, ServerPatch{Endpoint: &endpoint})
			case "close":
				err = g.Close()
			}
			if err != nil {
				t.Fatal(err)
			}
			if action == "change endpoint" || action == "patch endpoint" {
				reader := auditReader{g, "seq:0", []string{peer.URL, start.SessionID, "auth-code-xyz"}}
				expectChange(t, reader.next(t), "oauth", server.ID, "delete", "login")
			}
			if err := <-complete; err == nil {
				t.Fatal("cancelled exchange succeeded")
			}
			if g.upstream.HasOAuthSession(server) {
				t.Fatal("cancelled exchange saved credentials")
			}
		})
	}
}
