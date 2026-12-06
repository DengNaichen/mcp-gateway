package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/oauth2"

	"github.com/DengNaichen/mcp-gateway/core/fault"
)

// Successful Authorize would cause the SDK to send the very same tools/call again.
type challengeHandler struct{ calls atomic.Int32 }

func (h *challengeHandler) Authorize(_ context.Context, _ *http.Request, r *http.Response) error {
	h.calls.Add(1)
	closeBody(r)
	return nil
}
func (*challengeHandler) TokenSource(context.Context) (oauth2.TokenSource, error) { return nil, nil }

func TestMCPWireDispatch(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		read   bool
		want   int
		code   string
	}{
		{"write401", 401, false, 1, "upstream_outcome_unknown"}, {"write403", 403, false, 1, "upstream_outcome_unknown"},
		{"write404", 404, false, 1, "upstream_outcome_unknown"}, {"write410", 410, false, 1, "upstream_outcome_unknown"},
		{"write503", 503, false, 1, "upstream_outcome_unknown"}, {"write429", 429, false, 1, "upstream_outcome_unknown"},
		{"lost_write_response", 0, false, 1, "upstream_outcome_unknown"}, {"truncated_write_response", -1, false, 1, "upstream_outcome_unknown"},
		{"lost_read_response", 0, true, 2, ""}, {"truncated_read_response", -1, true, 2, ""},
		{"read404", 404, true, 2, ""}, {"read410", 410, true, 2, ""},
		{"read503", 503, true, 2, ""}, {"read500", 500, true, 2, ""}, {"read400", 400, true, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			var handler challengeHandler
			server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
			server.AddTool(&mcp.Tool{Name: "run", InputSchema: map[string]any{"type": "object"}}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return &mcp.CallToolResult{}, nil
			})
			sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{JSONResponse: true})
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					raw, _ := io.ReadAll(r.Body)
					r.Body = io.NopCloser(bytes.NewReader(raw))
					var msg struct{ Method string }
					_ = json.Unmarshal(raw, &msg)
					if msg.Method == "tools/call" && calls.Add(1) == 1 {
						switch tc.status {
						case 0:
							conn, _, err := w.(http.Hijacker).Hijack()
							if err != nil {
								t.Error(err)
								return
							}
							_ = conn.Close()
						case -1:
							w.Header().Set("Content-Type", "application/json")
							w.Header().Set("Content-Length", "1024")
							_, _ = io.WriteString(w, "{")
						default:
							w.WriteHeader(tc.status)
						}
						return
					}
				}
				sdk.ServeHTTP(w, r)
			}))
			defer host.Close()
			s := Server{ID: t.Name(), Endpoint: host.URL}
			ctx, report := Observe(t.Context(), 2)
			_, err := InvokeMCP(ctx, s, Tool{Name: "run", ReadOnly: tc.read}, nil, false, func(ctx context.Context) (SessionHandle, error) {
				session, err := ConnectMCP(ctx, nil, s, mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil), &handler, func(string) string { return "" })
				if err != nil {
					return SessionHandle{}, err
				}
				return SessionHandle{Session: session, Release: func() { _ = session.Close() }}, nil
			})
			if int(calls.Load()) != tc.want || handler.calls.Load() != 0 {
				t.Fatalf("tool calls=%d authorize=%d report=%+v err=%v", calls.Load(), handler.calls.Load(), report, err)
			}
			if tc.code != "" {
				e, ok := errors.AsType[*fault.Error](err)
				if !ok || e.Code != tc.code || e.RetryAfter != 0 {
					t.Fatalf("err=%v", err)
				}
			} else if (err == nil) != (tc.want == 2) {
				t.Fatalf("err=%v", err)
			}
		})
	}
}
