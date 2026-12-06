// Command gateway-core serves a static catalog on /mcp. It reads one JSON
// configuration from stdin and authenticates a single configured principal.
// Multi-user hosts can mount mcpserver.Handler with their own IAM middleware.
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/mcpserver"
	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

type config struct {
	Principal policy.Principal       `json:"principal"`
	Catalog   registry.Registry      `json:"catalog"`
	Grants    []policy.BaselineGrant `json:"grants"`
	Rules     []policy.Rule          `json:"rules"`
	MaxTools  int                    `json:"max_tools"`
	// CredentialEnv maps each service's template names to explicitly allowed environment variables.
	CredentialEnv map[string]map[string]string `json:"credential_env"`
}

type principalKey struct{}

func handler(c config, token string, tracer *tooltrace.Recorder) (http.Handler, func(), error) {
	if strings.TrimSpace(token) == "" || c.Principal.Subject == "" {
		return nil, nil, errors.New("set GATEWAY_CORE_TOKEN and a principal subject")
	}
	if c.MaxTools == 0 {
		c.MaxTools = 6
	}
	if c.MaxTools < 0 {
		return nil, nil, errors.New("max_tools must be positive")
	}
	for _, s := range c.Catalog.Servers {
		if s.Kind != "http" && s.Kind != "mcp" || s.Transport == "stdio" {
			return nil, nil, fmt.Errorf("service %q requires a managed host", s.ID)
		}
		if err := registry.ValidateURL(s.Endpoint); err != nil {
			return nil, nil, err
		}
	}
	for _, t := range c.Catalog.Tools {
		if t.Adapter != "" {
			return nil, nil, fmt.Errorf("tool %q requires a managed adapter", t.ID)
		}
		if err := registry.ValidateMapping(t); err != nil {
			return nil, nil, err
		}
		if _, err := registry.CompileSchema(t.InputSchema); err != nil {
			return nil, nil, err
		}
	}
	prepared := catalog.NewSnapshot(c.Catalog)
	runtime, err := core.New(core.Options{
		ResolveIdentity: func(ctx context.Context) (core.Identity, error) {
			p, ok := ctx.Value(principalKey{}).(policy.Principal)
			if !ok {
				return core.Identity{}, fault.New(fault.Unauthorized, "Missing principal", nil)
			}
			return core.Identity{Principal: p}, nil
		},
		ReadSnapshot: func(ctx context.Context, _ core.Identity, _ string, use func(context.Context, core.Snapshot) error) error {
			return use(ctx, core.Snapshot{PreparedCatalog: prepared, Rules: c.Rules, Grants: c.Grants, Routing: routing.Options{Local: true}, MaxTools: c.MaxTools})
		},
		Credentials: func(_ context.Context, _ core.Identity, s registry.Server) (core.Credentials, error) {
			return core.Credentials{Lookup: func(k string) string { return os.Getenv(c.CredentialEnv[s.ID][k]) }}, nil
		},
		Audit: func(_ context.Context, e core.Event) {
			slog.Info("gateway request", "principal", e.Subject, "kind", e.Kind, "status", e.Status, "tool", e.Meta.Action, "rule", e.Meta.RuleID)
		},
		Tracer: tracer,
	})
	if err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpserver.Handler(runtime, mcpserver.Options{Implementation: mcp.Implementation{Name: "mcp-gateway-core", Version: "1"}}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(presented), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, c.Principal)))
	}), runtime.Close, nil
}

func run(ctx context.Context, addr string, in io.Reader) error {
	var c config
	d := json.NewDecoder(in)
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return fmt.Errorf("read gateway snapshot: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("expected one JSON configuration on stdin")
	}
	tracer := tooltrace.New()
	defer func() { _ = tracer.Close() }()
	h, closeRuntime, err := handler(c, os.Getenv("GATEWAY_CORE_TOKEN"), tracer)
	if err != nil {
		return err
	}
	defer closeRuntime()
	server := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func main() {
	addr := flag.String("listen", "127.0.0.1:8080", "HTTP listen address")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := run(ctx, *addr, os.Stdin); err != nil {
		slog.Error("gateway-core", "error", err)
		os.Exit(1)
	}
}
