# 1Password release secret template for local macOS Stable signing, notarization, and upload.
# Injected in-memory via `op run` by .agents/skills/release/scripts/release-macos-local.sh.
MACOS_SIGNING_IDENTITY=op://Release/apple-signing/signing_identity
MACOS_NOTARY_PROFILE=op://Release/apple-signing/notary_profile
MYGO_UPDATER_PRIVATE_KEY=op://Release/mcp-gateway-release/updater_private_key
GATEWAY_GITHUB_OAUTH_CLIENT_ID=op://Dev/mcp-gateway-github-oauth/client_id
