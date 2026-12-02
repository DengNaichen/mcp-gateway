package workspace

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gatewaylab/internal/buildinfo"
)

type BundledTools struct {
	Hook string
	CLI  string
}

func DefaultHookBinPath(homeDir string) string {
	return bundledToolPath(homeDir, buildinfo.Current().Slug+"-hook", "gateway-hook")
}

func DefaultCLIBinPath(homeDir string) string {
	cli := buildinfo.Current().CLI
	return bundledToolPath(homeDir, cli, cli)
}

func bundledToolPath(homeDir, name, fallback string) string {
	homeDir, err := toolHome(homeDir)
	if err != nil {
		return filepath.Join("bin", fallback)
	}
	return filepath.Join(homeDir, "."+buildinfo.Current().Slug, "bin", name)
}

func toolHome(homeDir string) (string, error) {
	if strings.TrimSpace(homeDir) == "" {
		return resolveHomeDir()
	}
	return homeDir, nil
}

func FindBuiltHookBinary() string {
	return findBuiltTool(buildinfo.Current().Slug+"-hook", "gateway-hook")
}

func FindBuiltCLIBinary() string {
	return findBuiltTool(buildinfo.Current().CLI, "gatewayctl")
}

func findBuiltTool(name, localName string) string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		dirs = append(dirs, dir, filepath.Join(dir, "..", "Resources"))
	}
	if wd, err := os.Getwd(); err == nil {
		dirs = append(dirs, filepath.Join(wd, "bin", buildinfo.Current().Channel), filepath.Join(wd, "bin"))
	}
	for _, dir := range dirs {
		for _, file := range []string{name, localName} {
			p := filepath.Join(dir, file)
			if isExecutableFile(p) {
				return p
			}
		}
	}
	return ""
}

// SyncBundledTools updates each available binary independently. Source builds
// can omit either helper and keep using its installed copy.
func SyncBundledTools(homeDir string) (BundledTools, error) {
	homeDir, err := toolHome(homeDir)
	if err != nil {
		return BundledTools{}, err
	}
	tools := BundledTools{Hook: DefaultHookBinPath(homeDir), CLI: DefaultCLIBinPath(homeDir)}
	hookErr := syncBinary(FindBuiltHookBinary(), tools.Hook)
	cliErr := syncBinary(FindBuiltCLIBinary(), tools.CLI)
	return tools, errors.Join(hookErr, cliErr)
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
	if info, err := os.Lstat(target); err == nil && info.Mode().IsRegular() && (SameFilePath(src, target) || sameDigest(src, target)) {
		if info.Mode().Perm() != 0o755 {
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
	return os.Rename(tmp.Name(), target)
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
