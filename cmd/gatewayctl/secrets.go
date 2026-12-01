package main

import (
	"encoding/json"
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

func checkRefs(refs map[string]string) error {
	for _, v := range refs {
		if !refOnly.MatchString(v) {
			return errors.New("use ${VAR} references in server headers and environment, then set the value with server cred set")
		}
	}
	return nil
}

// Error messages may embed fragments of a query string or a JSON string.
// Decode the escapes in place even when the surrounding text is plain prose.
var percentEscape = regexp.MustCompile(`%[[:xdigit:]]{2}`)
var jsonEscapes = regexp.MustCompile(`(?:\\(?:["\\/bfnrt]|u[[:xdigit:]]{4}))+`)

func privateError(err error, secrets ...string) error {
	if err == nil || errors.Is(err, errApprovalRequired) {
		return err
	}
	message := err.Error()
	decodePercent := func(text string) string {
		return percentEscape.ReplaceAllStringFunc(text, func(s string) string {
			decoded, _ := url.PathUnescape(s)
			return decoded
		})
	}
	jsonText := jsonEscapes.ReplaceAllStringFunc(message, func(s string) string {
		var decoded string
		_ = json.Unmarshal([]byte(`"`+s+`"`), &decoded)
		return decoded
	})
	for _, text := range []string{message, jsonText, decodePercent(message), decodePercent(strings.ReplaceAll(message, "+", " "))} {
		for _, secret := range secrets {
			if secret != "" && strings.Contains(text, secret) {
				return errors.New("gateway request failed (error contained private input)")
			}
		}
	}
	return err
}
