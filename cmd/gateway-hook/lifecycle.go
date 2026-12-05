package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

const lifecycleTimeout = 1200 * time.Millisecond

func lifecycleMode(host, event string) string {
	switch host {
	case "claude", "codex":
		switch event {
		case "SessionStart":
			return "session_start"
		case "UserPromptSubmit":
			return "prompt"
		}
	case "antigravity":
		switch event {
		case "SessionStart":
			return "session_start"
		case "PreInvocation":
			return "prompt"
		}
	case "cursor":
		if event == "sessionStart" {
			return "session_start"
		}
	}
	return ""
}

func emitEventNoop(host, event string, w io.Writer) error {
	if host == "antigravity" && lifecycleMode(host, event) != "" {
		_, err := io.WriteString(w, "{}\n")
		return err
	}
	return emitHostNoop(host, w)
}

type contextRequest struct {
	agent, cwd, sid, installation, dataDir, url, mode string
}

type serviceContext struct {
	OK           bool   `json:"ok"`
	ETag         string `json:"etag"`
	Text         string `json:"text"`
	Changed      bool   `json:"changed"`
	RepoName     string `json:"repo_name"`
	ServiceCount int    `json:"service_count"`
}

func runContext(args []string, w io.Writer) {
	var req contextRequest
	fs := flag.NewFlagSet("gateway-hook context", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&req.agent, "agent", "", "Agent id")
	fs.StringVar(&req.cwd, "cwd", "", "Workspace directory")
	fs.StringVar(&req.sid, "sid", "", "Session identifier")
	fs.StringVar(&req.dataDir, "data", "", "Gateway data directory")
	fs.StringVar(&req.url, "url", "", "Gateway base URL")
	fs.StringVar(&req.mode, "event", "snapshot", "snapshot, session_start or prompt")
	var result serviceContext
	if fs.Parse(args) == nil && fs.NArg() == 0 {
		result = loadServiceContext(context.Background(), req)
	}
	if !result.OK {
		_, _ = io.WriteString(w, "{\"ok\":false,\"changed\":false,\"service_count\":0}\n")
		return
	}
	_ = writeCompactJSONLine(w, result)
}

func handleLifecycle(ctx context.Context, opts hostHookOptions, event map[string]any, name, mode string) error {
	ctx, cancel := context.WithTimeout(ctx, lifecycleTimeout)
	defer cancel()
	cwd, ambiguous, sid := hostWorkspace(ctx, opts.Platform, event)
	if ambiguous {
		return emitEventNoop(opts.Platform, name, opts.Stdout)
	}
	result := loadServiceContext(ctx, contextRequest{
		agent: opts.Platform, cwd: cwd, sid: sid, installation: opts.InstallationID,
		dataDir: opts.ExplicitDataDir, url: opts.URL, mode: mode,
	})
	if result.Text == "" {
		return emitEventNoop(opts.Platform, name, opts.Stdout)
	}
	switch opts.Platform {
	case "antigravity":
		return writeCompactJSONLine(opts.Stdout, map[string]any{"injectSteps": []any{
			map[string]any{"systemMessage": map[string]string{"systemMessage": result.Text}},
		}})
	case "cursor":
		return writeCompactJSONLine(opts.Stdout, map[string]string{"additional_context": result.Text})
	default:
		return writeCompactJSONLine(opts.Stdout, map[string]any{"hookSpecificOutput": map[string]string{
			"hookEventName": name, "additionalContext": result.Text,
		}})
	}
}

func lifecycleBaseURL(explicit string) string {
	for _, raw := range []string{explicit,
		os.Getenv(buildinfo.EnvironmentKey("GATEWAY_URL")), os.Getenv(buildinfo.EnvironmentKey("GATEWAY_MCP_URL")),
		os.Getenv("GATEWAY_URL"), os.Getenv("GATEWAY_MCP_URL"),
	} {
		raw = strings.TrimSpace(raw)
		if raw == "" || isPlaceholderURL(raw) {
			continue
		}
		return clientconfig.GatewayBaseURL(raw)
	}
	return "http://" + buildinfo.DefaultAddr()
}

// isPlaceholderURL ignores RFC 2606 .invalid hosts (such as an unexpanded
// plugin release template rendered by an older app binary) so the hook falls
// back to the compiled channel's default gateway address.
func isPlaceholderURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	return host == "invalid" || strings.HasSuffix(host, ".invalid")
}

func loadServiceContext(ctx context.Context, req contextRequest) serviceContext {
	req.sid = strings.TrimSpace(req.sid)
	if !filepath.IsAbs(req.cwd) || !workspace.IsKnownAgent(req.agent) {
		return serviceContext{}
	}
	switch req.mode {
	case "prompt":
		if req.sid == "" {
			return serviceContext{}
		}
	case "session_start", "snapshot":
	default:
		return serviceContext{}
	}

	key, err := workspace.LoadScopeKey(req.dataDir)
	if err != nil {
		return serviceContext{}
	}
	hash, err := argbind.CanonicalArgsHash(nil, workspace.CurrentContextField())
	if err != nil {
		return serviceContext{}
	}
	token, err := workspace.SignToken(key, workspace.Claims{
		Agent: req.agent, Cwd: req.cwd, SID: sanitizeSID(req.sid), InstallationID: req.installation,
		Op: "catalog_services", ArgsHash: hash,
	})
	if err != nil {
		return serviceContext{}
	}
	client := apiclient.New(lifecycleBaseURL(req.url), apiclient.WithTimeout(lifecycleTimeout))
	catalog, err := client.CatalogServicesWithScope(ctx, req.agent, token, false)
	if err != nil || catalog.ETag == "" || catalog.Services == nil {
		return serviceContext{}
	}

	next := cacheEntry{ETag: catalog.ETag, NonEmpty: len(catalog.Services) > 0}
	var previous cacheEntry
	if req.mode != "snapshot" && req.sid != "" {
		var cached bool
		previous, cached = recordSessionCatalog(buildinfo.Current(), req.agent, req.sid, next)
		if req.mode == "prompt" && !cached {
			return serviceContext{OK: true, ETag: catalog.ETag, RepoName: catalog.RepoName, ServiceCount: len(catalog.Services)}
		}
	}
	update := req.mode == "prompt" && previous.ETag != ""
	if update && previous.ETag == next.ETag {
		return serviceContext{OK: true, ETag: catalog.ETag, RepoName: catalog.RepoName, ServiceCount: len(catalog.Services)}
	}
	if !next.NonEmpty && !previous.NonEmpty {
		return serviceContext{OK: true, ETag: catalog.ETag, RepoName: catalog.RepoName, ServiceCount: len(catalog.Services)}
	}
	return serviceContext{OK: true, ETag: catalog.ETag, Text: formatCatalog(catalog, update), Changed: true,
		RepoName: catalog.RepoName, ServiceCount: len(catalog.Services)}
}

func formatCatalog(catalog apitypes.ServiceCatalog, update bool) string {
	label := strings.Join(strings.Fields(catalog.RepoName), " ")
	switch {
	case label == "":
		label = "default scope"
	case catalog.ScopeStatus == "unconfigured" || catalog.RepoKey == "*":
		label += " (default policy)"
	}
	if len(catalog.Services) == 0 {
		return fmt.Sprintf("No MCP Gateway services are currently authorized for this repository (%s).", label)
	}
	var out strings.Builder
	if update {
		fmt.Fprintf(&out, "MCP Gateway services for this repository (%s) have been updated:\n", label)
	} else {
		fmt.Fprintf(&out, "Available MCP Gateway services for this repository (%s):\n", label)
	}
	for _, svc := range catalog.Services {
		fmt.Fprintf(&out, "- %s (%s): %s\n", svc.ID, svc.AccessMode, serviceDescription(svc))
	}
	if update {
		out.WriteString("Use `discover_tools` with `services: [\"<id>\"]` and concise English keywords in `intent` for matching services.")
	} else {
		out.WriteString("When a task matches specific services above, call `discover_tools` with `services: [\"<id>\"]` and concise English keywords in `intent`.")
	}
	return out.String()
}

func serviceDescription(svc apitypes.ServiceSummary) string {
	for _, candidate := range []string{svc.Description, svc.Name, svc.ID} {
		s := strings.Join(strings.Fields(candidate), " ")
		if s == "" {
			continue
		}
		runes := []rune(s)
		if len(runes) > 160 {
			return string(runes[:157]) + "..."
		}
		return s
	}
	return ""
}
