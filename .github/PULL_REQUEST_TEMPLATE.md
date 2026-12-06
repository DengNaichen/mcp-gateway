## Summary

<!-- Describe what this PR changes and why. -->

## Related Issue

<!-- Link any related issue, e.g., Closes #123 -->

## Verification

<!-- List the commands you ran and their results (e.g., go test, golangci-lint, check-foundation, check-doc-links, UI/prototype checks). -->

```sh
# Paste commands run here
```

## Checklist

- [ ] Code follows repository layering and style rules (`golangci-lint run`, `python3 scripts/check-foundation.py`)
- [ ] Tests added or updated and passing (`CGO_ENABLED=0 go test -count=1 ./...`)
- [ ] Local Markdown links verified (`python3 scripts/check-doc-links.py`)
- [ ] If API contracts (`docs/api/openapi.json`) or desktop UI/prototypes changed, verified with `python3 .agents/skills/prototype/scripts/verify-prototype.py`
- [ ] No secrets, tokens, or local machine artifacts included
