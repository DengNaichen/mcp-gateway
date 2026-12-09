package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/input"
)

func CallHTTP(ctx context.Context, transport http.RoundTripper, s Server, t Tool, args map[string]any, lookup func(string) string) (any, error) {

	if lookup == nil {
		lookup = func(string) string { return "" }
	}
	if err := CheckEnvironment(s, lookup); err != nil {
		return nil, err
	}
	build := buildHTTPRequest
	if t.HTTP != nil {
		build = BuildMappedRequest
	}
	return schedule(ctx, operation{server: s.ID, write: !t.ReadOnly, toolCall: true}, func(ctx context.Context) (any, error) {
		req, err := build(ctx, s, t, args, lookup)
		if err != nil {
			return nil, err
		}
		resp, err := httpResponse(req, transport, !t.ReadOnly, false)
		if e, ok := errors.AsType[*CallError](err); !ok || !e.NotSent {
			MarkDispatched(ctx)
		}
		if err != nil {
			return nil, err
		}
		defer closeBody(resp)
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, statusFailure(resp, false)
		}
		b, err := input.ReadBounded(resp.Body, 8<<20)
		if err != nil {
			return nil, readFailure(err, !t.ReadOnly)
		}
		if t.HTTP != nil {
			data, err := MappedResponse(t, resp.StatusCode, b)
			if err != nil && !t.ReadOnly {
				return nil, &CallError{Reason: "unknown_delivery"}
			}
			return data, err
		}
		var data any
		if err := json.Unmarshal(b, &data); err != nil {
			return map[string]any{"text": string(b)}, nil
		}
		return data, nil
	})
}

func buildHTTPRequest(ctx context.Context, s Server, t Tool, args map[string]any, lookup func(string) string) (*http.Request, error) {
	endpoint := strings.TrimRight(s.Endpoint, "/") + "/" + strings.TrimLeft(t.Path, "/")
	method := t.Method
	if method == "" {
		method = http.MethodGet
	}
	var body io.Reader
	if method == http.MethodGet || method == http.MethodDelete {
		u, err := url.Parse(endpoint)
		if err != nil {
			return nil, fmt.Errorf("parse tool endpoint: %w", err)
		}
		q := u.Query()
		for k, v := range args {
			if text, ok := v.(string); ok {
				q.Set(k, text)
			} else {
				b, err := json.Marshal(v)
				if err != nil {
					return nil, fmt.Errorf("encode query argument: %w", err)
				}
				q.Set(k, string(b))
			}
		}
		u.RawQuery = q.Encode()
		endpoint = u.String()
	} else {
		b, err := json.Marshal(args)
		if err != nil {
			return nil, fmt.Errorf("encode tool arguments: %w", err)
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, fmt.Errorf("create downstream request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range s.Headers {
		req.Header.Set(k, os.Expand(v, lookup))
	}
	return req, nil
}

// project applies nested field paths to objects and each item of an array.
// It is a response-size feature, not a substitute for authorization/redaction.
func Project(value any, fields []string) any {
	if arr, ok := value.([]any); ok {
		out := make([]any, len(arr))
		for i, v := range arr {
			out[i] = Project(v, fields)
		}
		return out
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return value
	}
	groups := map[string][]string{}
	for _, field := range fields {
		head, tail, found := strings.Cut(strings.TrimSpace(field), ".")
		if head == "" {
			continue
		}
		if !found {
			groups[head] = append(groups[head], "")
		} else {
			groups[head] = append(groups[head], tail)
		}
	}
	out := map[string]any{}
	for head, children := range groups {
		if v, ok := obj[head]; ok {
			if slices.Contains(children, "") {
				out[head] = v
			} else {
				out[head] = Project(v, children)
			}
		}
	}
	return out
}
