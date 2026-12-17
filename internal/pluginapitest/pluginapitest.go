// Package pluginapitest snapshots the app-to-plugin contract per plugin API
// level. Plugin releases are built from main and offered to every app whose
// pluginApi range covers their level, so any change to a surface a plugin can
// rely on must raise the level; these snapshots make that change visible.
//
// Snapshots live in plugins/contract/level-<N>/<surface>.json. The snapshot
// for the current level is compared on every test run; a missing snapshot is
// recorded with PLUGIN_CONTRACT_UPDATE=1, and an existing one is never
// overwritten.
package pluginapitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

// UpdateEnv records snapshots that do not exist yet for the current level.
const UpdateEnv = "PLUGIN_CONTRACT_UPDATE"

// Dir returns the snapshot directory for level.
func Dir(level int) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "plugins", "contract", fmt.Sprintf("level-%d", level))
}

// Check compares got, encoded as indented JSON, with the snapshot of surface
// recorded for the app's current plugin API level.
func Check(t testing.TB, surface string, got any) {
	t.Helper()
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("encode plugin contract %s: %v", surface, err)
	}
	data = append(data, '\n')
	api := buildinfo.PluginAPIRange()
	path := filepath.Join(Dir(api.Level), surface+".json")
	want, err := os.ReadFile(path) //nolint:gosec // G304: path is built from the test's own source location
	switch {
	case os.IsNotExist(err) && os.Getenv(UpdateEnv) == "1":
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G301: checked-in snapshot directory
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec // G306: checked-in snapshot file
			t.Fatal(err)
		}
		t.Logf("recorded plugin contract snapshot %s", path)
	case os.IsNotExist(err):
		t.Fatalf("no plugin contract snapshot %s for pluginApi.level %d; record it with\n  %s=1 go test ./... -run PluginContract", surface, api.Level, UpdateEnv)
	case err != nil:
		t.Fatal(err)
	case !bytes.Equal(bytes.ReplaceAll(want, []byte("\r\n"), []byte("\n")), data):
		t.Fatalf(`the plugin contract surface %q changed, but pluginApi.level is still %d.

Plugins are released from main and offered to every app that serves their
level, so a plugin built after this change could start relying on it and
break on an app that does not have it. In the same change:

  1. Raise pluginApi.level in internal/buildinfo/profiles.json to %d.
  2. If this app no longer serves plugins built for older levels (a removed
     or renamed field, tool, flag or endpoint), also raise pluginApi.minLevel.
  3. Record the new level: %s=1 go test ./... -run PluginContract

Recorded snapshots are the compatibility history and stay unchanged. Only if
no plugin-v* release has shipped level %d yet, or the change cannot affect any
plugin, delete %s and record it again instead.

got:
%s`, surface, api.Level, api.Level+1, UpdateEnv, api.Level, path, data)
	}
}

// StripDescriptions removes prose "description" strings from a decoded JSON
// value, keeping properties that happen to be named "description": wording
// changes do not affect plugin compatibility.
func StripDescriptions(v any) any { return stripDescriptions(v, false) }

func stripDescriptions(v any, propertyNames bool) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, item := range v {
			if _, prose := item.(string); k == "description" && prose && !propertyNames {
				continue
			}
			out[k] = stripDescriptions(item, k == "properties" && !propertyNames)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = stripDescriptions(item, false)
		}
		return out
	}
	return v
}

// JSONValue round-trips v through JSON so it can be normalized and compared
// independently of Go types.
func JSONValue(t testing.TB, v any) any {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// Shape describes the JSON encoding of t: field names, omitempty and nested
// shapes. It captures the structure a plugin parses, not Go-only details.
func Shape(t reflect.Type) any {
	return shape(t, map[reflect.Type]bool{})
}

func shape(t reflect.Type, seen map[reflect.Type]bool) any {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == reflect.TypeFor[json.RawMessage]() {
		return "json"
	}
	switch t.Kind() {
	case reflect.Struct:
		if seen[t] {
			return "recursive " + t.Name()
		}
		seen[t] = true
		defer delete(seen, t)
		fields := map[string]any{}
		for i := range t.NumField() {
			f := t.Field(i)
			if !f.IsExported() {
				continue
			}
			name, opts, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				continue
			}
			if name == "" {
				if f.Anonymous {
					if inner, ok := shape(f.Type, seen).(map[string]any); ok {
						maps.Copy(fields, inner)
						continue
					}
				}
				name = f.Name
			}
			if strings.Contains(","+opts+",", ",omitempty,") || strings.Contains(","+opts+",", ",omitzero,") {
				name += "?"
			}
			fields[name] = shape(f.Type, seen)
		}
		return fields
	case reflect.Slice, reflect.Array:
		if t.Elem().Kind() == reflect.Uint8 {
			return "bytes"
		}
		return []any{shape(t.Elem(), seen)}
	case reflect.Map:
		return map[string]any{"map[" + t.Key().Kind().String() + "]": shape(t.Elem(), seen)}
	case reflect.Interface:
		return "any"
	}
	return t.Kind().String()
}
