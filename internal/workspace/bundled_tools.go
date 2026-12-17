package workspace

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

func DefaultHookBinPath(homeDir string) string {
	homeDir, err := toolHome(homeDir)
	if err != nil {
		return filepath.Join("bin", executableName("gateway-hook"))
	}
	return bundledToolPath(homeDir, buildinfo.Current().Slug+"-hook")
}

// BundledCLIPath is the installed location of the CLI shipped with this channel.
func BundledCLIPath(homeDir string) string {
	return bundledToolPath(homeDir, buildinfo.Current().CLI)
}

func bundledToolPath(homeDir, name string) string {
	return filepath.Join(homeDir, "."+buildinfo.Current().Slug, "bin", executableName(name))
}

func executableName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func toolHome(homeDir string) (string, error) {
	if strings.TrimSpace(homeDir) == "" {
		return resolveHomeDir()
	}
	return homeDir, nil
}

func bundleDirs() []string {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	dir := filepath.Dir(exe)
	return []string{dir, filepath.Join(dir, "..", "Resources")}
}

func FindBuiltHookBinary() string {
	dirs := bundleDirs()
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "bin", buildinfo.Current().Channel), filepath.Join(wd, "bin"))
	}
	return findBuiltTool(dirs, buildinfo.Current().Slug+"-hook", "gateway-hook")
}

func findBuiltTool(dirs []string, name, localName string) string {
	names := []string{name}
	if localName != name {
		names = append(names, localName)
	}
	for _, dir := range dirs {
		for _, file := range names {
			p := filepath.Join(dir, executableName(file))
			if isExecutableFile(p) {
				return p
			}
		}
	}
	return ""
}

// SyncBundledTools installs only helpers shipped alongside the running desktop.
func SyncBundledTools(homeDir string) error {
	return syncBundledTools(homeDir, bundleDirs())
}

func syncBundledTools(homeDir string, dirs []string) error {
	homeDir, err := toolHome(homeDir)
	if err != nil {
		return err
	}
	info := buildinfo.Current()
	hook := info.Slug + "-hook"
	return errors.Join(
		syncBinary(findBuiltTool(dirs, hook, "gateway-hook"), bundledToolPath(homeDir, hook)),
		syncBinary(findBuiltTool(dirs, info.CLI, info.CLI), bundledToolPath(homeDir, info.CLI)),
	)
}

func SyncHookBinary(homeDir string) (string, error) {
	homeDir, err := toolHome(homeDir)
	if err != nil {
		return "", err
	}
	target := DefaultHookBinPath(homeDir)
	return target, syncBinary(FindBuiltHookBinary(), target)
}

func syncBinary(src, target string) error {
	if src == "" {
		return nil
	}
	source, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info, err := os.Lstat(target); err == nil && info.Mode().IsRegular() && info.Size() == source.Size() && sameDigest(src, target) {
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
			return os.Chmod(target, 0o755) //nolint:gosec // installed tools must be executable
		}
		return nil
	}
	in, err := os.Open(src) //nolint:gosec // local bundled binary
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(target)+"-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = io.Copy(tmp, in); err == nil {
		err = tmp.Chmod(0o755)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err != nil || closeErr != nil {
		return fmt.Errorf("write %s: %w", target, errors.Join(err, closeErr))
	}
	return replaceBundledBinary(tmp.Name(), target)
}

func sameDigest(a, b string) bool {
	digest := func(path string) ([]byte, error) {
		f, err := os.Open(path) //nolint:gosec // local bundled or installed binary
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		h := sha256.New()
		_, err = io.Copy(h, f)
		return h.Sum(nil), err
	}
	first, err := digest(a)
	if err != nil {
		return false
	}
	second, err := digest(b)
	return err == nil && bytes.Equal(first, second)
}
