//go:build !darwin && !linux && !windows

package workspace

// Git applies platform-specific ownership and path rules on these platforms.
func probeGitFiles(_ string) (Info, bool) { return Info{}, false }
