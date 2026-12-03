package gateway

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"gatewaylab/internal/registry"
)

// upstreamTarget is where a server's calls, and the credentials they carry,
// go: the remote endpoint, or the local process a stdio or CLI source starts.
// Changing it voids approvals bound to the server and clears its saved
// credentials and OAuth session; see targetFingerprint.
type upstreamTarget struct {
	Kind          string   `json:"kind"`
	Transport     string   `json:"transport,omitempty"`
	Endpoint      string   `json:"endpoint,omitempty"`
	Command       string   `json:"command,omitempty"`
	CommandSHA256 string   `json:"command_sha256,omitempty"`
	Args          []string `json:"args,omitempty"`
	WorkDir       string   `json:"work_dir,omitempty"`
}

// targetFingerprint is the one definition of a server's upstream target,
// shared by approval request hashes and credential invalidation. It covers
// only what the server's transport uses, so editing metadata the transport
// ignores (a command on an HTTP source) does not count as a new target.
func targetFingerprint(s registry.Server) string {
	// Transport is compared as written, like OAuth session invalidation
	// always did: "" and "http" count as different targets.
	t := upstreamTarget{Kind: s.Kind, Transport: s.Transport}
	switch {
	case s.Kind == "cli":
		// cliexec.Pin resolves the command to an absolute path.
		t.Command, t.CommandSHA256 = s.Command, strings.ToLower(s.CommandSHA256)
	case s.Kind == "mcp" && s.Transport == "stdio":
		t.Command, t.WorkDir = resolveCommand(s.Command, s.WorkDir), s.WorkDir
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

// resolveCommand returns the executable a command name starts, as
// exec.Command would find it, so a new spelling of the same program is not a
// new target. A command that cannot be resolved is compared as written.
func resolveCommand(command, workDir string) string {
	if command == "" {
		return ""
	}
	path := command
	switch {
	case filepath.IsAbs(path):
	case !strings.ContainsRune(path, filepath.Separator):
		found, err := exec.LookPath(path)
		if err != nil {
			return command
		}
		path = found
	default:
		base := workDir
		if base == "" {
			var err error
			if base, err = os.Getwd(); err != nil {
				return command
			}
		}
		path = filepath.Join(base, path)
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	return path
}
