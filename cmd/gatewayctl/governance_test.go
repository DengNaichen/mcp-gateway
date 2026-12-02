package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestScopeEdits(t *testing.T) {
	sibling := `{"server_id":"a","access":"rw","tool_ids":["a.read"]}`
	b := `{"server_id":"b","access":"ro","tool_ids":[]}`
	for _, tc := range []struct{ args, rules, want, note string }{
		{"grant r b", `[{"repo_key":"*","grants":[` + sibling + `]}]`, "[" + sibling + "," + b + "]", "no longer inherits"},
		{"grant r b", `[{"repo_key":"r","grants":[]},{"repo_key":"*","grants":[` + sibling + `]}]`, "[" + b + "]", ""},
		{"revoke r a", `[{"repo_key":"*","grants":[` + sibling + `]}]`, "[]", "explicit empty"},
		{"grant r a --access ro", `[{"repo_key":"r","grants":[` + sibling + `]}]`, `[{"server_id":"a","access":"ro","tool_ids":["a.read"]}]`, ""},
	} {
		_, note, err := runHTTP(t, t.Context(), append([]string{"scope"}, strings.Fields(tc.args)...), "", get("/scopes", `{"rules":`+tc.rules+"}"), send("PUT", "/scopes/rules", `{"repo_key":"r","updated_at":"","grants":`+tc.want+"}", "{}"))
		if err != nil || (tc.note == "") != (note == "") || !strings.Contains(note, tc.note) || tc.note != "" && !strings.Contains(note, "scope rule rm") {
			t.Fatalf("%s: note %q, err %v", tc.args, note, err)
		}
	}
	out, note, err := runHTTP(t, t.Context(), strings.Fields("scope revoke r missing"), "", get("/scopes", `{"rules":[{"repo_key":"*","grants":[`+sibling+`]}]}`))
	if err != nil || note != "" || !strings.Contains(out, `"changed": false`) {
		t.Fatalf("no-op revoke: %s %s %v", out, note, err)
	}
}
func TestGovernance(t *testing.T) {
	path := t.TempDir()
	resolvedPath, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		in   string
		step exchange
	}{
		{[]string{"scope", "repo", "add", path, "--name", "local"}, "", send("PUT", "/scopes/repositories", fmt.Sprintf(`{"root_paths":[%q],"name":"local"}`, resolvedPath), "{}")},
		{[]string{"scope", "enforce", "off"}, "", send("PUT", "/scopes/mode", `{"enforce":false}`, "{}")},
		{[]string{"scope", "rule", "rm", "r"}, "", send("DELETE", "/scopes/rules?repo_key=r", "", "{}")},
		{[]string{"policy", "eval", "--tool", "svc.t", "--actor", "dev"}, "", send("POST", "/policies/evaluate", `{"tool_id":"svc.t","actor":"dev"}`, `{"effect":"approve"}`)},
		{[]string{"policy", "add", "--effect", "deny"}, "", send("PUT", "/policies/rules", `{"effect":"deny","repo_key":"*","service_id":"*","access":"*","enabled":true}`, "{}")},
		{[]string{"skill", "save", "-f", "-"}, `{"id":"read","allowed_services":["svc"]}`, send("PUT", "/skills", `{"id":"read","allowed_repos":[],"allowed_services":["svc"],"enabled":true,"updated_at":""}`, "{}")},
		{[]string{"approval", "list", "--status", "all", "--limit", "2"}, "", get("/approvals?limit=2", "[]")},
		{[]string{"approval", "deny", "a", "--note", "reviewed"}, "", send("POST", "/approvals/a/deny", `{"note":"reviewed"}`, "{}")},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			_, _, err := runHTTP(t, t.Context(), tc.args, tc.in, tc.step)
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
