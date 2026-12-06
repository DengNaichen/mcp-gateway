#!/bin/sh
# Compile the public integration tests in an unrelated module, as an SDK consumer.
set -eu
root=$(CDPATH='' cd "$(dirname "$0")/.." && pwd)
export GOWORK=off
# Retain the checkout's selected compiler after leaving its module.
GOTOOLCHAIN=$(go -C "$root" env GOVERSION)
export GOTOOLCHAIN

consumer=$(mktemp -d "${TMPDIR:-/tmp}/gateway-sdk-consumer.XXXXXX")
trap 'rm -rf "$consumer"' EXIT
cp "$root/core/mcpserver/runtime_test.go" "$root/go.sum" "$consumer/"
cd "$consumer"
go mod init example.com/gateway-consumer
go mod edit -require=github.com/DengNaichen/mcp-gateway@v0.0.0 \
    "-replace=github.com/DengNaichen/mcp-gateway=$root"

go list -mod=mod -deps -test . > packages.txt
if grep -E '^(modernc\.org/sqlite|github\.com/(egoist/mygo|charmbracelet/bubbletea))(/|$)' packages.txt; then
    echo "External SDK consumer depends on an application package" >&2
    exit 1
fi
go test -mod=readonly -count=1 .
