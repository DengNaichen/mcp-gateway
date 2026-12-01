package main

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"gatewaylab/internal/api"
	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/contracttest"
)

func TestHeadlessOAuthAPI(t *testing.T) {
	ctx := t.Context()
	t.Setenv("GATEWAY_AUTH_FILE", "")
	peer := contracttest.OAuthMCP()
	defer peer.Close()
	const adminTestToken = "headless-oauth-test-admin-token-0123456789"
	instance, err := api.Open(t.TempDir(), "http://localhost", api.Options{LocalAdminToken: adminTestToken, OpenBrowser: func(string) error {
		t.Error("headless login opened a browser")
		return errors.New("unexpected browser")
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	host := httptest.NewServer(instance.Handler())
	defer host.Close()
	client := apiclient.New(host.URL, apiclient.WithAdminToken(adminTestToken))
	for _, s := range []apitypes.Server{
		{ID: "remote", Kind: "mcp", OAuth: true, Endpoint: peer.URL + "/mcp"},
		{ID: "other", Kind: "mcp", OAuth: true, Endpoint: peer.URL + "/mcp"},
		{ID: "plain", Kind: "mcp", Endpoint: peer.URL + "/mcp"},
		{ID: "stdio", Kind: "mcp", OAuth: true, Transport: "stdio", Command: "unused"},
	} {
		s.Name, s.Enabled = s.ID, true
		if _, err := client.SaveServer(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	checkError := func(t *testing.T, err error, status int) {
		t.Helper()
		var apiErr *apiclient.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != status {
			t.Fatalf("expected HTTP %d, got %v", status, err)
		}
		for _, secret := range []string{"private-", "auth-code-xyz", "oauth-access-token", "/callback?"} {
			if strings.Contains(apiErr.Message+apiErr.Detail, secret) {
				t.Fatal("error disclosed callback or credentials")
			}
		}
	}
	start := func(t *testing.T) (apitypes.OAuthStartResponse, apitypes.OAuthCompleteRequest) {
		t.Helper()
		result, err := client.StartServerOAuth(ctx, "remote")
		if err != nil {
			t.Fatal(err)
		}
		auth, err := url.Parse(result.AuthorizationURL)
		if err != nil || auth.String() == "" || auth.Query().Get("redirect_uri") != result.RedirectURL || auth.Query().Get("state") == "" {
			t.Fatal("invalid authorization URL")
		}
		if result.ServerID != "remote" || result.SessionID == "" || result.ExpiresIn <= 0 || !result.ExpiresAt.After(time.Now()) {
			t.Fatal("invalid session metadata")
		}
		return result, apitypes.OAuthCompleteRequest{SessionID: result.SessionID, Code: "auth-code-xyz", State: auth.Query().Get("state"), Iss: peer.URL}
	}
	verifyStatus := func(t *testing.T, want bool) {
		t.Helper()
		creds, err := client.ServerCredentials(ctx, "remote")
		if err != nil || creds.OAuth == nil || creds.OAuth.Authorized != want {
			t.Fatalf("expected authorized=%t, err=%v", want, err)
		}
	}
	post := func(path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://localhost/api/servers/remote/oauth/"+path, strings.NewReader(body))
		r.Header.Set("X-Gateway-Admin-Token", adminTestToken)
		w := httptest.NewRecorder()
		instance.Handler().ServeHTTP(w, r)
		return w
	}
	t.Run("pasted callback and credential status", func(t *testing.T) {
		result, req := start(t)
		verifyStatus(t, false)
		callback := result.RedirectURL + "?" + url.Values{"code": {req.Code}, "state": {req.State}, "iss": {req.Iss}}.Encode()
		out, err := client.CompleteServerOAuth(ctx, "remote", apitypes.OAuthCompleteRequest{SessionID: req.SessionID, CallbackURL: callback})
		if err != nil || !out.Authorized || out.ServerID != "remote" {
			t.Fatalf("complete: %v", err)
		}
		verifyStatus(t, true)
		if n, err := client.SyncServer(ctx, "remote"); err != nil || n != 1 {
			t.Fatalf("sync imported %d tools: %v", n, err)
		}
	})
	t.Run("forwarded callback", func(t *testing.T) {
		for _, success := range []bool{true, false} {
			result, req := start(t)
			if !success {
				req.Code = "private-bad-code"
			}
			resp, err := http.Get(result.RedirectURL + "?" + url.Values{"code": {req.Code}, "state": {req.State}}.Encode())
			if err != nil {
				t.Fatal("loopback callback failed")
			}
			body, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil || resp.StatusCode != 200 || strings.Contains(string(body), req.Code) {
				t.Fatal("unexpected loopback response")
			}
			out, err := client.CompleteServerOAuth(ctx, "remote", apitypes.OAuthCompleteRequest{SessionID: result.SessionID})
			if success && (err != nil || !out.Authorized) {
				t.Fatalf("forwarded login: %v", err)
			}
			if !success {
				checkError(t, err, 400)
			}
			verifyStatus(t, success)
		}
	})
	t.Run("session replacement and logout", func(t *testing.T) {
		first, req := start(t)
		second, req2 := start(t)
		if first.SessionID == second.SessionID {
			t.Fatal("reused session ID")
		}
		_, err := client.CompleteServerOAuth(ctx, "remote", req)
		checkError(t, err, 404)
		u, err := url.Parse(first.RedirectURL)
		if err != nil {
			t.Fatal("invalid redirect URL")
		}
		conn, err := net.DialTimeout("tcp", u.Host, time.Second)
		if err == nil {
			_ = conn.Close()
			t.Fatal("replaced callback listener still open")
		}
		_, err = client.CompleteServerOAuth(ctx, "other", req2)
		checkError(t, err, 400)
		if err := client.ClearServerOAuth(ctx, "remote"); err != nil {
			t.Fatal(err)
		}
		_, err = client.CompleteServerOAuth(ctx, "remote", req2)
		checkError(t, err, 404)
	})
	t.Run("provider and state errors", func(t *testing.T) {
		result, req := start(t)
		_, err := client.CompleteServerOAuth(ctx, "remote", apitypes.OAuthCompleteRequest{SessionID: req.SessionID, CallbackURL: result.RedirectURL + "?error=access_denied&error_description=private-denial"})
		checkError(t, err, 400)
		verifyStatus(t, false)
		_, req = start(t)
		req.State = "private-wrong-state"
		_, err = client.CompleteServerOAuth(ctx, "remote", req)
		checkError(t, err, 400)
		verifyStatus(t, false)
	})
	t.Run("routing and input", func(t *testing.T) {
		for id, status := range map[string]int{"missing": 404, "plain": 400, "stdio": 400} {
			_, err := client.StartServerOAuth(ctx, id)
			checkError(t, err, status)
		}
		req := apitypes.OAuthCompleteRequest{SessionID: "unknown"}
		_, err := client.CompleteServerOAuth(ctx, "missing", req)
		checkError(t, err, 404)
		_, err = client.CompleteServerOAuth(ctx, "remote", req)
		checkError(t, err, 404)
		unprivileged := apiclient.New(host.URL)
		_, err = unprivileged.StartServerOAuth(ctx, "remote")
		checkError(t, err, 403)
		_, err = unprivileged.CompleteServerOAuth(ctx, "remote", req)
		checkError(t, err, 403)
		for _, body := range []string{`{"private-field":1}`, `{} {"code":"private-code"}`, ""} {
			w := post("complete", body)
			if w.Code != 400 || strings.Contains(w.Body.String(), "private-") {
				t.Fatal("strict decoder accepted or disclosed invalid input")
			}
		}
		if w := post("start", "null"); w.Code != 400 {
			t.Fatal("accepted null start request")
		}
		w := post("start", "{}")
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("start with empty object: HTTP %d", w.Code)
		}
	})
}
