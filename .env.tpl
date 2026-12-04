# 1Password local development secret template (contains no secret values).
# Materialize into ignored .env (mode 0600) with:
#   .agents/skills/git-workflow/scripts/setup-worktree --inject
# Secondary worktrees automatically inherit the primary checkout's .env on setup.
tokenhub_api=op://Dev/tokenhub-api/api_key
GATEWAY_GITHUB_OAUTH_CLIENT_ID=op://Dev/mcp-gateway-github-oauth/client_id
GATEWAY_GITHUB_OAUTH_CLIENT_SECRET=op://Dev/mcp-gateway-github-oauth/client_secret
