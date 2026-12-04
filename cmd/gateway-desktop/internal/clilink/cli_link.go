package clilink

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"gatewaylab/internal/buildinfo"
)

const LocalBinDir = ".local/bin"

func BundledRelativePath() string {
	profile := buildinfo.Current()
	return filepath.Join("."+profile.Slug, "bin", profile.CLI)
}

const cliLinkScript = `set -eu
PATH=/usr/bin:/bin
src=$1
dir=$2
name=${src##*/}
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
ln -s "$src" .
`

func LinkCLI(src, dir string) error {
	cmd := exec.Command("/bin/sh", "-c", cliLinkScript, "link-cli", src, dir) //nolint:gosec // paths are positional arguments to a fixed script
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
