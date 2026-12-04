package clientplugin

import (
	"os/exec"
	"path/filepath"
)

func lookPathWindows(binary, home string, getenv func(string) string) (string, error) {
	dirs := []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".bun", "bin")}
	if dir := getenv("APPDATA"); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "npm"))
	}
	if dir := getenv("LOCALAPPDATA"); dir != "" {
		dirs = append(dirs, filepath.Join(dir, "Microsoft", "WinGet", "Links"))
	}
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		if found, err := exec.LookPath(filepath.Join(dir, binary)); err == nil {
			return found, nil
		}
	}
	return "", exec.ErrNotFound
}
