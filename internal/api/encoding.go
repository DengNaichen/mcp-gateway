package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

func respond(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		slog.Debug("write http response", "error", err)
	}
}

// noStore marks the response to an administrator-only read. The body is
// configuration for this caller alone, so no cache may store it and answer
// another caller from it.
func noStore(w http.ResponseWriter) http.ResponseWriter {
	w.Header().Set("Cache-Control", "no-store")
	return w
}

func decodeRaw(w http.ResponseWriter, r *http.Request, out any) ([]byte, error) {
	return decodeRawLimit(w, r, out, 1<<20)
}

func decodeRawLimit(w http.ResponseWriter, r *http.Request, out any, limit int64) ([]byte, error) {
	return decodeBody(w, r, out, limit, false, false)
}

// decodeOptional is decode for actions whose body has only optional fields:
// an empty body means the zero value, so the action needs no "{}".
func decodeOptional(w http.ResponseWriter, r *http.Request, out any) error {
	_, err := decodeBody(w, r, out, 1<<20, false, true)
	return err
}

// decodeStrictOptional is decodeStrict for a body that may be empty: an absent
// body keeps every default, a present one must name only documented fields.
func decodeStrictOptional(w http.ResponseWriter, r *http.Request, out any) error {
	_, err := decodeBody(w, r, out, 1<<20, true, true)
	return err
}

// decodeStrict is decode for partial updates. The body must be a JSON object
// whose members are exactly the documented field names: a misspelled or
// differently cased field is rejected instead of being ignored or matched
// loosely, so it cannot silently leave a value unchanged or change another. A
// member that is null reads as omitted.
func decodeStrict(w http.ResponseWriter, r *http.Request, out any) error {
	_, err := decodeStrictRaw(w, r, out)
	return err
}

func decodeStrictRaw(w http.ResponseWriter, r *http.Request, out any) ([]byte, error) {
	return decodeBody(w, r, out, 1<<20, true, false)
}

// requireExactFields rejects a body that is not an object and a member name
// that is not exactly a JSON field of out. encoding/json alone accepts a
// top-level null as "no change" and matches field names case-insensitively.
func requireExactFields(raw []byte, out any) error {
	var members map[string]json.RawMessage
	if err := json.Unmarshal(raw, &members); err != nil || members == nil {
		return invalid("请求必须是一个 JSON 对象")
	}
	fields := map[string]bool{}
	jsonFieldNames(reflect.TypeOf(out), fields)
	for _, name := range slices.Sorted(maps.Keys(members)) {
		if !fields[name] {
			return invalid("请求包含未知字段 " + strconv.Quote(name))
		}
	}
	return nil
}

func jsonFieldNames(t reflect.Type, names map[string]bool) {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() != reflect.Struct {
		return
	}
	for i := range t.NumField() {
		field := t.Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		switch {
		case name == "-":
		case name == "" && field.Anonymous:
			jsonFieldNames(field.Type, names)
		case !field.IsExported():
		case name == "":
			names[field.Name] = true
		default:
			names[name] = true
		}
	}
}

func decodeBody(w http.ResponseWriter, r *http.Request, out any, limit int64, strict, optional bool) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, problem(400, "请求过大或无法读取", err)
	}
	if optional && len(bytes.TrimSpace(raw)) == 0 {
		return raw, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(out); err != nil {
		if field, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); strict && unknown {
			return raw, invalid("请求包含未知字段 " + field)
		}
		return raw, problem(400, "请求不是有效的 JSON", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return raw, invalid("请求必须只有一个 JSON 对象")
	}
	if strict {
		if err := requireExactFields(raw, out); err != nil {
			return raw, err
		}
	}
	return raw, nil
}

func decode(w http.ResponseWriter, r *http.Request, out any) error {
	_, err := decodeRaw(w, r, out)
	return err
}

// JSON decoder errors can contain caller-supplied field names or values.
// OAuth requests may carry authorization codes even in malformed payloads.
func decodeOAuth[T any](w http.ResponseWriter, r *http.Request, out *T, optional bool) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil || out == nil {
		if optional && errors.Is(err, io.EOF) {
			return nil
		}
		return invalid("OAuth 请求正文无效")
	}
	if err := dec.Decode(new(json.RawMessage)); !errors.Is(err, io.EOF) {
		return invalid("OAuth 请求必须只有一个 JSON 对象")
	}
	return nil
}
