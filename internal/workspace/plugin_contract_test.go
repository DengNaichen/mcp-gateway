package workspace

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestBundledPluginMatchers(t *testing.T) {
	const slug = "mcp-gateway"
	jsonMatcher := regexp.MustCompile(`"matcher"\s*:\s*"([^"]+)"`)
	scriptMatcher := regexp.MustCompile(`const TOOL_RE = /([^/]+)/;`)
	for _, tc := range []struct {
		file    string
		pattern *regexp.Regexp
		want    string
	}{
		{"mcp-gateway/hooks/hooks-claude.json", jsonMatcher, NativePreToolMatcher(slug)},
		{"mcp-gateway/hooks/hooks-codex.json", jsonMatcher, NativePreToolMatcher(slug)},
		{"mcp-gateway/hooks/hooks-cursor.json", jsonMatcher, CursorPreToolMatcher()},
		{"antigravity/hooks.json", jsonMatcher, AntigravityPreToolMatcher(slug)},
		{"opencode/index.js", scriptMatcher, PluginToolMatcher(slug)},
		{"pi/extensions/mcp-gateway.ts", scriptMatcher, PluginToolMatcher(slug)},
	} {
		t.Run(tc.file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "plugins", tc.file))
			if err != nil {
				t.Fatal(err)
			}
			matches := tc.pattern.FindAllStringSubmatch(string(data), -1)
			if len(matches) != 1 || matches[0][1] != tc.want {
				t.Fatalf("matcher = %q, want %q", matches, tc.want)
			}
		})
	}
}
