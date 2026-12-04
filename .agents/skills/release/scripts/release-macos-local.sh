#!/bin/zsh
set -euo pipefail

ROOT_DIR="$(cd -P "$(dirname "$0")" && cd ../../../.. && pwd -P)"
ENV_FILE="$ROOT_DIR/.env.release"
ENV_TPL_FILE="$ROOT_DIR/.env.release.tpl"
ORIG_ARGS=("$@")

PLATFORM="${PLATFORM:-darwin/arm64,darwin/amd64}"
UPLOAD=false
SKIP_NOTARIZE=false
USE_OP=true
CHECK_ENV=false

while [[ $# -gt 0 ]]; do
  case "$1" in
    --upload)
      UPLOAD=true
      shift
      ;;
    --skip-notarize)
      SKIP_NOTARIZE=true
      shift
      ;;
    --no-op)
      USE_OP=false
      shift
      ;;
    --check-env)
      CHECK_ENV=true
      shift
      ;;
    --platform)
      PLATFORM="${2:?--platform requires a value}"
      shift 2
      ;;
    -h|--help)
      cat <<EOF
Usage: $0 [--platform darwin/arm64,darwin/amd64] [--skip-notarize] [--upload] [--no-op] [--check-env]

Builds, signs with Developer ID, and notarizes MCP Gateway locally using MyGo.
Credentials are injected in-memory via 1Password CLI ('op run') from .env.release.tpl
when available, or loaded from .env.release / local Keychain fallbacks.

Environment / .env.release(.tpl) overrides:
  MACOS_SIGNING_IDENTITY    Defaults to op://Release/... or first Developer ID Application in Keychain
  MACOS_NOTARY_PROFILE      Keychain profile from 'xcrun notarytool store-credentials' (default: notary)
  GATEWAY_GITHUB_OAUTH_CLIENT_ID  Public GitHub OAuth App client ID for Stable builds
  MYGO_UPDATER_PRIVATE_KEY  Ed25519 key (defaults to op://Release/... or ~/Library/Application Support/mygo/update-keys/mcp-gateway/mygo-update.key)
EOF
      exit 0
      ;;
    *)
      echo "Unknown argument: $1" >&2
      exit 1
      ;;
  esac
done

load_env_file() {
  local target_file="$1"
  while IFS= read -r line || [[ -n "$line" ]]; do
    line="${line#"${line%%[![:space:]]*}"}"
    [[ -z "$line" || "${line:0:1}" == "#" || "$line" != *"="* ]] && continue
    local key="${line%%=*}"
    local value="${line#*=}"
    key="${key%"${key##*[![:space:]]}"}"
    value="${value#"${value%%[![:space:]]*}"}"
    value="${value%"${value##*[![:space:]]}"}"
    if [[ ${+parameters[$key]} -eq 0 ]]; then
      export "$key=$value"
    fi
  done < "$target_file"
}

if [[ "$USE_OP" == true && -z "${_MCP_GATEWAY_OP_WRAPPED:-}" ]] && command -v op >/dev/null 2>&1; then
  op_env_source=""
  if [[ -f "$ENV_FILE" ]] && grep -q 'op://' "$ENV_FILE"; then
    op_env_source="$ENV_FILE"
  elif [[ ! -f "$ENV_FILE" && -f "$ENV_TPL_FILE" ]]; then
    need_op=false
    [[ -z "${MACOS_SIGNING_IDENTITY:-}" ]] && need_op=true
    [[ "$SKIP_NOTARIZE" == false && -z "${MACOS_NOTARY_PROFILE:-}" ]] && need_op=true
    [[ "$UPLOAD" == true && -z "${MYGO_UPDATER_PRIVATE_KEY:-}" ]] && need_op=true
    [[ -z "${GATEWAY_GITHUB_OAUTH_CLIENT_ID:-}" ]] && need_op=true
    [[ "$CHECK_ENV" == true ]] && need_op=true
    if [[ "$need_op" == true ]]; then
      op_env_source="$ENV_TPL_FILE"
    fi
  fi

  if [[ -n "$op_env_source" ]]; then
    echo "==> Injecting release credentials via 1Password (${op_env_source#$ROOT_DIR/})..."
    exec env _MCP_GATEWAY_OP_WRAPPED=1 op run --env-file="$op_env_source" -- "$0" "${ORIG_ARGS[@]}"
  fi
fi

if [[ -f "$ENV_FILE" ]]; then
  load_env_file "$ENV_FILE"
fi

cd "$ROOT_DIR"

if [[ -z "${MACOS_SIGNING_IDENTITY:-}" ]]; then
  MACOS_SIGNING_IDENTITY="$(security find-identity -v -p codesigning 2>/dev/null | awk -F '"' '/Developer ID Application:/ {print $2; exit}')"
fi

if [[ -z "${MACOS_SIGNING_IDENTITY:-}" ]]; then
  echo "Error: No Developer ID Application identity found. Set MACOS_SIGNING_IDENTITY explicitly." >&2
  exit 1
fi
export MACOS_SIGNING_IDENTITY

if [[ "$SKIP_NOTARIZE" == false ]]; then
  export MACOS_NOTARY_PROFILE="${MACOS_NOTARY_PROFILE:-notary}"
fi

DEFAULT_KEY_FILE="$HOME/Library/Application Support/mygo/update-keys/mcp-gateway/mygo-update.key"
if [[ -z "${MYGO_UPDATER_PRIVATE_KEY:-}" && -f "$DEFAULT_KEY_FILE" ]]; then
  export MYGO_UPDATER_PRIVATE_KEY="$(cat "$DEFAULT_KEY_FILE")"
fi

if [[ "$UPLOAD" == true && -z "${MYGO_UPDATER_PRIVATE_KEY:-}" ]]; then
  echo "Error: --upload requires MYGO_UPDATER_PRIVATE_KEY (via 1Password .env.release.tpl or $DEFAULT_KEY_FILE)." >&2
  exit 1
fi

if [[ "$CHECK_ENV" == true ]]; then
  key_state="unset"
  if [[ -n "${MYGO_UPDATER_PRIVATE_KEY:-}" ]]; then
    key_state="set (${#MYGO_UPDATER_PRIVATE_KEY} chars)"
  fi
  echo "==> Release environment verified:"
  echo "    Signing identity: $MACOS_SIGNING_IDENTITY"
  if [[ "$SKIP_NOTARIZE" == false ]]; then
    echo "    Notary profile:   $MACOS_NOTARY_PROFILE"
  else
    echo "    Notary profile:   (skipped)"
  fi
  echo "    Updater key:      $key_state"
  exit 0
fi

echo "==> Running Go tests..."
CGO_ENABLED=0 go test -count=1 ./...

build_args=(-platform "$PLATFORM")
if [[ "$SKIP_NOTARIZE" == true ]]; then
  build_args+=(-skip-notarize)
fi
if [[ "$UPLOAD" == true ]]; then
  build_args+=(-upload)
fi

echo "==> Running mygo build (${build_args[*]})..."
echo "    Signing identity: $MACOS_SIGNING_IDENTITY"
if [[ "$SKIP_NOTARIZE" == false ]]; then
  echo "    Notary profile:   ${MACOS_NOTARY_PROFILE}"
fi

node scripts/build-channel.mjs package stable "${build_args[@]}"
