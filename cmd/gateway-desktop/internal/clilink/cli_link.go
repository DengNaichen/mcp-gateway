package clilink

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

const LocalBinDir = ".local/bin"

func BundledRelativePath() string {
	profile := buildinfo.Current()
	return filepath.Join("."+profile.Slug, "bin", ExecutableName())
}

func ExecutableName() string {
	name := buildinfo.Current().CLI
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

const cliLinkScript = `set -eu
PATH=/usr/bin:/bin
src=$1
dir=$2
name=$3
[ -f "$src" ] && [ -x "$src" ] || { echo "Missing executable: $src" >&2; exit 1; }
mkdir -p "$dir"
cd "$dir"
if [ -L "$name" ]; then
    old=$(readlink "$name")
    [ "$old" != "$src" ] || exit 0
    case "$old" in /*) ;; *) old="$PWD/$old" ;; esac
    managed=$(cd -P "${src%/*}" && pwd -P)
    parent=$(cd -P "$(dirname "$old")" && pwd -P)
    case "$parent/" in
        "$managed/"*) rm "./$name" ;;
        *) echo "Link points outside $managed: $dir/$name" >&2; exit 1 ;;
    esac
elif [ -e "$name" ]; then
    echo "Refusing to replace existing file: $dir/$name" >&2
    exit 1
fi
ln -s "$src" "./$name"
`

func PointsTo(link, src string) bool {
	target, err := os.Readlink(link)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	return filepath.Clean(target) == src
}

func LinkCLI(src, link string) error {
	cmd := exec.Command("/bin/sh", "-c", cliLinkScript, "link-cli", src, filepath.Dir(link), filepath.Base(link)) //nolint:gosec // paths are positional arguments to a fixed script
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// RemovePreviousCLI retires the old installation after its replacement is available.
func RemovePreviousCLI(src, dir string) error {
	info, err := os.Stat(src)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
		return nil
	}

	name := "gatewayctl"
	if buildinfo.Current().Channel == "dev" {
		name = "gatewayctl-dev"
	}
	oldBin := filepath.Join(filepath.Dir(src), name)
	oldLink := filepath.Join(dir, name)

	var linkErr error
	if PointsTo(oldLink, oldBin) {
		linkErr = os.Remove(oldLink)
		if errors.Is(linkErr, os.ErrNotExist) {
			linkErr = nil
		}
	}
	oldInfo, err := os.Lstat(oldBin)
	if err == nil && oldInfo.Mode().IsRegular() {
		err = os.Remove(oldBin)
	}
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return errors.Join(linkErr, err)
}
