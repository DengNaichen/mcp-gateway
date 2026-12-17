package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func hookOutput(t *testing.T, input string, args ...string) string {
	t.Helper()
	var out, stderr bytes.Buffer
	if code := runCLI(args, strings.NewReader(input), &out, &stderr); code != 0 {
		t.Fatalf("%v exited %d: %s", args, code, &stderr)
	}
	return out.String()
}

func lifecycleData(t *testing.T) (string, []byte) {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	dir := t.TempDir()
	key, err := workspace.EnsureScopeKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, key
}

func TestHostLifecycle(t *testing.T) {
	for _, tc := range []struct{ host, start, prompt, sidKey, roots, noop string }{
		{"claude", "SessionStart", "UserPromptSubmit", "session_id", "", ""},
		{"codex", "SessionStart", "UserPromptSubmit", "sessionId", "", ""},
		{"cursor", "sessionStart", "", "conversation_id", "workspace_roots", "{}\n"},
		{"antigravity", "SessionStart", "PreInvocation", "conversationId", "workspacePaths", "{}\n"},
	} {
		t.Run(tc.host, func(t *testing.T) {
			data, key := lifecycleData(t)
			cwd := t.TempDir()
			hash, _ := argbind.CanonicalArgsHash(nil, workspace.CurrentContextField())
			catalog := apitypes.ServiceCatalog{RepoName: "repo", ETag: "first", Services: []apitypes.ServiceSummary{
				{ID: "logs", Description: "Read\n logs", AccessMode: "ro"},
			}}
			seen := make(map[string]bool)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != "GET" || r.URL.RequestURI() != "/api/catalog/services?agent="+tc.host {
					t.Errorf("unexpected request %s %s", r.Method, r.URL)
				}
				claims, err := workspace.VerifyToken(key, r.Header.Get("X-Gateway-Scope"), workspace.VerifyParams{
					URLAgent: tc.host, AllowedOps: []string{"catalog_services"}, ArgsHash: hash,
				}, time.Now())
				if err != nil || claims.Cwd != cwd || claims.SID != "session" || claims.InstallationID != "installation" || seen[claims.JTI] {
					t.Errorf("invalid or reused scope claims: %+v, %v", claims, err)
				}
				seen[claims.JTI] = true
				_ = json.NewEncoder(w).Encode(catalog)
			}))
			defer server.Close()
			call := func(name string) string {
				event := map[string]any{tc.sidKey: "session"}
				if tc.roots == "" {
					event["cwd"] = cwd
				} else {
					event[tc.roots] = []string{cwd}
				}
				key := "hook_event_name"
				if tc.host == "antigravity" {
					key = "hookEventName"
				}
				event[key] = name
				input, _ := json.Marshal(event)
				return hookOutput(t, string(input), tc.host, "--data", data, "--url", server.URL, "--installation", "installation")
			}
			check := func(name string, updated bool) {
				t.Helper()
				msg := formatCatalog(catalog, updated)
				var want any
				switch tc.host {
				case "cursor":
					want = map[string]any{"additional_context": msg}
				case "antigravity":
					want = map[string]any{"injectSteps": []any{map[string]any{"systemMessage": map[string]any{"systemMessage": msg}}}}
				default:
					want = map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": name, "additionalContext": msg}}
				}
				var got any
				out := call(name)
				if err := json.Unmarshal([]byte(out), &got); err != nil || !reflect.DeepEqual(got, want) {
					t.Fatalf("%s: got %s, want %v", name, out, want)
				}
			}
			check(tc.start, false)
			if tc.prompt == "" {
				return
			}
			if got := call(tc.prompt); got != tc.noop {
				t.Fatalf("unchanged: %q", got)
			}
			catalog.ETag = "updated"
			catalog.Services[0].AccessMode = "rw"
			check(tc.prompt, true)
			catalog.ETag, catalog.Services = "empty", []apitypes.ServiceSummary{}
			check(tc.prompt, true)
			catalog.ETag = "empty again"
			if got := call(tc.prompt); got != tc.noop {
				t.Fatalf("empty to empty: %q", got)
			}
			// W4: revocation detected on a resumed/compacted SessionStart emits the empty notice.
			catalog.ETag = "restored"
			catalog.Services = []apitypes.ServiceSummary{{ID: "logs", Description: "Read logs", AccessMode: "ro"}}
			check(tc.start, false)
			catalog.ETag, catalog.Services = "revoked-at-start", []apitypes.ServiceSummary{}
			check(tc.start, false)
		})
	}
}

func TestContextSnapshotsAndResume(t *testing.T) {
	data, _ := lifecycleData(t)
	body := `{"repo_name":"repo","repo_key":"*","etag":"1","services":[{"id":"logs","access_mode":"ro"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body)
	}))
	defer server.Close()
	args := []string{"context", "--agent", "pi", "--cwd", data, "--url", server.URL + "/mcp?agent=pi", "--data", data}
	const failNoop = "{\"ok\":false,\"changed\":false,\"service_count\":0}\n"
	if got := hookOutput(t, "", append(args, "--event", "prompt")...); got != failNoop {
		t.Fatalf("missing session: %q", got)
	}
	args = append(args, "--sid", "session")
	for _, event := range []string{"", "snapshot", "prompt", "session_start", "snapshot"} {
		callArgs := args
		if event != "" {
			callArgs = append(callArgs, "--event", event)
		}
		var ctx serviceContext
		out := hookOutput(t, "", callArgs...)
		if json.Unmarshal([]byte(out), &ctx) != nil || !ctx.OK || !ctx.Changed || ctx.ETag != "1" || ctx.RepoName != "repo" || ctx.ServiceCount != 1 ||
			!strings.Contains(ctx.Text, "Available MCP Gateway services for this repository (repo (default policy)):\n- logs (ro): logs") {
			t.Fatalf("%s: %s", event, out)
		}
		if event == "prompt" {
			var dup serviceContext
			dupOut := hookOutput(t, "", callArgs...)
			if json.Unmarshal([]byte(dupOut), &dup) != nil || !dup.OK || dup.Changed || dup.Text != "" {
				t.Fatalf("duplicate prompt after resume: %q", dupOut)
			}
		}
	}
	// W3: authoritative empty snapshot reports ok=true so Pi can distinguish 0 services from failure.
	body = `{"repo_name":"repo","etag":"empty","services":[]}`
	var emptyCtx serviceContext
	emptyOut := hookOutput(t, "", append(args, "--event", "snapshot")...)
	if json.Unmarshal([]byte(emptyOut), &emptyCtx) != nil || !emptyCtx.OK || emptyCtx.Changed || emptyCtx.ServiceCount != 0 || emptyCtx.ETag != "empty" {
		t.Fatalf("authoritative empty snapshot: %q", emptyOut)
	}
}

func TestLifecycleFailOpen(t *testing.T) {
	data, _ := lifecycleData(t)
	const valid = `{"etag":"version","services":[{"id":"visible","access_mode":"rw"}]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.Split(r.URL.Path, "/")[1] {
		case "slow":
			<-r.Context().Done()
			return
		case "error":
			w.WriteHeader(500)
		case "partial":
			w.WriteHeader(206)
		case "redirect":
			http.Redirect(w, r, "/valid", http.StatusFound)
			return
		case "malformed":
			_, _ = io.WriteString(w, "{")
			return
		case "empty":
			_, _ = io.WriteString(w, `{"etag":"empty","services":[]}`)
			return
		}
		_, _ = io.WriteString(w, valid)
	}))
	defer server.Close()
	for _, tc := range []struct{ path, dir, input string }{
		{"valid", t.TempDir(), `{"cwd":"/repo"}`},
		{"valid", data, "{"}, {"valid", data, `{"cwd":"relative"}`},
		{"valid", data, `{"workspacePaths":["/a","/b"]}`},
		{"slow", data, `{"cwd":"/repo"}`}, {"error", data, `{"cwd":"/repo"}`},
		{"partial", data, `{"cwd":"/repo"}`}, {"redirect", data, `{"cwd":"/repo"}`},
		{"malformed", data, `{"cwd":"/repo"}`}, {"empty", data, `{"cwd":"/repo"}`},
	} {
		start := time.Now()
		got := hookOutput(t, tc.input, "antigravity", "--event", "SessionStart", "--data", tc.dir, "--url", server.URL+"/"+tc.path)
		if got != "{}\n" || time.Since(start) > 1500*time.Millisecond {
			t.Fatalf("%+v: got %q after %v", tc, got, time.Since(start))
		}
	}
	server.Close()
	for _, event := range []string{"SessionStart", "PreInvocation"} {
		if got := hookOutput(t, `{"cwd":"/repo","conversationId":"session"}`, "antigravity", "--event", event, "--data", data, "--url", server.URL); got != "{}\n" {
			t.Fatalf("offline %s: %q", event, got)
		}
	}
	if got := hookOutput(t, "", "context", "--agent", "pi", "--cwd", data, "--url", server.URL, "--data", data); got != "{\"ok\":false,\"changed\":false,\"service_count\":0}\n" {
		t.Fatalf("offline snapshot: %q", got)
	}
}

func TestPromptSuppressesWhenCacheUnavailable(t *testing.T) {
	data, _ := lifecycleData(t)
	// Pre-create the cache dir with permissive mode 0755 so recordSessionCatalog rejects it.
	cacheDir := filepath.Dir(sessionCachePath(buildinfo.Current(), "claude", "session"))
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(cacheDir, 0o755); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"repo_name":"repo","etag":"v1","services":[{"id":"logs","access_mode":"ro"}]}`)
	}))
	defer server.Close()
	input := fmt.Sprintf(`{"hook_event_name":"UserPromptSubmit","cwd":%q,"session_id":"session"}`, data)
	for range 2 {
		if got := hookOutput(t, input, "claude", "--data", data, "--url", server.URL); got != "" {
			t.Fatalf("unusable cache re-injected on prompt: %q", got)
		}
	}
}

func TestSessionCacheExpiryPruningAndChannels(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", t.TempDir())
	identity := buildinfo.Current()
	record := func(sid string) (cacheEntry, bool) {
		return recordSessionCatalog(identity, "pi", sid, cacheEntry{ETag: "version", NonEmpty: true})
	}
	path := sessionCachePath(identity, "pi", "session")
	if _, ok := record("session"); !ok {
		t.Fatal("first record failed")
	}
	// Backdate slightly inside TTL and confirm a cache hit refreshes mtime.
	older := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(path, older, older); err != nil {
		t.Fatal(err)
	}
	if prev, ok := record("session"); !ok || prev.ETag != "version" {
		t.Fatalf("cache miss on second read: prev=%+v ok=%v", prev, ok)
	}
	if info, err := os.Stat(path); err != nil || time.Since(info.ModTime()) > time.Minute {
		t.Fatalf("cache hit did not refresh mtime: err=%v mod=%v", err, info)
	}
	expire := func() {
		old := time.Now().Add(-sessionTTL)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	expire()
	if prev, ok := record("session"); !ok || prev.ETag != "" {
		t.Fatalf("expired session read as current: prev=%+v ok=%v", prev, ok)
	}
	expire()
	dir := filepath.Dir(path)
	for i := range maxSessions {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("extra-%03d.json", i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	record("new")
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != maxSessions {
		t.Fatalf("pruned cache: %d, %v", len(files), err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expired file survived: %v", err)
	}
	stable := buildinfo.Identity{Profile: buildinfo.Profile{Slug: "mcp-gateway"}, Channel: "stable"}
	dev := buildinfo.Identity{Profile: buildinfo.Profile{Slug: "mcp-gateway-dev"}, Channel: "dev"}
	a, b := sessionCachePath(stable, "pi", "same"), sessionCachePath(dev, "pi", "same")
	if filepath.Base(a) == filepath.Base(b) || filepath.Dir(a) == filepath.Dir(b) || a == sessionCachePath(stable, "codex", "same") {
		t.Fatalf("cache collision: %s, %s", a, b)
	}
}

func TestServiceDescriptions(t *testing.T) {
	for _, tc := range []struct{ desc, name, want string }{
		{" some\n  text\t here ", "name", "some text here"},
		{"\t", "  my\nservice", "my service"}, {"", " ", "id"},
		{strings.Repeat("界", 161), "", strings.Repeat("界", 157) + "..."},
	} {
		if got := serviceDescription(apitypes.ServiceSummary{Description: tc.desc, Name: tc.name, ID: "id"}); got != tc.want {
			t.Fatalf("got %q, want %q", got, tc.want)
		}
	}
}

func TestLifecycleBaseURL(t *testing.T) {
	for _, key := range []string{"GATEWAY_URL", "GATEWAY_MCP_URL", "GATEWAY_DEV_URL", "GATEWAY_DEV_MCP_URL"} {
		t.Setenv(key, "")
	}
	if got := lifecycleBaseURL(""); got != "http://"+buildinfo.DefaultAddr() {
		t.Fatalf("channel default: %s", got)
	}
	t.Setenv("GATEWAY_MCP_URL", "http://localhost:8080/mcp?agent=pi")
	if got := lifecycleBaseURL(""); got != "http://localhost:8080" {
		t.Fatalf("MCP fallback: %s", got)
	}
	t.Setenv(buildinfo.EnvironmentKey("GATEWAY_URL"), "http://localhost:9000/base/mcp?foo=1")
	if got := lifecycleBaseURL(""); got != "http://localhost:9000/base" {
		t.Fatalf("channel override: %s", got)
	}
	if got := lifecycleBaseURL("https://mcp-gateway-plugin-template.invalid"); got != "http://localhost:9000/base" {
		t.Fatalf("template placeholder should fall through: %s", got)
	}
	if got := lifecycleBaseURL("http://localhost:9999"); got != "http://localhost:9999" {
		t.Fatalf("explicit override: %s", got)
	}
}
