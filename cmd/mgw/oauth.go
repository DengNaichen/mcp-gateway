package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *command) oauth(a *action) (any, error) {
	if a.Name() == "server oauth start" {
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		return c.client.StartServerOAuth(c.ctx, a.Arg(0))
	}
	var session, env string
	var stdin bool
	login := a.Name() == "server oauth login"
	if !login {
		a.StringVar(&session, "session", "", "Session ID from server oauth start")
		a.StringVar(&env, "from-env", "", "Variable containing the callback URL or JSON with code and state")
		a.BoolVar(&stdin, "stdin", false, "Read the callback URL or one-line JSON with code and state from stdin (default)")
	}
	noSync := a.Bool("no-sync", false, "Skip tool sync after authorization")
	if err := a.parse("<id>"); err != nil {
		return nil, err
	}
	id := a.Arg(0)
	var input string
	var err error
	if login {
		start, err := c.client.StartServerOAuth(c.ctx, id)
		if err != nil {
			return nil, err
		}
		session = start.SessionID
		if _, err := fmt.Fprintf(c.errOut, "Session: %s\nAuthorization URL: %s\nRedirect URL: %s\nExpires: %s\nPaste the callback URL, or press Enter after your SSH-forwarded browser callback succeeds.\n", session, start.AuthorizationURL, start.RedirectURL, start.ExpiresAt.Format(time.RFC3339)); err != nil {
			return nil, err
		}
		line, err := c.privateLine("")
		if err != nil && !(errors.Is(err, io.EOF) && len(line) > 0) {
			return nil, errors.New("callback input ended before a response")
		}
		input = strings.TrimSpace(line)
	} else {
		if session == "" {
			return nil, errors.New("--session is required (use the session_id from server oauth start)")
		}
		if a.provided("from-env") && env == "" {
			return nil, errors.New("--from-env requires an environment variable name")
		}
		input, err = c.secret(env, stdin)
		if err != nil {
			return nil, err
		}
	}

	req, err := oauthCallback(input)
	if err != nil {
		return nil, err
	}
	req.SessionID = session
	auth, err := c.completeOAuth(id, req)
	if err != nil {
		return nil, err
	}
	if !auth.Authorized {
		return nil, errors.New("gateway did not confirm authorization")
	}
	if *noSync {
		return auth, nil
	}
	n, err := c.client.SyncServer(c.ctx, id)
	if err != nil {
		return nil, fmt.Errorf("authorized, but tool sync failed: %w", err)
	}
	return result{"authorized": true, "server_id": id, "imported": n}, nil
}

func oauthCallback(input string) (apitypes.OAuthCompleteRequest, error) {
	if !strings.HasPrefix(input, "{") {
		return apitypes.OAuthCompleteRequest{CallbackURL: input}, nil
	}
	var fields struct{ Code, State, Iss string }
	if err := json.Unmarshal([]byte(input), &fields); err != nil || fields.Code == "" || fields.State == "" {
		return apitypes.OAuthCompleteRequest{}, errors.New("callback JSON requires code and state")
	}
	return apitypes.OAuthCompleteRequest{Code: fields.Code, State: fields.State, Iss: fields.Iss}, nil
}

func (c *command) completeOAuth(id string, req apitypes.OAuthCompleteRequest) (apitypes.OAuthCompleteResponse, error) {
	deadline := time.Now().Add(5 * time.Second)
	for {
		auth, err := c.client.CompleteServerOAuth(c.ctx, id, req)
		if err == nil {
			return auth, nil
		}
		var apiErr *apiclient.APIError
		if req.CallbackURL != "" || req.Code != "" || !errors.As(err, &apiErr) || apiErr.Code != "oauth_callback_pending" {
			secrets := []string{req.CallbackURL, req.Code, req.State, req.Iss}
			if callback, parseErr := url.Parse(req.CallbackURL); parseErr == nil {
				for _, values := range callback.Query() {
					secrets = append(secrets, values...)
				}
			}
			return auth, privateError(err, secrets...)
		}
		if time.Now().After(deadline) {
			return auth, fmt.Errorf("still waiting for the forwarded callback. Paste the browser callback into %s server oauth complete %q --session %q", commandName(), id, req.SessionID)
		}
		select {
		case <-c.ctx.Done():
			return auth, c.ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
}
