package gateway

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
)

func BenchmarkRecordAuditRedaction(b *testing.B) {
	g, detail := auditBenchmarkFixture(b)
	now := time.Now()
	b.ReportAllocs()
	for b.Loop() {
		g.activity.RecordAudit("invoke", "success", "fixture.write", now, request.AuditMeta{ServiceID: "fixture"}, detail)
	}
	b.StopTimer()
	got := g.activity.Recent()[0].Detail
	want := []byte(`"note":"[redacted]"`)
	if !bytes.Contains(got, want) {
		b.Fatalf("audit detail was not redacted: %s", got)
	}
}

func BenchmarkAuditEncoding(b *testing.B) {
	g, detail := auditBenchmarkFixture(b)
	for _, tc := range []struct {
		name   string
		encode func(any) (json.RawMessage, error)
	}{
		{"JSONRoundTrip", func(detail any) (json.RawMessage, error) {
			raw, err := json.Marshal(detail)
			if err != nil {
				return nil, err
			}
			// Keep both the raw and structured encoders on the same cache
			// to measure the JSON traversal independently of replacer setup.
			return g.redactActivityDetail(raw)
		}},
		{"Structured", g.encodeActivityDetail},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := tc.encode(detail); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func auditBenchmarkFixture(b *testing.B) (*Gateway, map[string]any) {
	b.Helper()
	b.Setenv("GATEWAY_AUTH_FILE", "")
	g, _, err := New(b.TempDir(), "http://localhost")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = g.Close() })
	s := registry.Server{ID: "fixture", Kind: "http", Name: "Fixture", Endpoint: "https://fixture.invalid", Enabled: true,
		Headers: map[string]string{"Authorization": "Bearer ${AUDIT_BENCH_TOKEN}"}}
	const secret = "fixture-audit-benchmark-secret"
	if err := g.saveServerCredentials(s, map[string]string{"AUDIT_BENCH_TOKEN": secret}); err != nil {
		b.Fatal(err)
	}
	now := time.Now()
	span := tooltrace.Span{Name: "execute_tool", ID: "fixture-span", Start: now, End: now,
		Attributes: map[string]any{"detail": secret, "token": "literal-field-value", "attempts": 2}}
	detail := map[string]any{
		"tool_id":  "fixture.write",
		"scope":    request.EventScope{Agent: "codex", RepoID: "fixture-repo", Root: "/fixture"},
		"trace":    tooltrace.Snapshot{TraceID: "fixture-trace", Root: span, Steps: []tooltrace.Span{span, span, span}},
		"upstream": map[string]any{"attempts": 2, "reasons": []string{"timeout", "connection_reset"}},
		"note":     secret,
	}
	return g, detail
}
