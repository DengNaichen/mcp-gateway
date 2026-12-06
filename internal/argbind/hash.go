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
	filtered := make(map[string]any, len(args))
	for k, v := range args {
		if IsReservedContextField(k) || (channelField != "" && k == channelField) {
			continue
		}
		norm, err := normalizeCanonicalValue(v)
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

func normalizeCanonicalValue(v any) (any, error) {
	switch x := v.(type) {
	case nil, bool, string:
		return x, nil
	case json.Number:
		return canonicalJSONNumber(string(x))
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
		return normalizeCanonicalValue(float64(x))
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, elem := range x {
			n, err := normalizeCanonicalValue(elem)
			if err != nil {
				return nil, err
			}
			out[k] = n
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			n, err := normalizeCanonicalValue(elem)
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
		return normalizeCanonicalValue(generic)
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
