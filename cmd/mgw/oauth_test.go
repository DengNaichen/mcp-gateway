package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestOAuthResumesCurrentSession(t *testing.T) {
	var generation int
	var session, state string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/servers/s/oauth/start":
			generation++
			session = fmt.Sprintf("session-%d", generation)
			state = fmt.Sprintf("state-%d", generation)
			_ = json.NewEncoder(w).Encode(apitypes.OAuthStartResponse{SessionID: session, AuthorizationURL: "https://id.example/auth?key=provider&state=" + state, RedirectURL: "http://localhost/cb", ExpiresAt: time.Now().Add(time.Minute), ExpiresIn: 60})
		case "/api/servers/s/oauth/complete":
			var req apitypes.OAuthCompleteRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			if req.SessionID != session {
				http.Error(w, `{"error":"stale session"}`, 404)
				return
			}
			if req.CallbackURL != "" {
				u, err := url.Parse(req.CallbackURL)
				if err != nil {
					t.Error(err)
					return
				}
				req.Code, req.State = u.Query().Get("code"), u.Query().Get("state")
			}
			if req.State != state || req.Code != "private/code" {
				http.Error(w, `{"error":"invalid callback"}`, 400)
				return
			}
			fmt.Fprint(w, `{"authorized":true}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer host.Close()
	run := func(input string, args ...string) (string, error) {
		t.Helper()
		var out, stderr bytes.Buffer
		err := execute(t.Context(), append([]string{"-url", host.URL, "server", "oauth"}, args...), strings.NewReader(input), &out, &stderr)
		if strings.Contains(out.String()+stderr.String()+fmt.Sprint(err), "private") {
			t.Fatal("disclosed OAuth code")
		}
		return out.String(), err
	}
	start := func() apitypes.OAuthStartResponse {
		t.Helper()
		out, err := run("", "start", "s")
		var s apitypes.OAuthStartResponse
		if err != nil || json.Unmarshal([]byte(out), &s) != nil || s.SessionID == "" || s.AuthorizationURL == "" || s.RedirectURL == "" || s.ExpiresIn != 60 || s.ExpiresAt.IsZero() {
			t.Fatalf("start: %s %v", out, err)
		}
		return s
	}
	first, current := start(), start()
	fields := func(s apitypes.OAuthStartResponse) string {
		u, err := url.Parse(s.AuthorizationURL)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf(`{"code":"private/code","state":%q}`, u.Query().Get("state"))
	}
	complete := func(input, sid string, source ...string) (string, error) {
		return run(input, append([]string{"complete", "s", "--session", sid, "--no-sync"}, source...)...)
	}
	if _, err := complete(fields(first), first.SessionID, "--stdin"); err == nil || err.Error() != "stale session" {
		t.Fatalf("superseded session: %v", err)
	}
	if _, err := complete(fields(first), current.SessionID); err == nil || err.Error() != "invalid callback" {
		t.Fatalf("stale state: %v", err)
	}
	t.Setenv("OAUTH_REPLY", fields(current))
	if out, err := complete("", current.SessionID, "--from-env", "OAUTH_REPLY"); err != nil || !strings.Contains(out, `"authorized": true`) {
		t.Fatalf("complete from env: %s %v", out, err)
	}
	next := start()
	authURL, err := url.Parse(next.AuthorizationURL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := complete(next.RedirectURL+"?code=private%2Fcode&state="+authURL.Query().Get("state"), next.SessionID, "--stdin"); err != nil {
		t.Fatal(err)
	}
}

func TestOAuthLoopbackPending(t *testing.T) {
	pending := send("POST", "/servers/s/oauth/complete", `{"session_id":"s1"}`, `{"code":"oauth_callback_pending","error":"waiting"}`)
	pending.status = 400
	out, prompt, err := runHTTP(t, t.Context(), strings.Fields("server oauth login s --no-sync"), "\n",
		send("POST", "/servers/s/oauth/start", "", `{"session_id":"s1","authorization_url":"https://id/auth?token=idp"}`),
		pending, send("POST", "/servers/s/oauth/complete", pending.body, `{"authorized":true}`))
	if err != nil || !strings.Contains(prompt, "after") || !strings.Contains(out, `"authorized": true`) {
		t.Fatalf("forwarded callback: %s %s %v", out, prompt, err)
	}
}

func TestOAuthPrivateInputs(t *testing.T) {
	for _, action := range []string{"login", "complete"} {
		for _, flag := range []string{"--code", "--state", "--callback-url"} {
			out, prompt, err := runHTTP(t, t.Context(), []string{"server", "oauth", action, "s", flag, "private-value"}, "")
			if err == nil || strings.Contains(out+prompt+err.Error(), "private-value") {
				t.Fatalf("%s %s accepted or echoed a private argument", action, flag)
			}
		}
	}
	for _, args := range []string{"--session sid --from-env X --stdin", "--session sid --from-env=", "--stdin"} {
		if _, _, err := runHTTP(t, t.Context(), strings.Fields("server oauth complete s "+args), ""); err == nil {
			t.Fatalf("accepted %s", args)
		}
	}
	secret := `priv"/ate&value`
	quoted, _ := json.Marshal(secret)
	for _, reflected := range []string{url.QueryEscape(secret), url.PathEscape(secret), string(quoted[1 : len(quoted)-1]), `priv%22%2fate%26value`, `priv\"\/ate&value`} {
		body, _ := json.Marshal(map[string]string{"error": "bad code: " + reflected})
		_, _, err := runHTTP(t, t.Context(), strings.Fields("server oauth complete s --session sid"), "http://localhost/?code="+url.QueryEscape(secret)+"&state=s1",
			exchange{method: "POST", path: "/servers/s/oauth/complete", status: 400, reply: string(body)})
		if err == nil || strings.Contains(err.Error(), "priv\"") || strings.Contains(err.Error(), reflected) {
			t.Fatal("exposed a reflected code")
		}
	}
}

func TestPrivateLineDevNull(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	c := command{stdin: f, input: bufio.NewReader(f), errOut: io.Discard}
	if _, err := c.privateLine(""); !errors.Is(err, io.EOF) {
		t.Fatalf("reading %s: %v", os.DevNull, err)
	}
}
