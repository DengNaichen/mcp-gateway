// Package redact holds the rules gatewayctl and its terminal UI share for
// keeping private input off the screen: which URL parts and command options
// carry credentials, and whether an error message echoes a submitted secret.
package redact

import (
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
)

// Placeholder replaces a value that is never displayed.
const Placeholder = "[redacted]"

// ErrPrivate replaces an error whose message contained private input.
var ErrPrivate = errors.New("gateway request failed (error contained private input)")

// CredentialOption reports a query parameter or command option name that
// carries a credential.
func CredentialOption(name string) bool {
	switch strings.ReplaceAll(strings.ToLower(strings.TrimLeft(name, "-")), "_", "-") {
	case "key", "api-key", "apikey", "token", "access-token", "refresh-token", "id-token", "password", "client-secret", "authorization":
		return true
	}
	return false
}

// CheckURL rejects a URL that embeds auth material: user information or a
// credential query parameter. Auth material travels in the write-only
// credential fields; URLs are displayed and passed to shell commands.
func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return errors.New("invalid URL")
	}
	if u.User != nil {
		return errors.New("use a credential reference instead of URL user information")
	}
	for key := range u.Query() {
		if CredentialOption(key) {
			return errors.New("use a credential reference instead of a secret in a URL")
		}
	}
	return nil
}

// CheckArgs rejects command arguments that pass a credential option.
func CheckArgs(args []string) error {
	for _, arg := range args {
		name, _, _ := strings.Cut(arg, "=")
		if strings.HasPrefix(name, "-") && CredentialOption(name) {
			return errors.New("put server credentials in environment references and use server cred set")
		}
	}
	return nil
}

// URL returns raw, or Placeholder when it embeds auth material.
func URL(raw string) string {
	if CheckURL(raw) != nil {
		return Placeholder
	}
	return raw
}

// Args returns args for display: all of them become one Placeholder when any
// passes a credential option, and a URL argument with auth material is
// replaced on its own.
func Args(args []string) []string {
	if CheckArgs(args) != nil {
		return []string{Placeholder}
	}
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = arg
		if strings.Contains(arg, "://") {
			out[i] = URL(arg)
		}
	}
	return out
}

// Error messages may embed fragments of a query string or a JSON string.
// Decode the escapes in place even when the surrounding text is plain prose.
var (
	percentEscape = regexp.MustCompile(`%[[:xdigit:]]{2}`)
	jsonEscapes   = regexp.MustCompile(`(?:\\(?:["\\/bfnrt]|u[[:xdigit:]]{4}))+`)
)

// Leaks reports whether text contains any non-empty secret, verbatim,
// case-folded or behind percent, form or JSON string escapes.
func Leaks(text string, secrets ...string) bool {
	decodePercent := func(s string) string {
		return percentEscape.ReplaceAllStringFunc(s, func(e string) string {
			decoded, _ := url.PathUnescape(e)
			return decoded
		})
	}
	jsonText := jsonEscapes.ReplaceAllStringFunc(text, func(s string) string {
		var decoded string
		_ = json.Unmarshal([]byte(`"`+s+`"`), &decoded)
		return decoded
	})
	for _, variant := range []string{text, jsonText, decodePercent(text), decodePercent(strings.ReplaceAll(text, "+", " "))} {
		variant = strings.ToLower(variant)
		for _, secret := range secrets {
			if secret != "" && strings.Contains(variant, strings.ToLower(secret)) {
				return true
			}
		}
	}
	return false
}

// CallbackSecrets returns the values a pasted OAuth redirect URL carries:
// the URL itself and every query and fragment parameter value (code, state,
// error descriptions), so an error that reflects any one of them is caught.
func CallbackSecrets(callback string) []string {
	out := []string{callback}
	u, err := url.Parse(callback)
	if err != nil {
		return out
	}
	for _, raw := range []string{u.RawQuery, u.Fragment} {
		values, _ := url.ParseQuery(raw)
		for _, vs := range values {
			for _, v := range vs {
				if v != "" {
					out = append(out, v)
				}
			}
		}
	}
	return out
}
