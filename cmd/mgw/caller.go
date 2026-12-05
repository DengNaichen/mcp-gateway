package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gatewaylab/internal/workspace"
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
	if env["CLAUDECODE"] != "" || hasNonEmptyEnvPrefix(env, "CLAUDE_CODE_") {
		return callerIdentity{Agent: "claude"}
	}
	if hasNonEmptyEnvPrefix(env, "CODEX_") {
		return callerIdentity{Agent: "codex"}
	}
	if hasNonEmptyEnvPrefix(env, "CURSOR_") {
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

func hasNonEmptyEnvPrefix(env map[string]string, prefix string) bool {
	for k, v := range env {
		if strings.HasPrefix(k, prefix) && v != "" {
			return true
		}
	}
	return false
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
