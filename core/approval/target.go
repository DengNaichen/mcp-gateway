package approval

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

// upstreamTarget is where a server's calls, and the credentials they carry,
// go: the remote endpoint, or the local process a stdio or CLI source starts.
// Changing it voids approvals bound to the server and clears its saved
// credentials and OAuth session; see TargetFingerprint.
type upstreamTarget struct {
	Kind          string   `json:"kind"`
	Transport     string   `json:"transport,omitempty"`
	Endpoint      string   `json:"endpoint,omitempty"`
	Command       string   `json:"command,omitempty"`
	CommandSHA256 string   `json:"command_sha256,omitempty"`
	Args          []string `json:"args,omitempty"`
	WorkDir       string   `json:"work_dir,omitempty"`
}

// TargetFingerprint is the one definition of a server's upstream target,
// shared by approval request hashes and credential invalidation. It covers
// only what the server's transport uses, so editing metadata the transport
// ignores (a command on an HTTP source) does not count as a new target.
func TargetFingerprint(s registry.Server, resolveCommand func(string, string) string) string {
	// Transport is compared as written, like OAuth session invalidation
	// always did: "" and "http" count as different targets.
	t := upstreamTarget{Kind: s.Kind, Transport: s.Transport}
	switch {
	case s.Kind == "cli":
		// cliexec.Pin resolves the command to an absolute path.
		t.Command, t.CommandSHA256 = s.Command, strings.ToLower(s.CommandSHA256)
	case s.Kind == "mcp" && s.Transport == "stdio":
		t.Command, t.WorkDir = s.Command, s.WorkDir
		if resolveCommand != nil {
			t.Command = resolveCommand(s.Command, s.WorkDir)
		}
		if len(s.Args) > 0 {
			t.Args = s.Args
		}
	default:
		t.Endpoint = s.Endpoint
	}
	b, err := json.Marshal(t)
	if err != nil {
		// Only strings: Marshal cannot fail.
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
