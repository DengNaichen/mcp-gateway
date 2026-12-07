package argbind

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// IsReservedContextField reports whether key is any Gateway context field (_gw_ctx or _gw_ctx_*).
func IsReservedContextField(key string) bool {
	return key == "_gw_ctx" || strings.HasPrefix(key, "_gw_ctx_")
}

// CanonicalArgsHash computes the hex SHA-256 of canonical JSON of args after
// excluding reserved Gateway context fields (_gw_ctx / _gw_ctx_*) so Stable and
// Dev hooks coexisting on the same host (e.g. Cursor preToolUse) verify cleanly
// regardless of hook execution order.
func CanonicalArgsHash(args map[string]any, channelField string) (string, error) {
	return canonicalArgsHash(args, channelField, canonicalJSONNumber)
}

// ExactArgsHash canonicalizes wire JSON numbers without rounding to float64.
// Keep the legacy encoding for other callers with persisted bindings.
func ExactArgsHash(args map[string]any, channelField string) (string, error) {
	return canonicalArgsHash(args, channelField, exactJSONNumber)
}

func canonicalArgsHash(args map[string]any, channelField string, number func(string) (json.Number, error)) (string, error) {
	filtered := make(map[string]any, len(args))
	for k, v := range args {
		if IsReservedContextField(k) || (channelField != "" && k == channelField) {
			continue
		}
		norm, err := normalizeCanonicalValue(v, number)
		if err != nil {
			return "", err
		}
		filtered[k] = norm
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(filtered); err != nil {
		return "", fmt.Errorf("encode canonical args: %w", err)
	}
	canonical := bytes.TrimSuffix(buf.Bytes(), []byte{'\n'})
	sum := sha256.Sum256(canonical)
	return hex.EncodeToString(sum[:]), nil
}

func normalizeCanonicalValue(v any, number func(string) (json.Number, error)) (any, error) {
	switch x := v.(type) {
	case nil, bool, string:
		return x, nil
	case json.Number:
		return number(string(x))
	case int:
		return json.Number(strconv.FormatInt(int64(x), 10)), nil
	case int64:
		return json.Number(strconv.FormatInt(x, 10)), nil
	case int32:
		return json.Number(strconv.FormatInt(int64(x), 10)), nil
	case uint:
		return json.Number(strconv.FormatUint(uint64(x), 10)), nil
	case uint64:
		return json.Number(strconv.FormatUint(x, 10)), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, errors.New("non-finite float in JSON")
		}
		if x == 0 {
			return json.Number("0"), nil
		}
		if trunc := math.Trunc(x); trunc == x && x >= -9007199254740992 && x <= 9007199254740992 {
			return json.Number(strconv.FormatInt(int64(x), 10)), nil
		}
		return json.Number(strconv.FormatFloat(x, 'g', -1, 64)), nil
	case float32:
		return normalizeCanonicalValue(float64(x), number)
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, elem := range x {
			n, err := normalizeCanonicalValue(elem, number)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			n, err := normalizeCanonicalValue(elem, number)
			if err != nil {
				return nil, err
			}
			out[i] = n
		}
		return out, nil
	default:
		// Re-marshal arbitrary typed structs/slices via UseNumber so all Go types normalize identically.
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var generic any
		if err := dec.Decode(&generic); err != nil {
			return nil, err
		}
		return normalizeCanonicalValue(generic, number)
	}
}

func canonicalJSONNumber(raw string) (json.Number, error) {
	if i, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return json.Number(strconv.FormatInt(i, 10)), nil
	}
	if u, err := strconv.ParseUint(raw, 10, 64); err == nil {
		return json.Number(strconv.FormatUint(u, 10)), nil
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return "", fmt.Errorf("invalid JSON number %q", raw)
	}
	if f == 0 {
		return json.Number("0"), nil
	}
	if trunc := math.Trunc(f); trunc == f && f >= -9007199254740992 && f <= 9007199254740992 {
		return json.Number(strconv.FormatInt(int64(f), 10)), nil
	}
	return json.Number(strconv.FormatFloat(f, 'g', -1, 64)), nil
}

// Express the exact value as digits times a power of ten. Bound the exponent
// independently of the payload size and never expand it into a long string.
func exactJSONNumber(raw string) (json.Number, error) {
	if !json.Valid([]byte(raw)) {
		return "", errors.New("invalid JSON number")
	}
	sign := ""
	if strings.HasPrefix(raw, "-") {
		sign, raw = "-", raw[1:]
	}
	exponent := int64(0)
	if i := strings.IndexAny(raw, "eE"); i >= 0 {
		value, err := strconv.ParseInt(raw[i+1:], 10, 32)
		if err != nil {
			return "", errors.New("JSON number exponent is out of range")
		}
		exponent, raw = value, raw[:i]
	}
	integer, fraction, _ := strings.Cut(raw, ".")
	digits := strings.TrimLeft(integer+fraction, "0")
	if digits == "" {
		return "0", nil
	}
	trimmed := strings.TrimRight(digits, "0")
	exponent += int64(len(digits) - len(trimmed) - len(fraction))
	digits = trimmed
	point := int64(len(digits)) + exponent
	switch {
	case exponent >= 0 && point <= 20:
		return json.Number(sign + digits + strings.Repeat("0", int(exponent))), nil
	case exponent < 0 && point > 0 && point <= 6:
		return json.Number(sign + digits[:point] + "." + digits[point:]), nil
	case point <= 0 && point > -4:
		return json.Number(sign + "0." + strings.Repeat("0", int(-point)) + digits), nil
	}
	mantissa := digits[:1]
	if len(digits) > 1 {
		mantissa += "." + digits[1:]
	}
	power := strconv.FormatInt(point-1, 10)
	if point > 0 {
		power = "+" + power
	} else if len(power) == 2 {
		power = "-0" + power[1:]
	}
	return json.Number(sign + mantissa + "e" + power), nil
}
