package gateway

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func BenchmarkSetupSnapshot(b *testing.B) {
	dir := b.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	r := registry.Registry{}
	now := time.Now().UTC()
	detail, _ := json.Marshal(map[string]any{"service_failure": true, "error": "failed", "result": strings.Repeat("x", 4096)})
	for i := range 25 {
		id := fmt.Sprintf("service-%d", i)
		r.Servers = append(r.Servers, registry.Server{ID: id, Name: id, Kind: "http", Enabled: true, Endpoint: "http://localhost"})
		if err := store.ConnectionChecks[ConnectionCheck](db).Put("source:"+id, "baseline", ConnectionCheck{Status: "success", CheckedAt: now}); err != nil {
			b.Fatal(err)
		}
	}
	for i := range 655 {
		s := r.Servers[i%len(r.Servers)].ID
		r.Tools = append(r.Tools, registry.Tool{ID: fmt.Sprintf("%s.tool-%d", s, i), ServerID: s, Name: "tool", Enabled: true, InputSchema: map[string]any{"type": "object"}})
	}
	if err := store.Settings[model.Settings](db).Save(model.Settings{BaseURL: "http://localhost", Model: "bench", MaxTools: 5, TimeoutSeconds: 30}); err != nil {
		b.Fatal(err)
	}
	if err := store.Registry(db.DB).Save(r); err != nil {
		b.Fatal(err)
	}
	for i := range 1000 {
		tool := r.Tools[i%len(r.Tools)]
		if err := store.Activity(db).Insert(store.ActivityRow{ID: fmt.Sprint(i), Time: now.Add(time.Duration(i) * time.Nanosecond), Kind: "invoke", Status: "error", Title: tool.ID, ServiceID: tool.ServerID, Detail: detail}); err != nil {
			b.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		b.Fatal(err)
	}
	g, _, err := New(dir, "http://localhost:8789")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = g.Close() })
	got, _, err := g.SetupSnapshot()
	if err != nil || len(got.Tools) != 655 {
		b.Fatalf("setup fixture: %d tools, %v", len(got.Tools), err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, _, err := g.SetupSnapshot(); err != nil {
			b.Fatal(err)
		}
	}
}
