package main

import (
	"cmp"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

const defaultCallerAgent = "gatewayctl"

type callerIdentity struct {
	Agent string
	SID   string
}

func resolveCallerIdentity(explicitAgent string) callerIdentity {
	return resolveCallerIdentityWith(explicitAgent, os.Environ(), currentParentProcessName)
}

func resolveCallerIdentityWith(explicitAgent string, environ []string, parentProcess func() string) callerIdentity {
	detected := detectCallerIdentity(environ, parentProcess)
	if trimmed := strings.TrimSpace(explicitAgent); trimmed != "" {
		sid := ""
		if trimmed == detected.Agent {
			sid = detected.SID
		}
		return callerIdentity{Agent: trimmed, SID: sid}
	}
	return detected
}

func detectCallerIdentity(environ []string, parentProcess func() string) callerIdentity {
	env := parseEnviron(environ)

	if env["ANTIGRAVITY_AGENT"] != "" {
		return callerIdentity{
			Agent: "antigravity",
			SID:   sanitizeCallerID(env["ANTIGRAVITY_CONVERSATION_ID"]),
		}
	}
	if env["CLAUDECODE"] != "" || env["CLAUDE_CODE_ENTRYPOINT"] != "" {
		return callerIdentity{Agent: "claude"}
	}
	if sid := cmp.Or(env["CODEX_SESSION_ID"], env["CODEX_THREAD_ID"]); sid != "" {
		return callerIdentity{Agent: "codex", SID: sanitizeCallerID(sid)}
	}
	if env["CURSOR_AGENT"] != "" {
		return callerIdentity{Agent: "cursor"}
	}

	if parentProcess != nil && matchesParentProcess(parentProcess(), "agy") {
		return callerIdentity{
			Agent: "antigravity",
			SID:   sanitizeCallerID(env["ANTIGRAVITY_CONVERSATION_ID"]),
		}
	}

	return callerIdentity{Agent: defaultCallerAgent}
}

func parseEnviron(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		k, v, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		env[k] = strings.TrimSpace(v)
	}
	return env
}

func matchesParentProcess(raw, want string) bool {
	name := strings.TrimSpace(raw)
	if name == "" {
		return false
	}
	base := strings.ToLower(filepath.Base(name))
	base = strings.TrimPrefix(base, "-")
	base = strings.TrimSuffix(base, ".exe")
	return base == want
}

func sanitizeCallerID(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > workspace.MaxHostIDLength {
		return s[:workspace.MaxHostIDLength]
	}
	return s
}

func currentParentProcessName() string {
	if runtime.GOOS == "windows" {
		return ""
	}
	ppid := os.Getppid()
	if ppid <= 1 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "comm=", "-p", strconv.Itoa(ppid)).Output() //nolint:gosec // G204: fixed ps binary with numeric parent PID
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
