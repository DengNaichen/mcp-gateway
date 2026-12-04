#!/bin/sh
set -eu

usage() {
    cat <<'USAGE'
Usage: sh install.sh [--service | --uninstall]
  --service     Start the Linux server as a systemd user service
  --uninstall   Remove MCP Gateway and keep user data
  -h, --help    Show this help

MCP_GATEWAY_VERSION overrides the release version.
USAGE
}

die() { printf '%s\n' "$*" >&2; exit 1; }

managed_link() {
    case $(readlink "$link") in
        "$tools"/*) return 0 ;;
        *) return 1 ;;
    esac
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
    status=0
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
                if [ -w "${app%/*}" ]; then
                    quit_app
                    if rm -rf "$app"; then continue; fi
                fi
                printf 'Remove %s with an administrator account.\n' "$app" >&2
                status=1
            fi
        done
    fi
    if managed_link; then rm "$link"; fi
    if [ "$(readlink "$short_link" 2>/dev/null)" = "$tools/gatewayctl" ]; then
        rm "$short_link"
    fi
    rm -f "$tools/gatewayctl" "$tools/mcp-gateway-hook"
    if [ "$os" = Linux ]; then rm -f "$tools/mcp-gateway-server"; fi
    printf 'Removed user tools. User data preserved in %s\n' "$data"
    return "$status"
}

configure_service() {
    mkdir -p "$unit_dir"
    cat > "$unit_dir/$unit" <<'UNIT'
[Unit]
Description=MCP Gateway

[Service]
ExecStart=%h/.mcp-gateway/bin/mcp-gateway-server -data %E/mcp-gateway
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
UNIT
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
    spctl -a -t exec "$next"
    for name in gatewayctl mcp-gateway-hook; do
        install -m 0755 "$next/Contents/Resources/$name" "$bin_stage/$name"
    done

    quit_app
    if [ -e "$app" ]; then
        mv "$app" "$app_stage/old"
    fi
    mv "$next" "$app"
}

cleanup() {
    # Restore the previous app if the second move failed or was interrupted.
    if [ -n "$app_stage" ] && [ -d "$app_stage/old" ] && [ ! -e "$app" ]; then
        mv "$app_stage/old" "$app" || return 1
    fi
    rm -rf "$work" ${bin_stage:+"$bin_stage"} ${app_stage:+"$app_stage"}
}

path_hint() {
    case ":${PATH}:" in *:"$bin_dir":*) return ;; esac
    shell=${SHELL:-sh}
    case ${shell##*/} in
        fish) echo 'Run: fish_add_path ~/.local/bin' ;;
        zsh|bash) echo "Add to ~/.${shell##*/}rc: export PATH=\"\$HOME/.local/bin:\$PATH\"" ;;
        *) echo "Add ~/.local/bin to PATH to run $1." ;;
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
            --help|-h) usage; return ;;
            *) die "Unknown argument $1 (see --help)" ;;
        esac
        shift
    done
    [ "$(id -u)" != 0 ] || die 'Run as your normal user. Data, hooks and the systemd user service belong to that account.'
    os=$(uname -s)
    tools=$HOME/.mcp-gateway/bin
    bin_dir=$HOME/.local/bin
    link=$bin_dir/gatewayctl
    short_link=$bin_dir/mgw
    unit=mcp-gateway.service
    unit_dir=${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user
    bundle='MCP Gateway.app'
    bundle_id=NaichengDeng.mcp-gateway
    case $os in
        Linux) data=${XDG_CONFIG_HOME:-$HOME/.config}/mcp-gateway ;;
        Darwin)
            data="$HOME/Library/Application Support/mcp-gateway"
            if $service; then die '--service requires Linux'; fi
            ;;
        *) die "Unsupported operating system: $os" ;;
    esac
    if $remove; then
        if $service; then die 'Choose either --service or --uninstall'; fi
        uninstall
        return
    fi

    version=${version#v}
    case $version in ''|*[!a-zA-Z0-9.+-]*) die 'Set MCP_GATEWAY_VERSION to a release version (e.g. 0.3.3).' ;; esac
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
    trap cleanup 0
    trap 'exit 1' HUP INT TERM
    curl -fsSL "$base/$asset" -o "$work/archive"
    curl -fsSL "$base/SHA256SUMS" -o "$work/SHA256SUMS"
    verify_archive

    mkdir -p "$tools" "$bin_dir"
    bin_stage=$(mktemp -d "$tools/.install.XXXXXX")
    if [ "$os" = Darwin ]; then
        install_mac
    else
        tar -xzf "$work/archive" -C "$bin_stage" gatewayctl mcp-gateway-hook mcp-gateway-server
    fi
    mv -f "$bin_stage"/* "$tools/"
    if [ "$(readlink "$link" 2>/dev/null)" != "$tools/gatewayctl" ]; then
        rm -f "$link"
        ln -s "$tools/gatewayctl" "$link"
    fi
    if [ ! -e "$short_link" ] && [ ! -L "$short_link" ]; then
        ln -s "$tools/gatewayctl" "$short_link" || :
    fi
    if [ "$(readlink "$short_link" 2>/dev/null)" = "$tools/gatewayctl" ]; then
        cli=$short_link
    else
        printf 'Could not link %s. Use gatewayctl.\n' "$short_link" >&2
        cli=$link
    fi
    printf 'Installed MCP Gateway %s. CLI: %s\n' "$version" "$cli"
    path_hint "${cli##*/}"
    if [ "$os" = Darwin ]; then
        open "$app"
    else
        active=false
        if systemctl --user is-active --quiet "$unit" 2>/dev/null; then
            active=true
        elif [ -f "$unit_dir/$unit" ] && ! user_systemd; then
            echo "Cannot reach the systemd user bus. Run systemctl --user try-restart $unit in your user session." >&2
        fi
        if $service; then configure_service
        else printf 'Start the server: "%s/mcp-gateway-server" -data "%s" (or install with --service).\n' "$tools" "$data"
        fi
        if $active; then
            systemctl --user try-restart "$unit" || die "Binaries upgraded. Run systemctl --user try-restart $unit in your user session."
        fi
    fi
}

main "$@"
