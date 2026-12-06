//go:build darwin || linux || windows

package workspace

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const gitMetadataLimit = 64 << 10

// probeGitFiles handles the usual Git repository layouts. An uncertain result
// delegates discovery and authorization of the repository layout to Git.
func probeGitFiles(cwd string) (Info, bool) {
	for dir := cwd; ; {
		parent := filepath.Dir(dir)
		marker := filepath.Join(dir, ".git")
		stat, err := os.Lstat(marker)
		switch {
		case err == nil:
			if parent == dir {
				return Info{}, false
			}
			return identifyGitLayout(dir, marker, stat)
		case !errors.Is(err, os.ErrNotExist):
			return Info{}, false
		}

		// Git also discovers bare repositories and administrative directories.
		// Ordinary directories rarely contain a file named HEAD.
		if _, err := os.Lstat(filepath.Join(dir, "HEAD")); err == nil {
			if info, ok := identifyGitLayout("", dir, nil); ok {
				return info, true
			}
			return Info{}, false
		} else if !errors.Is(err, os.ErrNotExist) {
			return Info{}, false
		}

		if parent == dir {
			return directoryInfo(cwd), true
		}
		sameDevice, err := sameGitDevice(dir, parent)
		if err != nil {
			return Info{}, false
		}
		if !sameDevice {
			return directoryInfo(cwd), true
		}
		dir = parent
	}
}

func identifyGitLayout(root, gitDir string, marker os.FileInfo) (Info, bool) {
	if marker != nil && !marker.IsDir() {
		if !marker.Mode().IsRegular() || !gitOwnedByUser(gitDir, marker) {
			return Info{}, false
		}
		data, err := readGitMetadata(gitDir)
		path, ok := strings.CutPrefix(strings.TrimRight(data, "\r\n"), "gitdir: ")
		if err != nil || !ok || path == "" {
			return Info{}, false
		}
		gitDir, err = ResolvePath(relativeGitPath(root, path))
		if err != nil {
			return Info{}, false
		}
	}
	dirStat, err := os.Lstat(gitDir)
	if err != nil || !dirStat.IsDir() || !gitOwnedByUser(gitDir, dirStat) {
		return Info{}, false
	}
	if root != "" {
		rootStat, err := os.Stat(root)
		if err != nil || !gitOwnedByUser(root, rootStat) {
			return Info{}, false
		}
	}
	head, err := readGitMetadata(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return Info{}, false
	}
	branch, ok := gitHeadBranch(head)
	if !ok {
		return Info{}, false
	}

	commonDir := gitDir
	if common, err := readGitMetadata(filepath.Join(gitDir, "commondir")); err == nil {
		path := strings.TrimRight(common, "\r\n")
		if path == "" {
			return Info{}, false
		}
		commonDir = relativeGitPath(gitDir, path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Info{}, false
	}
	commonDir, err = ResolvePath(commonDir)
	if err != nil || !utf8.ValidString(commonDir) || strings.TrimSpace(commonDir) != commonDir {
		return Info{}, false
	}
	for _, name := range []string{"objects", "refs"} {
		if !searchableGitDir(filepath.Join(commonDir, name)) {
			return Info{}, false
		}
	}

	config, ok := loadIdentifyGitConfig(commonDir)
	if !ok || !config.matchesLayout(root, gitDir) {
		return Info{}, false
	}
	if branch != "" && config.hasBranchRemote(branch) {
		if !gitBranchUnambiguous(gitDir, commonDir, branch) {
			return Info{}, false
		}
	}
	remote := config.remoteName(branch)
	// Older repositories can define a remote in files instead of config.
	// Let Git resolve those if the configured URL is missing.
	if config.urls[remote] == "" && gitHasLegacyRemotes(commonDir) {
		return Info{}, false
	}
	if root == "" {
		root = commonDir
	}
	if config.urls[remote] == "" {
		remote = "origin"
	}
	return gitInfo(root, CleanAnchorPath(commonDir), NormalizeRemote(config.urls[remote])), true
}

func relativeGitPath(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	if path == "" || filepath.VolumeName(path) != "" || os.IsPathSeparator(path[0]) {
		return ""
	}
	// Keep '..' components until filesystem resolution has followed symlinks.
	return base + string(filepath.Separator) + path
}

func readGitMetadata(path string) (string, error) {
	f, err := openGitMetadata(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > gitMetadataLimit {
		return "", os.ErrInvalid
	}
	data, err := io.ReadAll(io.LimitReader(f, gitMetadataLimit+1))
	if err != nil {
		return "", err
	}
	if len(data) > gitMetadataLimit || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", os.ErrInvalid
	}
	return string(data), nil
}

func gitHeadBranch(head string) (string, bool) {
	head = strings.TrimRight(head, "\r\n")
	if branch, found := strings.CutPrefix(head, "ref: refs/heads/"); found {
		// Unusual ref spellings or symbolic refs get Git's own resolution.
		if branch == "" || !filepath.IsLocal(branch) || strings.Contains(branch, "..") ||
			strings.ContainsAny(branch, " ~^:?*[\\\t\r\n\x7f") || strings.HasSuffix(branch, ".") {
			return "", false
		}
		for part := range strings.SplitSeq(branch, "/") {
			if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
				return "", false
			}
		}
		return branch, true
	}
	if len(head) != 40 && len(head) != 64 {
		return "", false
	}
	return "", strings.Trim(head, "0123456789abcdefABCDEF") == ""
}

func gitBranchUnambiguous(gitDir, commonDir, branch string) bool {
	branchRef := filepath.Join(commonDir, "refs", "heads", branch)
	if target, err := readGitMetadata(branchRef); err == nil {
		if strings.HasPrefix(target, "ref:") {
			return false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return false
	}
	alternatives := []string{"refs/" + branch, "refs/tags/" + branch, "refs/remotes/" + branch, "refs/remotes/" + branch + "/HEAD"}
	for _, ref := range alternatives {
		if _, err := os.Lstat(filepath.Join(commonDir, ref)); !errors.Is(err, os.ErrNotExist) {
			return false
		}
	}
	// Git also considers refs relative to the administrative directory.
	if _, err := os.Lstat(filepath.Join(gitDir, branch)); !errors.Is(err, os.ErrNotExist) {
		return false
	}
	packed, err := readGitMetadata(filepath.Join(commonDir, "packed-refs"))
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	for _, ref := range alternatives {
		if strings.Contains(packed, " "+ref+"\n") {
			return false
		}
	}
	return true
}

func gitHasLegacyRemotes(commonDir string) bool {
	for _, name := range []string{"remotes", "branches"} {
		if _, err := os.Stat(filepath.Join(commonDir, name)); !errors.Is(err, os.ErrNotExist) {
			return true
		}
	}
	return false
}
