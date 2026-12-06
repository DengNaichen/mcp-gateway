package clientplugin

import (
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

// GeminiAgent is the audit label for manual Gemini connections.
const GeminiAgent = workspace.GeminiAgent

// GeminiSetupCommand returns the command to paste into Gemini for Mac's Local MCP form.
func GeminiSetupCommand(endpoint string) string {
	target, err := url.Parse(endpoint)
	if err != nil || target.Host == "" {
		return ""
	}
	query := target.Query()
	query.Set("agent", GeminiAgent)
	target.RawQuery = query.Encode()

	// Gemini launches the bridge outside the terminal. Use the Node directory
	// detected on the desktop's enriched PATH, including version-manager installs.
	path := "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"
	npx := "npx"
	if detected, err := exec.LookPath("npx"); err == nil {
		npx = detected
		path = filepath.Dir(detected) + ":" + path
	}
	if node, err := exec.LookPath("node"); err == nil && filepath.Dir(node) != filepath.Dir(npx) {
		path = filepath.Dir(node) + ":" + path
	}
	return strings.Join([]string{
		"/usr/bin/env", workspace.ShellQuote("PATH=" + path), workspace.ShellQuote(npx),
		"--yes", "mcp-remote@0.17.2", workspace.ShellQuote(target.String()), "--transport", "http-only",
	}, " ")
}
