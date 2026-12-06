package remote

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

var emailPattern = regexp.MustCompile(`\b[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+\b`)

func RedactResponse(data any, s Server, lookup func(string) string, secrets ...string) any {
	referenced, literal := appendServerSecrets(slices.Clone(secrets), nil, s, lookup)
	return redact(data, s, newSecretReplacer(redactionSecrets(referenced, literal)), false)
}

const redacted = "[redacted]"

type AuditRedactor struct{ replace *strings.Replacer }

// NewAuditRedactor freezes all secret lookups before entering a write transaction.
func NewAuditRedactor(servers []Server, lookup func(Server) func(string) string, extra []string) AuditRedactor {
	return AuditRedactor{replace: newSecretReplacer(auditSecrets(servers, lookup, extra))}
}

// AuditRedactorCache reuses the last replacer while resolving current
// credentials on every call, including tokens and process environment values.
type AuditRedactorCache struct {
	mu       sync.Mutex
	secrets  []string
	redactor AuditRedactor
}

func (c *AuditRedactorCache) Redactor(servers []Server, lookup func(Server) func(string) string, extra []string) AuditRedactor {
	secrets := auditSecrets(servers, lookup, extra)
	c.mu.Lock()
	defer c.mu.Unlock()
	if !slices.Equal(c.secrets, secrets) {
		c.secrets = secrets
		c.redactor = AuditRedactor{replace: newSecretReplacer(secrets)}
	}
	return c.redactor
}

func auditSecrets(servers []Server, lookup func(Server) func(string) string, extra []string) []string {
	var literal []string
	referenced := slices.Clone(extra)
	for _, s := range servers {
		referenced, literal = appendServerSecrets(referenced, literal, s, lookup(s))
	}
	return redactionSecrets(referenced, literal)
}

func (r AuditRedactor) RedactAuditDetail(detail json.RawMessage) (json.RawMessage, error) {
	value, err := r.redactJSON(detail)
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func (r AuditRedactor) redactJSON(detail []byte) (any, error) {
	var value any
	decoder := json.NewDecoder(bytes.NewReader(detail))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return redact(value, Server{}, r.replace, true), nil
}

// MarshalDetail redacts JSON-shaped details before encoding. Typed values
// use encoding/json for tags, embedding and custom marshalers, so the walk
// always covers their actual wire keys and values.
func (r AuditRedactor) MarshalDetail(detail any) (json.RawMessage, error) {
	value, err := r.redactValue(detail, 0)
	if err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func (r AuditRedactor) RedactString(value string) string {
	// JSON replaces each invalid UTF-8 byte with U+FFFD before redaction.
	if !utf8.ValidString(value) {
		var clean strings.Builder
		for _, char := range value {
			clean.WriteRune(char)
		}
		value = clean.String()
	}
	return replaceSecrets(r.replace, value)
}

func (r AuditRedactor) redactValue(value any, depth int) (any, error) {
	// Let encoding/json detect cycles in deeply nested inputs.
	if depth < 64 {
		switch x := value.(type) {
		case nil, bool:
			return value, nil
		case string:
			return r.RedactString(x), nil
		case int:
			return r.redactInteger(int64(x)), nil
		case int64:
			return r.redactInteger(x), nil
		case []string:
			if x == nil {
				return nil, nil
			}
			out := make([]string, len(x))
			for i, text := range x {
				out[i] = r.RedactString(text)
			}
			return out, nil
		case []any:
			if x == nil {
				return nil, nil
			}
			out := make([]any, len(x))
			for i, child := range x {
				var err error
				out[i], err = r.redactValue(child, depth+1)
				if err != nil {
					return nil, err
				}
			}
			return out, nil
		case map[string]any:
			if x == nil {
				return nil, nil
			}
			return r.redactMap(x, depth)
		}
	}
	return r.redactTyped(value)
}

func (r AuditRedactor) redactMap(value map[string]any, depth int) (any, error) {
	out := make(map[string]any, len(value))
	for key, child := range value {
		if !utf8.ValidString(key) {
			// Invalid keys can collide after JSON normalizes them.
			return r.redactTyped(value)
		}
		outKey := replaceSecrets(r.replace, key)
		if sensitiveKey(key) {
			out[outKey] = redacted
			continue
		}
		clean, err := r.redactValue(child, depth+1)
		if err != nil {
			return nil, err
		}
		out[outKey] = clean
	}
	return out, nil
}

func (r AuditRedactor) redactTyped(value any) (any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return r.redactJSON(raw)
}

func (r AuditRedactor) redactInteger(n int64) any {
	if r.replace != nil {
		text := strconv.FormatInt(n, 10)
		if clean := r.replace.Replace(text); clean != text {
			return clean
		}
	}
	return n
}

func appendServerSecrets(referenced, literal []string, s Server, lookup func(string) string) ([]string, []string) {
	if lookup == nil {
		lookup = func(string) string { return "" }
	}
	for _, value := range s.Headers {
		resolvedAny := false
		expanded := os.Expand(value, func(name string) string {
			v := lookup(name)
			if v != "" {
				resolvedAny = true
				referenced = append(referenced, v)
			}
			return v
		})
		if resolvedAny {
			referenced = append(referenced, expanded, strings.TrimPrefix(expanded, "Bearer "))
		} else {
			literal = append(literal, expanded, strings.TrimPrefix(expanded, "Bearer "))
		}
	}
	// Environment literals often contain ordinary settings such as ports.
	// Expand only to collect values referenced by the configuration.
	for _, value := range s.Env {
		os.Expand(value, func(name string) string {
			v := lookup(name)
			if v != "" {
				referenced = append(referenced, v)
			}
			return v
		})
	}
	return referenced, literal
}

func redactionSecrets(referencedSecrets, literalSecrets []string) []string {
	const minLiteralSecretLength = 8
	secrets := make([]string, 0, len(referencedSecrets)+len(literalSecrets))
	for _, secret := range referencedSecrets {
		if secret != "" {
			secrets = append(secrets, secret)
		}
	}
	for _, secret := range literalSecrets {
		if len(secret) >= minLiteralSecretLength {
			secrets = append(secrets, secret)
		}
	}
	slices.SortFunc(secrets, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(secrets)
}

func newSecretReplacer(secrets []string) *strings.Replacer {
	if len(secrets) == 0 {
		return nil
	}
	pairs := make([]string, 0, len(secrets)*2)
	for _, secret := range secrets {
		pairs = append(pairs, secret, redacted)
	}
	return strings.NewReplacer(pairs...)
}

func replaceSecrets(replace *strings.Replacer, text string) string {
	if replace != nil {
		return replace.Replace(text)
	}
	return text
}

func sensitiveKey(key string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(key, "_", ""), "-", ""))
	switch normalized {
	case "password", "secret", "clientsecret", "authorization", "apikey", "accesstoken", "refreshtoken", "token":
		return true
	}
	return false
}

func redact(data any, s Server, replace *strings.Replacer, audit bool) any {
	var walk func(any, string) any
	walk = func(value any, path string) any {
		for _, field := range s.RedactFields {
			if path == field {
				return redacted
			}
		}
		switch x := value.(type) {
		case map[string]any:
			out := make(map[string]any, len(x))
			for key, child := range x {
				outKey := key
				if audit {
					outKey = replaceSecrets(replace, key)
				}
				if sensitiveKey(key) {
					out[outKey] = redacted
					continue
				}
				next := key
				if path != "" {
					next = path + "." + key
				}
				out[outKey] = walk(child, next)
			}
			return out
		case []any:
			out := make([]any, len(x))
			for i, child := range x {
				out[i] = walk(child, path)
			}
			return out
		case string:
			text := replaceSecrets(replace, x)
			if s.RedactEmails {
				text = emailPattern.ReplaceAllString(text, "[redacted-email]")
			}
			return text
		case json.Number:
			if audit {
				if text := replaceSecrets(replace, string(x)); text != string(x) {
					return text
				}
			}
			return value
		default:
			return value
		}
	}
	return walk(data, "")
}
