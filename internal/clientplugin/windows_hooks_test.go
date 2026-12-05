package clientplugin

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func TestWindowsPluginHooks(t *testing.T) {
	info := buildinfo.Current()
	m := &Manager{version: "1.0.0", slug: info.Slug, cli: info.CLI, appName: info.Name, windowsHooks: true}
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	const platform = "windows-amd64"
	signed, err := buildRelease(m.version, platform, buildinfo.PluginAPIRange().Level, []byte("test hook"), key)
	if err != nil {
		t.Fatal(err)
	}
	release, err := parseRelease(signed, pub, info.Channel, platform)
	if err != nil {
		t.Fatal(err)
	}
	const endpoint = "http://127.0.0.1:8788/mcp"
	const hook = `C:\工具 & O’Brien\gateway-hook.exe`
	const data = `C:\Gateway data\dev`
	for _, tc := range []struct {
		host         string
		installation string
		render       func() (renderedBundle, error)
	}{
		{ClientClaude, "", func() (renderedBundle, error) { return m.renderClaudeMarketplace(endpoint, hook, data) }},
		{ClientCodex, "installation", func() (renderedBundle, error) { return m.renderCodexMarketplace(endpoint, hook, data, "installation") }},
		{ClientCursor, "", func() (renderedBundle, error) { return m.renderCursorPlugin(endpoint, hook, data) }},
		{ClientAntigravity, "", func() (renderedBundle, error) { return m.renderAntigravityPlugin(endpoint, hook, data) }},
	} {
		t.Run(tc.host, func(t *testing.T) {
			local, err := tc.render()
			if err != nil {
				t.Fatal(err)
			}
			released, err := renderReleasedBundle(release, releaseRender{tc.host, endpoint, hook, data, tc.installation})
			if err != nil {
				t.Fatal(err)
			}
			for i, file := range local.RootFiles {
				if filepath.Base(file.RelPath) != "hooks.json" {
					continue
				}
				if !bytes.Equal(file.Data, released.RootFiles[i].Data) {
					t.Errorf("released and bundled hooks differ for %s", tc.host)
				}
				if !bytes.Contains(file.Data, []byte("powershell.exe -NoLogo")) || bytes.Contains(file.Data, []byte("run-gateway-hook")) || !json.Valid(file.Data) {
					t.Errorf("invalid Windows hook JSON: %s", file.Data)
				}
				if (tc.host == ClientClaude) != strings.Contains(string(file.Data), `"shell": "powershell"`) {
					t.Errorf("incorrect shell selection for %s", tc.host)
				}
				return
			}
			t.Fatal("missing hook config")
		})
	}
	u := &pluginUpdates{channel: info.Channel, platform: platform}
	if got := u.hookAssetName(); !strings.HasSuffix(got, "-windows-amd64-hook.exe") {
		t.Fatal(got)
	}
}
