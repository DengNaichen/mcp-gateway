package clilink

import (
	"os"
	"path/filepath"
)

// WindowsStatus checks both the NSIS layout and the local bundled layout.
// PATH is resolved independently so a different binary cannot masquerade as
// the packaged copy. Never resolve against the working directory or use it
// as an implicit installation directory.
func WindowsStatus(exe, home string) (installed, resolved string, inPath bool) {
	var candidates []string
	name := ExecutableName()
	if filepath.IsAbs(exe) {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), name))
	}
	if filepath.IsAbs(home) {
		candidates = append(candidates, filepath.Join(home, BundledRelativePath()))
	}
	// LookPath implicitly probes the process working directory on Windows.
	// That can hide an earlier PATH entry when launched from the install dir.
	var resolvedInfo os.FileInfo
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() { //nolint:gosec // G703: metadata only, fixed CLI name in absolute PATH entries.
			resolved, resolvedInfo = path, info
			break
		}
	}
	for _, candidate := range candidates {
		info, err := os.Stat(candidate)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if installed == "" {
			installed = candidate
		}
		if resolvedInfo != nil && os.SameFile(info, resolvedInfo) {
			return candidate, resolved, true
		}
	}
	return installed, resolved, false
}
