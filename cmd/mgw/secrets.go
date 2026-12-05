package main

import (
	"errors"
	"regexp"

	"github.com/DengNaichen/mcp-gateway/cmd/mgw/internal/redact"
)

var refOnly = regexp.MustCompile(`^(Bearer )?\$\{[A-Za-z_][A-Za-z0-9_]*\}$`)

func checkRefs(refs map[string]string) error {
	for _, v := range refs {
		if !refOnly.MatchString(v) {
			return errors.New("use ${VAR} references in server headers and environment, then set the value with server cred set")
		}
	}
	return nil
}

// privateError replaces err when its message echoes any secret.
func privateError(err error, secrets ...string) error {
	if err == nil || errors.Is(err, errApprovalRequired) {
		return err
	}
	if redact.Leaks(err.Error(), secrets...) {
		return redact.ErrPrivate
	}
	return err
}
