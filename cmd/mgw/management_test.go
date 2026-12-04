package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

type exchange struct {
	method, path, body, reply string
	status                    int
}

func get(path, reply string) exchange { return exchange{method: "GET", path: path, reply: reply} }
func missingServer(id string) exchange {
	return exchange{method: "GET", path: "/servers/" + id, reply: `{"error":"not found","code":"server_not_found"}`, status: 404}
}
func send(method, path, body, reply string) exchange {
	return exchange{method: method, path: path, body: body, reply: reply}
}
func runHTTP(t *testing.T, ctx context.Context, args []string, input string, steps ...exchange) (string, string, error) {
	t.Helper()
	// Only one command owns this server. The channel also synchronizes request
	// inspection with the caller, including the cancellation cases.
	requests := make(chan exchange, len(steps))
	for _, s := range steps {
		requests <- s
	}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case step := <-requests:
			if r.Method != step.method || r.URL.RequestURI() != "/api"+step.path {
				t.Errorf("got %s %s, want %s /api%s", r.Method, r.URL.RequestURI(), step.method, step.path)
			}
			if step.body != "" {
				var want, got any
				if err := json.Unmarshal([]byte(step.body), &want); err != nil {
					t.Error(err)
				}
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				if !reflect.DeepEqual(got, want) {
					t.Errorf("wire body mismatch for %s: got %v, want %v", step.path, got, want)
				}
			}
			if step.status != 0 {
				w.WriteHeader(step.status)
			}
			fmt.Fprint(w, step.reply)
		default:
			t.Errorf("unexpected request: %s", r.URL.Path)
			http.Error(w, "unexpected request", 500)
		}
	}))
	defer host.Close()
	var out, stderr bytes.Buffer
	err := execute(ctx, append([]string{"-url", host.URL}, args...), strings.NewReader(input), &out, &stderr)
	if len(requests) != 0 {
		t.Errorf("%d requests missing (%v)", len(requests), err)
	}
	return out.String(), stderr.String(), err
}
func TestRegistryManagement(t *testing.T) {
	t.Setenv("TEST_KEY", "secret-input")
	tests := []struct {
		args        []string
		input, want string
		steps       []exchange
	}{
		{[]string{"status"}, "", `"unchecked": 1`, []exchange{get("/health", `{"version":"1"}`), get("/settings", `{"model":"router"}`), get("/servers", `{"items":[{"id":"s","enabled":true}]}`), get("/setup/status", `{"source_checks":{"s":{}}}`), get("/approvals?limit=500&status=pending", "[]")}},
		{[]string{"-o", "table", "server", "list"}, "", "READY", []exchange{get("/servers", `{"items":[{"id":"ready","enabled":true}]}`), get("/setup/status", `{"source_checks":{"ready":{"status":"success"}}}`)}},
		{[]string{"server", "disable", "s"}, "", "false", []exchange{send("PATCH", "/servers/s", `{"enabled":false}`, `{"id":"s","headers":{"Authorization":"secret-input"}}`)}},
		{[]string{"server", "patch", "s", "--enabled", "false", "--name", "new"}, "", "new", []exchange{send("PATCH", "/servers/s", `{"enabled":false,"name":"new"}`, `{"name":"new"}`)}},
		{[]string{"server", "cred", "set", "s", "KEY", "--stdin"}, " secret-input \n", "true", []exchange{send("PUT", "/servers/s/credentials", `{"values":{"KEY":"secret-input"}}`, "{}")}},
		{[]string{"server", "cred", "set", "s", "KEY", "--from-env", "TEST_KEY"}, "", "true", []exchange{send("PUT", "/servers/s/credentials", `{"values":{"KEY":"secret-input"}}`, "{}")}},
		{[]string{"server", "cred", "unset", "s", "KEY"}, "", "true", []exchange{send("PUT", "/servers/s/credentials", `{"values":{"KEY":""}}`, "{}")}},
		{[]string{"tool", "list", "--writable", "--enabled", "false", "--server", "s"}, "", "one two", []exchange{get("/tools?enabled=false&server_id=s", `{"items":[{"id":"t","description":"one\ntwo"},{"id":"hide","read_only":true}]}`)}},
		{[]string{"tool", "set", "t", "--read-only=false", "--tags", "a,b"}, "", "false", []exchange{send("PATCH", "/tools/t", `{"read_only":false,"tags":["a","b"]}`, "{}")}},
		{[]string{"model", "status"}, "", "local", []exchange{get("/model-profiles", `{"active_id":"local"}`), get("/settings", `{"key_configured":true}`)}},
		{[]string{"model", "ping", "--profile", "p", "--api-key-env", "TEST_KEY"}, "", "duration_ms", []exchange{get("/model-profiles", `{"items":[{"id":"p","model":"m","base_url":"http://model","max_tools":2,"timeout_seconds":12}]}`), send("POST", "/model/ping", `{"profile_id":"p","model":"m","base_url":"http://model","max_tools":2,"timeout_seconds":12,"api_key":"secret-input"}`, `{"model":"m","duration_ms":1}`)}},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			out, stderr, err := runHTTP(t, t.Context(), tc.args, tc.input, tc.steps...)
			if err != nil || !strings.Contains(strings.ToLower(out), strings.ToLower(tc.want)) || strings.Contains(out+stderr, "secret-input") {
				t.Fatalf("out=%s stderr=%s err=%v", out, stderr, err)
			}
		})
	}
}
func TestOAuth(t *testing.T) {
	for _, tc := range []struct {
		args        []string
		input, body string
		sync        bool
	}{
		{nil, "http://localhost/?code=one\n", `{"session_id":"sess","callback_url":"http://localhost/?code=one"}`, true},
		{[]string{"--no-sync"}, "\n", `{"session_id":"sess"}`, false},
		{[]string{"--no-sync"}, `{"code":"one","state":"two"}`, `{"session_id":"sess","code":"one","state":"two"}`, false},
	} {
		steps := []exchange{send("POST", "/servers/s/oauth/start", "", "{\"session_id\":\"sess\",\"authorization_url\":\"https://id/login?token=provider\",\"redirect_url\":\"http://localhost\"}"), send("POST", "/servers/s/oauth/complete", tc.body, `{"authorized":true,"server_id":"s"}`)}
		if tc.sync {
			steps = append(steps, send("POST", "/servers/s/sync", "{}", `{"imported":2}`))
		}
		out, stderr, err := runHTTP(t, t.Context(), append([]string{"server", "oauth", "login", "s"}, tc.args...), tc.input, steps...)
		if err != nil || !strings.Contains(stderr, "https://id/login") || !json.Valid([]byte(out)) || strings.Contains(out+stderr, "code=one") {
			t.Fatalf("out %s prompt %s err %v", out, stderr, err)
		}
	}
}
func TestSecretMistakes(t *testing.T) {
	for _, args := range [][]string{{"server", "cred", "set", "s", "KEY", "secret-input"}, {"model", "add", "--api-key=secret-input"}, {"-token", "secret-input", "status"}, {"server", "cred", "set", "s", "KEY", "--stdin", "--from-env", "TEST_KEY"}} {
		out, stderr, err := runHTTP(t, t.Context(), args, "")
		if err == nil || strings.Contains(out+stderr+err.Error(), "secret-input") {
			t.Fatalf("unexpected result %q %q %v", out, stderr, err)
		}
	}
	out, stderr, err := runHTTP(t, t.Context(), []string{"server", "cred", "set", "s", "KEY"}, "secret-input", exchange{method: "PUT", path: "/servers/s/credentials", reply: `{"error":"bad secret-input"}`, status: 400})
	if err == nil || strings.Contains(out+stderr+err.Error(), "secret-input") {
		t.Fatal("server error disclosed credential")
	}
}
func TestUnauthorizedStatus(t *testing.T) {
	deny := func(path string) exchange {
		return exchange{method: "GET", path: path, reply: `{"error":"restricted"}`, status: 403}
	}
	out, _, err := runHTTP(t, t.Context(), []string{"status"}, "", get("/health", `{"version":"1.2.3"}`), deny("/settings"), deny("/servers"), deny("/approvals?limit=500&status=pending"))
	if err != nil || !strings.Contains(out, `"version": "1.2.3"`) || !strings.Contains(out, `"pending_approvals": null`) {
		t.Fatalf("%s %v", out, err)
	}
}
func TestManagementHelp(t *testing.T) {
	for _, group := range []string{"", "server", "tool", "model", "scope", "policy", "skill", "approval", "events", "traces", "maintenance", "plugin"} {
		args := []string{"--help"}
		if group != "" {
			args = append([]string{group}, args...)
		}
		var out bytes.Buffer
		if err := execute(t.Context(), args, strings.NewReader(""), &out, io.Discard); err != nil || !strings.Contains(out.String(), group) {
			t.Fatalf("%s help: %s %v", group, out.String(), err)
		}
	}
}

func TestOpenAPIImport(t *testing.T) {
	missing := get("/servers/s", "{}")
	missing.status = 404
	out, _, err := runHTTP(t, t.Context(), []string{"server", "import-openapi", "--server-id", "s", "--spec", "-"}, "openapi: 3.1.0", missing,
		send("POST", "/servers/openapi", `{"server":{"id":"s","name":"s","kind":"http","endpoint":"","description":"","enabled":true},"spec":"openapi: 3.1.0"}`, `{"imported":3,"endpoint":"https://api.example.com/v2"}`))
	if err != nil || !strings.Contains(out, `"imported": 3`) || !strings.Contains(out, `"endpoint": "https://api.example.com/v2"`) {
		t.Fatalf("import %s %v", out, err)
	}
	server := `{"id":"s","name":"existing","kind":"","endpoint":"http://test.invalid","description":"","enabled":false,"headers":{"Auth":"${TOKEN}"}}`
	_, _, err = runHTTP(t, t.Context(), []string{"server", "import-openapi", "--server-id", "s", "--spec", "https://test.invalid/doc"}, "", get("/servers/s", server),
		send("POST", "/servers/openapi", `{"server":`+server+`,"spec_url":"https://test.invalid/doc"}`, "{}"))
	if err != nil {
		t.Fatal(err)
	}
	out, _, err = runHTTP(t, t.Context(), strings.Fields("server import-openapi --server-id s --spec -"), "openapi: 3.1.0", missing,
		send("POST", "/servers/openapi", "", `{"imported":2}`), get("/servers/s", `{"endpoint":"https://api.example.com/legacy"}`))
	if err != nil || !strings.Contains(out, `"endpoint": "https://api.example.com/legacy"`) {
		t.Fatalf("older gateway: %s %v", out, err)
	}
}

func TestRegistryAndModelWrites(t *testing.T) {
	const profile = `{"id":"m","base_url":"http://m","model":"v2","max_tools":7,"timeout_seconds":8,"active":false,"key_configured":false,"skip_ping":true,"keep_active":true}`
	for _, tc := range []struct {
		cmd, input string
		steps      []exchange
	}{
		{"server add --id s --kind mcp --transport stdio --command echo --args one,two", "", []exchange{missingServer("s"), send("PUT", "/servers", `{"id":"s","name":"s","kind":"mcp","description":"","endpoint":"","transport":"stdio","enabled":true,"command":"echo","args":["one","two"]}`, "{}")}},
		{"server save -f -", `{"id":"s","enabled":false}`, []exchange{missingServer("s"), send("PUT", "/servers", `{"id":"s","name":"","kind":"","endpoint":"","description":"","enabled":false}`, "{}")}},
		{"server patch s -f -", `{"env":{}}`, []exchange{send("PATCH", "/servers/s", `{"env":{}}`, "{}")}},
		{"server enable s", "", []exchange{send("PATCH", "/servers/s", `{"enabled":true}`, "{}")}},
		{"server rm s", "", []exchange{send("DELETE", "/servers/s", "", "{}")}},
		{"server sync s", "", []exchange{send("POST", "/servers/s/sync", "{}", `{"imported":2}`)}},
		{"server cred list s", "", []exchange{get("/servers/s/credentials", `{"credentials":[{"name":"TEST_KEY"}]}`)}},
		{"server show s", "", []exchange{get("/servers/s", `{"id":"s"}`), get("/servers/s/credentials", "{}"), get("/servers/s/tools", `{"items":[{}]}`)}},
		{"server oauth clear s", "", []exchange{send("DELETE", "/servers/s/oauth", "", "{}")}},
		{"tool enable t", "", []exchange{send("PATCH", "/tools/t", `{"enabled":true}`, "{}")}},
		{"tool disable t", "", []exchange{send("PATCH", "/tools/t", `{"enabled":false}`, "{}")}},
		{"tool rm t", "", []exchange{send("DELETE", "/tools/t", "", "{}")}},
		{"model list", "", []exchange{get("/model-profiles", `{"active_id":"m","items":[]}`)}},
		{"model use m", "", []exchange{send("POST", "/model-profiles/m/activate", "", "{}")}},
		{"model rm m", "", []exchange{send("DELETE", "/model-profiles/m", "", "{}")}},
		{"model add --name m --base-url http://m --model v2 --max-tools 7 --timeout 8 --skip-ping --keep-active --api-key-stdin", "test-only\n", []exchange{send("PUT", "/model-profiles", strings.TrimSuffix(profile, "}")+`,"api_key":"test-only"}`, "{}")}},
		{"model set --id m --model v2 --skip-ping --keep-active", "", []exchange{get("/model-profiles", `{"items":[{"id":"m","model":"v1","base_url":"http://m","max_tools":7,"timeout_seconds":8}]}`), send("PUT", "/model-profiles", profile, "{}")}},
		{"scope show", "", []exchange{get("/scopes", `{"rules":[]}`)}},
		{"scope snippet codex", "", []exchange{get("/scopes/snippets?agent=codex", `{"snippet":"config"}`)}},
		{"scope repo rm r", "", []exchange{send("DELETE", "/scopes/repositories/r", "", "{}")}},
		{"policy list", "", []exchange{get("/policies", "{}")}},
		{"policy rm p", "", []exchange{send("DELETE", "/policies/rules/p", "", "{}")}},
		{"skill list", "", []exchange{get("/skills", "[]")}},
		{"skill rm s", "", []exchange{send("DELETE", "/skills/s", "", "{}")}},
		{"approval approve a", "", []exchange{send("POST", "/approvals/a/approve", "{}", "{}")}},
		{"approval show a", "", []exchange{get("/approvals/a", `{"id":"a"}`)}},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			out, stderr, err := runHTTP(t, t.Context(), strings.Fields(tc.cmd), tc.input, tc.steps...)
			if err != nil || !json.Valid([]byte(out)) || strings.Contains(out+stderr, "test-only") {
				t.Fatalf("%s %s %v", out, stderr, err)
			}
		})
	}
}

func TestConfigurationRejectsLiteralCredentials(t *testing.T) {
	for _, tc := range []struct{ cmd, input string }{
		{"model add --base-url https://model.invalid/v1?api_key=secret-input", ""},
		{"server add --id s --endpoint https://u:secret-input@server.invalid", ""},
		{"server add --id s --args --token,secret-input", ""},
		{"server save -f -", `{"headers":{"Authorization":"Bearer secret-input"}}`},
		{"server patch s -f -", `{"env":{"KEY":"secret-input"}}`},
		{"server patch s -f -", `{"env":{"KEY":"${KEY} secret-input"}}`},
		{"server save -f -", `{"headers":{"Authorization":"Bearer secret-input ${UNUSED}"}}`},
	} {
		out, prompt, err := runHTTP(t, t.Context(), strings.Fields(tc.cmd), tc.input)
		if err == nil || strings.Contains(out+prompt+err.Error(), "secret-input") {
			t.Fatalf("unexpected result: %s %s %v", out, prompt, err)
		}
	}
}

// A save that moves the upstream target warns on stderr before the write and
// names the cleared credentials after it; stdout stays the server JSON and no
// credential value is ever printed.
func TestTargetChangeWarnsOnStderr(t *testing.T) {
	const current = `{"id":"s","name":"S","kind":"http","endpoint":"https://old.example.com","enabled":true,"headers":{"Authorization":"Bearer ${TOKEN}"}}`
	for _, tc := range []struct {
		cmd, input string
		steps      []exchange
		warn       bool
	}{
		{"server patch s --endpoint https://new.example.com", "", []exchange{get("/servers/s", current),
			send("PATCH", "/servers/s", `{"endpoint":"https://new.example.com"}`, `{"id":"s","endpoint":"https://new.example.com","cleared_credentials":["TOKEN"]}`)}, true},
		{"server patch s -f -", `{"endpoint":"https://new.example.com","credentials":{"TOKEN":"test-only-secret"}}`, []exchange{get("/servers/s", current),
			send("PATCH", "/servers/s", `{"endpoint":"https://new.example.com","credentials":{"TOKEN":"test-only-secret"}}`, `{"id":"s","endpoint":"https://new.example.com"}`)}, true},
		{"server patch s --endpoint https://old.example.com", "", []exchange{get("/servers/s", current),
			send("PATCH", "/servers/s", `{"endpoint":"https://old.example.com"}`, `{"id":"s"}`)}, false},
		{"server save -f -", `{"id":"s","name":"S","kind":"http","transport":"http","endpoint":"https://old.example.com","enabled":true}`, []exchange{get("/servers/s", current),
			send("PUT", "/servers", "", `{"id":"s","cleared_credentials":["TOKEN"],"oauth_cleared":true}`)}, true},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			out, stderr, err := runHTTP(t, t.Context(), strings.Fields(tc.cmd), tc.input, tc.steps...)
			if err != nil || !json.Valid([]byte(out)) || strings.Contains(out+stderr, "test-only") {
				t.Fatalf("out=%s stderr=%s err=%v", out, stderr, err)
			}
			if strings.Contains(stderr, "warning: this changes the upstream target") != tc.warn || strings.Contains(out, "warning") {
				t.Fatalf("warning on stderr=%v, want %v: %s", !tc.warn, tc.warn, stderr)
			}
			if strings.Contains(tc.steps[len(tc.steps)-1].reply, "cleared_credentials") && !strings.Contains(stderr, "cleared saved credentials of s: TOKEN") {
				t.Fatalf("cleared names not reported: %s", stderr)
			}
		})
	}
	// Credentials are never accepted as flags.
	if _, _, err := runHTTP(t, t.Context(), []string{"server", "patch", "s", "--credentials", "TOKEN=test-only-secret"}, ""); err == nil || strings.Contains(err.Error(), "test-only") {
		t.Fatalf("credential flag accepted: %v", err)
	}
}
