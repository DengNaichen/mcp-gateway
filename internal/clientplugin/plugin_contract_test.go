package clientplugin

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/clientconfig"
	"github.com/DengNaichen/mcp-gateway/internal/pluginapitest"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

// TestPluginContractRelease snapshots how this app reads a plugin release:
// the signed manifest format, the clients each release must carry, and how
// the reserved placeholders in released templates are rendered on install.
func TestPluginContractRelease(t *testing.T) {
	// One template line per placeholder form the renderer replaces.
	template := strings.Join([]string{
		"endpoint-json " + jsonString(t, clientconfig.ClientEndpoint(templateEndpoint, ClientClaude)),
		"hook-json " + jsonString(t, templateHook),
		"data-args-json " + jsonString(t, []string{"--data", templateData}),
		"base-url-shell " + workspace.ShellQuote(templateBaseURL),
		"hook-shell " + templateHook,
		"data-shell " + templateData,
		"installation-shell x --installation " + templateInstallation,
	}, "\n")
	var files []renderedFile
	for _, rel := range []string{"scripts/run-gateway-hook", "index.js", "extension.ts", "mcp.json", "README.md"} {
		files = append(files, renderedFile{RelPath: rel, Perm: 0o644, Data: []byte(template)})
	}
	release := &releaseManifest{Version: "1.0.0", Templates: map[string][]renderedFile{ClientClaude: files}}
	rendered := map[string][]string{}
	bundle, err := renderReleasedBundle(release, releaseRender{
		client: ClientClaude, endpoint: "http://127.0.0.1:8788/mcp", hook: "/opt/hook dir/gateway-hook",
		data: "/data dir", installation: "installation-1",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range bundle.RootFiles {
		rendered[f.RelPath] = strings.Split(string(f.Data), "\n")
	}

	pluginapitest.Check(t, "release", map[string]any{
		"tag_prefix":       releaseTagPrefix,
		"asset_base":       (&pluginUpdates{channel: "<channel>", platform: "<os>-<arch>"}).assetBase(),
		"signature_prefix": releaseSignaturePrefix,
		"signed_release":   pluginapitest.Shape(reflect.TypeFor[signedRelease]()),
		"manifest":         pluginapitest.Shape(reflect.TypeFor[releaseManifest]()),
		"file_perms":       []string{"0644", "0755"},
		"required_clients": clientconfig.ClientIDs(),
		"limits":           map[string]int{"manifest_bytes": maxReleaseFile, "hook_bytes": maxReleaseHook},
		"rendered":         rendered,
	})
}

func jsonString(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
