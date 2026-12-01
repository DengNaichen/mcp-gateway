package main

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Auth material travels in the write-only credential fields. URLs are
// displayed in status output and passed as arguments to the shell command.
func checkPublicURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid URL")
	}
	if u.User != nil {
		return errors.New("use a credential reference instead of URL user information")
	}
	for key := range u.Query() {
		if credentialOption(key) {
			return errors.New("use a credential reference instead of a secret in a URL")
		}
	}
	return nil
}
func credentialOption(name string) bool {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimLeft(name, "-")), "_", "-") {
	case "key", "api-key", "apikey", "token", "access-token", "refresh-token", "id-token", "password", "client-secret", "authorization":
		return true
	}
	return false
}

var refOnly = regexp.MustCompile(`^(Bearer )?\$\{[A-Za-z_][A-Za-z0-9_]*\}$`)

func checkServerArgs(args []string) error {
	for _, arg := range args {
		name, _, _ := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "-") && credentialOption(name) {
			return errors.New("put server credentials in environment references and use server cred set")
		}
	}
	return nil
}

func displayURL(raw string) string {
	if checkPublicURL(raw) != nil {
		return "[redacted]"
	}
	return raw
}

var envReference = regexp.MustCompile(`\$\{[A-Za-z_][A-Za-z0-9_]*\}`)

func checkRefs(refs map[string]string) error {
	for _, v := range refs {
		if !envReference.MatchString(v) {
			return errors.New("use ${VAR} references in server headers and environment, then set the value with server cred set")
		}
	}
	return nil
}
