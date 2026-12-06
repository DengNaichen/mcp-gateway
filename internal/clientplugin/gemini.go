package clientplugin

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

// GeminiAgent is the audit label for manual Gemini connections.
const GeminiAgent = workspace.GeminiAgent

// GeminiSetupCommand returns the command to paste into Gemini for Mac's Local MCP form.
func GeminiSetupCommand(endpoint string) string {
	return geminiSetupCommand(endpoint, "", exec.LookPath)
}

func geminiSetupCommand(endpoint, homeDir string, lookPath func(string) (string, error)) string {
	target, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		return ""
	}
	if target.Path == "" || target.Path == "/" {
		target.Path = "/mcp"
	}
	query := target.Query()
	query.Set("agent", GeminiAgent)
	target.RawQuery = query.Encode()

	cliBin := resolveGeminiCLIBinary(homeDir, lookPath)
	return strings.Join([]string{
		workspace.ShellQuote(cliBin), "mcp-stdio", "-url", workspace.ShellQuote(target.String()),
	}, " ")
}

func resolveGeminiCLIBinary(homeDir string, lookPath func(string) (string, error)) string {
	cliName := buildinfo.Current().CLI
	if strings.TrimSpace(homeDir) == "" {
		if h, err := os.UserHomeDir(); err == nil {
			homeDir = h
		}
	}
	if homeDir != "" {
		bundled := workspace.BundledCLIPath(homeDir)
		if isExecutableBinary(bundled) {
			return bundled
		}
		linked := filepath.Join(homeDir, ".local", "bin", cliName)
		if isExecutableBinary(linked) {
			return linked
		}
	}
	if lookPath != nil {
		if detected, err := lookPath(cliName); err == nil && strings.TrimSpace(detected) != "" {
			return detected
		}
	}
	if homeDir != "" {
		return workspace.BundledCLIPath(homeDir)
	}
	return cliName
}

func isExecutableBinary(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode()&0o111 != 0
}
