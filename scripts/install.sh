#!/bin/sh
set -eu

usage() {
    cat <<'USAGE'
Usage: sh install.sh [--version VERSION] [--service | --uninstall]
  --service     Start the Linux server as a systemd user service
  --uninstall   Remove MCP Gateway and keep user data
  -h, --help    Show this help

MCP_GATEWAY_VERSION overrides the release version. MCP_GATEWAY_BIN_DIR
selects the gatewayctl link directory (default ~/.local/bin).
USAGE
}

die() { printf '%s\n' "$*" >&2; exit 1; }

managed_link() {
    [ -L "$link" ] || return 1
    target=$(readlink "$link") || return 1
    case $target in /*) ;; *) target=$bin_dir/$target ;; esac
    case ${target##*/} in ''|.|..) return 1 ;; esac
    parent=${target%/*}
    [ "$parent" != "$tools" ] || return 0
    parent=$(CDPATH='' cd -P "$parent" 2>/dev/null && pwd -P) || return 1
    [ "$parent" = "$(cd -P "$tools" 2>/dev/null && pwd -P)" ]
}

is_gateway_app() {
    [ "$(plutil -extract CFBundleIdentifier raw -o - "$1/Contents/Info.plist" 2>/dev/null)" = "$bundle_id" ]
}

app_running() {
    [ "$(osascript -e "application id \"$bundle_id\" is running" </dev/null 2>/dev/null)" = true ]
}

quit_app() {
    app_running || return 0
    osascript -e "tell application id \"$bundle_id\" to quit" </dev/null
    seconds=0
    while app_running; do
        [ "$seconds" -lt 30 ] || die "Quit MCP Gateway and run the installer again."
        sleep 1
        seconds=$((seconds + 1))
    done
}

user_systemd() { systemctl --user show-environment >/dev/null 2>&1; }

uninstall() {
    if [ "$os" = Linux ] && [ -f "$unit_dir/$unit" ]; then
        if user_systemd; then
            systemctl --user disable --now "$unit"
            rm -f "$unit_dir/$unit"
            systemctl --user daemon-reload
        else
            rm -f "$unit_dir/default.target.wants/$unit" "$unit_dir/$unit"
        fi
    elif [ "$os" = Darwin ]; then
        for app in "/Applications/$bundle" "$HOME/Applications/$bundle"; do
            if is_gateway_app "$app"; then
                quit_app
                rm -rf "$app"
            fi
        done
    fi
    if managed_link; then rm "$link"; fi
    rm -f "$tools/gatewayctl" "$tools/mcp-gateway-hook"
    if [ "$os" = Linux ]; then rm -f "$tools/mcp-gateway-server"; fi
    printf 'Uninstalled MCP Gateway. User data preserved in %s\n' "$data"
}

configure_service() {
    mkdir -p "$unit_dir"
    cat > "$work/$unit" <<'UNIT'
[Unit]
Description=MCP Gateway

[Service]
ExecStart=%h/.mcp-gateway/bin/mcp-gateway-server -data %E/mcp-gateway
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
UNIT
    install -m 0644 "$work/$unit" "$unit_dir/$unit"
    if user_systemd; then
        systemctl --user daemon-reload
        systemctl --user enable --now "$unit"
    else
        echo "To activate: systemctl --user daemon-reload && systemctl --user enable --now $unit"
    fi
    if [ "$(loginctl show-user "$(id -un)" -p Linger --value 2>/dev/null)" != yes ]; then
        echo "To run after logout: loginctl enable-linger \"\$USER\""
    fi
}

verify_archive() {
    expected=$(awk -v file="$asset" '$2 == file || $2 == "*" file {print $1}' "$work/SHA256SUMS")
    if command -v sha256sum >/dev/null 2>&1; then
        digest=$(sha256sum < "$work/archive")
    else
        digest=$(shasum -a 256 < "$work/archive")
    fi
    [ "${digest%% *}" = "$expected" ] || die "SHA-256 mismatch or missing checksum for $asset"
}

stage_tools() {
    mkdir -p "$tools" "$bin_dir"
    bin_stage=$(mktemp -d "$tools/.install.XXXXXX")
    src=$1
    shift
    for name do
        [ ! -d "$tools/$name" ] || die "Cannot replace directory $tools/$name"
        install -m 0755 "$src/$name" "$bin_stage/$name"
    done
}

install_mac() {
    apps=/Applications
    if [ ! -w "$apps" ] || { [ ! -e "$apps/$bundle" ] && [ -d "$HOME/Applications/$bundle" ]; }; then
        apps=$HOME/Applications
    fi
    app=$apps/$bundle
    if [ -e "$app" ]; then is_gateway_app "$app" || die "Another app owns $app"; fi
    mkdir -p "$apps"
    app_stage=$(mktemp -d "$apps/.mcp-gateway.XXXXXX")
    tar -xzf "$work/archive" -C "$app_stage" "$bundle"
    next=$app_stage/$bundle
    is_gateway_app "$next" || die "Unexpected bundle identifier in $asset"
    codesign --verify --deep --strict "$next"
    spctl -a -t exec "$next"
    stage_tools "$next/Contents/Resources" gatewayctl mcp-gateway-hook

    quit_app
    if [ -e "$app" ]; then
        # Swap both directory entries in one rename; cleanup removes the old app.
        osascript -l JavaScript - "$next" "$app" <<'JXA'
ObjC.bindFunction('renamex_np', ['int', ['string', 'string', 'unsigned int']])
function run([source, target]) {
    if ($.renamex_np(source, target, 2) !== 0) throw Error('Could not swap ' + target)
}
JXA
    else
        mv "$next" "$app"
    fi
}

path_hint() {
    case ":${PATH}:" in *:"$bin_dir":*) return ;; esac
    shell=${SHELL:-sh}
    case ${shell##*/} in
        fish) printf "Run: fish_add_path '%s'\n" "$(printf %s "$bin_dir" | sed "s/[\\\\']/\\\\&/g")" ;;
        zsh|bash)
            quoted=$(printf %s "$bin_dir" | sed 's/[\\"$`]/\\&/g')
            printf "Add to ~/.%src: export PATH=\"%s:\$PATH\"\n" "${shell##*/}" "$quoted" ;;
        *)    printf 'Add %s to PATH to run gatewayctl.\n' "$bin_dir" ;;
    esac
}

main() {
    version=${MCP_GATEWAY_VERSION:-__VERSION__}
    service=false
    remove=false
    while [ "$#" -gt 0 ]; do
        case $1 in
            --service) service=true ;;
            --uninstall) remove=true ;;
            --version) [ "$#" -ge 2 ] || die '--version needs a release version'; shift; version=$1 ;;
            --help|-h) usage; return ;;
            *) die "Unknown argument $1 (see --help)" ;;
        esac
        shift
    done
    [ "$(id -u)" != 0 ] || die 'Run as your normal user. Data, hooks and the systemd user service belong to that account.'
    os=$(uname -s)
    tools=$HOME/.mcp-gateway/bin
    bin_dir=${MCP_GATEWAY_BIN_DIR:-$HOME/.local/bin}
    link=$bin_dir/gatewayctl
    unit=mcp-gateway.service
    unit_dir=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
    bundle='MCP Gateway.app'
    bundle_id=NaichengDeng.mcp-gateway
    case $os in
        Linux) data=${XDG_CONFIG_HOME:-$HOME/.config}/mcp-gateway ;;
        Darwin) data="$HOME/Library/Application Support/mcp-gateway"; $service && die '--service requires Linux' ;;
        *) die "Unsupported operating system: $os" ;;
    esac
    if $remove; then
        $service && die 'Choose either --service or --uninstall'
        uninstall
        return
    fi

    version=${version#v}
    case $version in ''|*[!a-zA-Z0-9.+-]*) die 'Set MCP_GATEWAY_VERSION or pass --version with a release version (e.g. 0.3.3).' ;; esac
    if [ -e "$link" ] || [ -L "$link" ]; then
        managed_link || die "Refusing to overwrite $link"
    fi
    case $(uname -m) in
        x86_64|amd64) arch=amd64 ;;
        aarch64|arm64) arch=arm64 ;;
        *) die "Unsupported architecture: $(uname -m)" ;;
    esac
    if [ "$os" = Darwin ]; then
        if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null)" = 1 ]; then arch=arm64; fi
        asset=mcp-gateway-$version-darwin-$arch.tar.gz
    else
        asset=mcp-gateway-cli-$version-linux-$arch.tar.gz
    fi
    base=${MCP_GATEWAY_DOWNLOAD_URL:-https://github.com/DengNaichen/mcp-gateway/releases/download/v$version}
    work=$(mktemp -d)
    bin_stage=
    app_stage=
    trap 'rm -rf "$work" "$bin_stage" "$app_stage"' 0
    trap 'exit 1' HUP INT TERM
    curl -fsSL "$base/$asset" -o "$work/archive"
    curl -fsSL "$base/SHA256SUMS" -o "$work/SHA256SUMS"
    verify_archive

    if [ "$os" = Darwin ]; then
        install_mac
    else
        tar -xzf "$work/archive" -C "$work" gatewayctl mcp-gateway-hook mcp-gateway-server
        stage_tools "$work" gatewayctl mcp-gateway-hook mcp-gateway-server
    fi
    mv -f "$bin_stage"/* "$tools/"
    if [ "$(readlink "$link" 2>/dev/null)" != "$tools/gatewayctl" ]; then
        if managed_link; then rm "$link"; fi
        ln -s "$tools/gatewayctl" "$link"
    fi
    printf 'Installed MCP Gateway %s. CLI: %s\n' "$version" "$link"
    path_hint
    if [ "$os" = Darwin ]; then
        open "$app"
    else
        active=false
        if systemctl --user is-active --quiet "$unit" 2>/dev/null; then active=true; fi
        if $service; then configure_service
        else printf 'Start the server: "%s/mcp-gateway-server" -data "%s" (or install with --service).\n' "$tools" "$data"
        fi
        if $active; then systemctl --user try-restart "$unit"; fi
    fi
}

main "$@"
