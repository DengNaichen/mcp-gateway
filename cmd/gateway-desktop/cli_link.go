package main

import (
	"fmt"
	"os/exec"
	"strings"
)

const systemBin = "/usr/local/bin"

// Both install actions execute the same ownership check, including after the
// macOS authorization prompt. The final ln never forces a replacement.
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
    case "${old##*/}" in .|..) echo "Refusing directory link: $dir/$name" >&2; exit 1 ;; esac
    managed=$(cd -P "${src%/*}" && pwd -P)
    parent=$(cd -P "$(dirname "$old")" && pwd -P)
    case "$parent/" in
        "$managed/"*) rm "./$name" ;;
        *) echo "Link points outside $managed: $dir/$name" >&2; exit 1 ;;
    esac
fi
ln -s "$src" .
`

const adminLinkScript = `on run argv
	do shell script "/bin/sh -c " & quoted form of (item 1 of argv) & " link-cli " & quoted form of (item 2 of argv) & " /usr/local/bin" with administrator privileges
end run`

func linkCLI(src, dir string) error {
	var cmd *exec.Cmd
	if dir == systemBin {
		cmd = exec.Command("/usr/bin/osascript", "-e", adminLinkScript, cliLinkScript, src) //nolint:gosec // fixed AppleScript quotes the shell arguments
	} else {
		cmd = exec.Command("/bin/sh", "-c", cliLinkScript, "link-cli", src, dir) //nolint:gosec // paths are positional arguments to a fixed script
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}
