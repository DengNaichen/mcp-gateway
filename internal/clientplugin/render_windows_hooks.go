package clientplugin

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func renderWindowsHookJSON(config []byte, host, hook, data, url, installation string) ([]byte, error) {
	var doc map[string]any
	if err := json.Unmarshal(config, &doc); err != nil {
		return nil, fmt.Errorf("read %s Hook template: %w", host, err)
	}
	localArgs := []string{"--url", url}
	if data != "" {
		localArgs = append(localArgs, "--data", data)
	}
	if installation != "" {
		localArgs = append(localArgs, "--installation", installation)
	}
	replaceHookCommands(doc, host, hook, localArgs)
	return encodePrettyJSON(doc), nil
}

func replaceHookCommands(node any, host, hook string, localArgs []string) {
	switch v := node.(type) {
	case map[string]any:
		command, _ := v["command"].(string)
		if strings.HasPrefix(command, "sh \"") {
			_, suffix, ok := strings.Cut(command, "/scripts/run-gateway-hook\" ")
			args := strings.Fields(suffix)
			if ok && len(args) > 0 && args[0] == host {
				v["command"] = workspace.WindowsHookCommand(hook, host, append(args[1:], localArgs...)...)
				if host == ClientClaude {
					v["shell"] = "powershell"
				}
			}
		}
		for _, child := range v {
			replaceHookCommands(child, host, hook, localArgs)
		}
	case []any:
		for _, child := range v {
			replaceHookCommands(child, host, hook, localArgs)
		}
	}
}
