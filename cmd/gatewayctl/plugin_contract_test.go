package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"gatewaylab/internal/pluginapitest"
)

// pluginCommands are the gatewayctl commands plugin skills and rules may use.
// Using another command from a plugin makes it part of the plugin contract.
var pluginCommands = []string{"list", "search", "schema", "call"}

// pluginInvocations exercise every plugin command and global flag a plugin can
// pass; the requests they send are the observable contract.
var pluginInvocations = [][]string{
	{"list"},
	{"-demo", "list"},
	{"search", "inspect", "recent error logs"},
	{"-context", "billing service", "search", "error logs"},
	{"schema", "observability.search_error_logs"},
	{"-args", `{"service":"billing","minutes":10}`, "-fields", "logs.timestamp,logs.message", "call", "observability.search_error_logs"},
	{"call", "--approval", "approval-1", "observability.search_error_logs"},
	{"-agent", "claude", "-o", "table", "list"},
}

var globalFlagLine = regexp.MustCompile(`^  -(\S+)(?: (\S+))?$`)

// globalFlags reads gatewayctl's global flags from its help output.
func globalFlags(t *testing.T) map[string]string {
	t.Helper()
	var help bytes.Buffer
	if err := execute(context.Background(), []string{"--help"}, strings.NewReader(""), &help, io.Discard); err != nil {
		t.Fatal(err)
	}
	flags := map[string]string{}
	scanner := bufio.NewScanner(&help)
	for scanner.Scan() {
		if m := globalFlagLine.FindStringSubmatch(scanner.Text()); m != nil {
			flags[m[1]] = cmp.Or(m[2], "bool")
		}
	}
	if len(flags) == 0 {
		t.Fatal("no global flags found in gatewayctl --help")
	}
	return flags
}

// TestPluginContractGatewayctl snapshots the gatewayctl surface plugin skills
// document: global flags, the plugin commands and the requests they send.
func TestPluginContractGatewayctl(t *testing.T) {
	type recorded struct {
		Method string              `json:"method"`
		Path   string              `json:"path"`
		Query  map[string][]string `json:"query,omitempty"`
		Body   any                 `json:"body,omitempty"`
	}
	var got []recorded
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body any
		_ = json.Unmarshal(raw, &body)
		got = append(got, recorded{r.Method, r.URL.Path, r.URL.Query(), body})
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{}`)
	}))
	defer server.Close()

	requests := map[string]any{}
	for _, args := range pluginInvocations {
		got = nil
		full := append([]string{"-url", server.URL, "-scope", "off"}, args...)
		if err := execute(context.Background(), full, strings.NewReader(""), io.Discard, io.Discard); err != nil {
			t.Fatalf("gatewayctl %s: %v", strings.Join(args, " "), err)
		}
		requests["gatewayctl "+strings.Join(args, " ")] = got
	}
	pluginapitest.Check(t, "gatewayctl", map[string]any{
		"global_flags": globalFlags(t),
		"commands":     pluginCommands,
		"requests":     requests,
	})
}

// TestPluginDocsUseContractCommands keeps plugin assets within the gatewayctl
// surface that TestPluginContractGatewayctl snapshots.
func TestPluginDocsUseContractCommands(t *testing.T) {
	flags := globalFlags(t)
	root := filepath.Join("..", "..", "plugins")
	lines := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if ext := filepath.Ext(path); ext != ".md" && ext != ".mdc" {
			return nil
		}
		raw, err := os.ReadFile(path) //nolint:gosec // G304: walking the repository's plugin assets
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			fields := shellFields(strings.TrimSpace(line))
			if len(fields) < 2 || fields[0] != "gatewayctl" {
				continue
			}
			lines++
			command := ""
			for i := 1; i < len(fields); i++ {
				if !strings.HasPrefix(fields[i], "-") {
					command = fields[i]
					break
				}
				name, _, hasValue := strings.Cut(strings.TrimLeft(fields[i], "-"), "=")
				kind, ok := flags[name]
				if !ok {
					t.Errorf("%s: gatewayctl flag %s is not a global flag", path, fields[i])
				} else if kind != "bool" && !hasValue {
					i++
				}
			}
			if !slices.Contains(pluginCommands, command) {
				t.Errorf("%s: %q uses gatewayctl command %q outside the plugin contract %v; "+
					"add it to pluginCommands and pluginInvocations (this changes the plugin contract)", path, line, command, pluginCommands)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if lines == 0 {
		t.Fatal("found no gatewayctl invocations in plugin assets")
	}
}

// shellFields splits a documented command line, honoring single and double quotes.
func shellFields(line string) []string {
	var fields []string
	var cur strings.Builder
	var quote rune
	inField := false
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inField = r, true
		case r == ' ' || r == '\t':
			if inField {
				fields = append(fields, cur.String())
				cur.Reset()
				inField = false
			}
		default:
			cur.WriteRune(r)
			inField = true
		}
	}
	if inField {
		fields = append(fields, cur.String())
	}
	return fields
}
