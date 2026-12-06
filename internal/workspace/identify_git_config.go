//go:build darwin || linux || windows

package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

type identifyGitConfig struct {
	values map[string]string
	urls   map[string]string
}

func loadIdentifyGitConfig(commonDir string) (identifyGitConfig, bool) {
	config := identifyGitConfig{values: make(map[string]string), urls: make(map[string]string)}
	home := gitConfigHome()
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" && home != "" {
		xdg = filepath.Join(home, ".config")
	}
	var paths []string
	if xdg != "" {
		paths = append(paths, filepath.Join(xdg, "git", "config"))
	}
	if home != "" {
		paths = append(paths, filepath.Join(home, ".gitconfig"))
	}
	paths = append(paths, filepath.Join(commonDir, "config"))
	for i, path := range paths {
		if !filepath.IsAbs(path) {
			return identifyGitConfig{}, false
		}
		raw, err := readGitMetadata(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !config.parse(raw, i < len(paths)-1) {
			return identifyGitConfig{}, false
		}
	}
	return config, true
}

// Parse the common syntax emitted by Git. Includes, continuations, and other
// forms outside this subset are resolved by Git with its normal precedence.
func (c identifyGitConfig) parse(raw string, protected bool) bool {
	var section, subsection string
	raw = strings.TrimPrefix(raw, "\xef\xbb\xbf")
	for line := range strings.Lines(raw) {
		line = strings.Trim(line, " \t\r\n")
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			var ok bool
			section, subsection, ok = gitConfigSection(line)
			if !ok || section == "include" || section == "includeif" || section == "extensions" || section == "url" {
				return false
			}
			continue
		}
		key, rawValue, hasValue := strings.Cut(line, "=")
		key = strings.ToLower(strings.Trim(key, " \t"))
		if section == "" || !gitConfigIdentifier(key, false) {
			return false
		}
		value, ok := gitConfigValue(rawValue)
		if !ok {
			return false
		}
		switch section {
		case "core":
			if subsection == "" {
				switch key {
				case "warnambiguousrefs":
					return false
				case "bare", "worktree", "repositoryformatversion":
					if !hasValue || protected {
						return false
					}
					c.values[section+"."+key] = value
				}
			}
		case "safe":
			if protected && subsection == "" && key == "barerepository" {
				c.values["safe.barerepository"] = value
			}
		case "branch":
			if key == "remote" || key == "pushremote" {
				if !hasValue {
					return false
				}
				c.values["branch."+subsection+"."+key] = value
			}
		case "remote":
			if subsection == "" && key == "pushdefault" {
				if !hasValue {
					return false
				}
				c.values["remote.pushdefault"] = value
			}
			if subsection != "" && key == "url" {
				if !hasValue {
					return false
				}
				if _, exists := c.urls[subsection]; !exists {
					c.urls[subsection] = strings.TrimSpace(value)
				}
			}
		}
	}
	return true
}

func gitConfigSection(line string) (section, subsection string, ok bool) {
	if !strings.HasSuffix(line, "]") {
		return "", "", false
	}
	name := line[1 : len(line)-1]
	if i := strings.IndexAny(name, " \t"); i >= 0 {
		quoted := strings.TrimLeft(name[i:], " \t")
		name = name[:i]
		if len(quoted) < 2 || quoted[0] != '"' || !strings.HasSuffix(quoted, `"`) {
			return "", "", false
		}
		subsection = quoted[1 : len(quoted)-1]
		if strings.ContainsAny(subsection, `"\`) {
			return "", "", false
		}
	}
	return strings.ToLower(name), subsection, gitConfigIdentifier(name, true)
}

func gitConfigIdentifier(s string, allowDigitStart bool) bool {
	if s == "" {
		return false
	}
	for i, c := range s {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' {
			continue
		}
		if (allowDigitStart || i > 0) && (c == '-' || c >= '0' && c <= '9') {
			continue
		}
		return false
	}
	return true
}

func gitConfigValue(raw string) (string, bool) {
	raw = strings.TrimLeft(raw, " \t")
	if raw == "" {
		return "", true
	}
	if raw[0] == '"' {
		value, tail, ok := strings.Cut(raw[1:], `"`)
		tail = strings.Trim(tail, " \t")
		return value, ok && !strings.ContainsRune(value, '\\') && (tail == "" || tail[0] == '#' || tail[0] == ';')
	}
	if end := strings.IndexAny(raw, "#;"); end >= 0 {
		raw = raw[:end]
	}
	return strings.TrimRight(raw, " \t"), !strings.ContainsAny(raw, `"\`)
}

func (c identifyGitConfig) matchesLayout(root, gitDir string) bool {
	if format, set := c.values["core.repositoryformatversion"]; set && format != "0" {
		return false
	}
	if bare, set := c.values["core.bare"]; set {
		switch strings.ToLower(bare) {
		case "true", "yes", "on", "1":
			if root != "" {
				return false
			}
		case "false", "no", "off", "0":
			if root == "" {
				return false
			}
		default:
			return false
		}
	} else if root == "" {
		return false
	}
	if barePolicy, set := c.values["safe.barerepository"]; root == "" && set && barePolicy != "all" {
		return false
	}
	if worktree, set := c.values["core.worktree"]; set {
		path := relativeGitPath(gitDir, worktree)
		resolved, err := ResolvePath(path)
		return path != "" && err == nil && resolved == root
	}
	return true
}

func (c identifyGitConfig) hasBranchRemote(branch string) bool {
	for _, name := range []string{branch, "heads/" + branch, "refs/heads/" + branch} {
		if c.values["branch."+name+".pushremote"] != "" || c.values["branch."+name+".remote"] != "" {
			return true
		}
	}
	return false
}

func (c identifyGitConfig) remoteName(branch string) string {
	if branch != "" {
		if remote := strings.TrimSpace(c.values["branch."+branch+".pushremote"]); remote != "" {
			return remote
		}
	}
	if remote := strings.TrimSpace(c.values["remote.pushdefault"]); remote != "" {
		return remote
	}
	if branch != "" {
		if remote := strings.TrimSpace(c.values["branch."+branch+".remote"]); remote != "" {
			return remote
		}
	}
	return "origin"
}
