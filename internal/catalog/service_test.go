package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
)

func fixture() registry.Registry {
	return registry.Registry{Servers: []registry.Server{{ID: "svc", Name: "Service", Kind: "http", Endpoint: "https://example.com", Headers: map[string]string{"Authorization": "${TOKEN}"}, Args: []string{"arg"}, Env: map[string]string{"KEY": "${KEY}"}, RedactFields: []string{"secret"}}}, Tools: []registry.Tool{{ID: "svc.tool", ServerID: "svc", Name: "tool", Description: "description", Tags: []string{"tag"}, InputSchema: map[string]any{"type": "object", "required": []string{"key"}, "properties": map[string]any{"key": map[string]any{"type": "string"}}}, Example: map[string]any{"nested": []any{map[string]any{"key": "value"}}}, HTTP: &registry.HTTPMapping{Parameters: []registry.HTTPParameter{{Name: "key", In: "query", Style: "form"}}, Responses: map[string]registry.HTTPResponse{"200": {MediaType: "application/json", Schema: map[string]any{"type": "object"}}}}}}}
}

func TestSnapshotsOwnNestedValues(t *testing.T) {
	initial := fixture()
	service := New(initial, nil)
	initial.Servers[0].Headers["Authorization"] = "changed"
	snapshot := service.Snapshot()
	snapshot.Servers[0].Headers["Authorization"] = "changed"
	snapshot.Servers[0].Args[0] = "changed"
	snapshot.Servers[0].Env["KEY"] = "changed"
	snapshot.Servers[0].RedactFields[0] = "changed"
	tool := &snapshot.Tools[0]
	tool.InputSchema["required"].([]string)[0] = "changed"
	tool.InputSchema["properties"].(map[string]any)["key"].(map[string]any)["type"] = "changed"
	tool.Example["nested"].([]any)[0].(map[string]any)["key"] = "changed"
	tool.Tags[0] = "changed"
	tool.HTTP.Parameters[0].Name = "changed"
	tool.HTTP.Responses["200"].Schema["type"] = "changed"
	got := service.Snapshot()
	if !reflect.DeepEqual(got, fixture()) {
		t.Fatalf("snapshot mutated service: %+v", got)
	}
	// Writes also sever references held by callers.
	server := fixture().Servers[0]
	if err := service.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	server.Headers["Authorization"] = "changed"
	if service.Snapshot().Servers[0].Headers["Authorization"] != "${TOKEN}" {
		t.Fatal("saved server aliases input")
	}
}

func TestSnapshotDoesNotWaitForPersistenceAndFailureDoesNotPublish(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	want := errors.New("disk failure")
	service := New(fixture(), func(registry.Registry) error { close(entered); <-release; return want })
	published := service.ReadOnly()
	go func() { s := fixture().Servers[0]; s.Name = "changed"; done <- service.SaveServer(s) }()
	<-entered
	read := make(chan registry.Registry, 1)
	go func() { read <- service.Snapshot() }()
	select {
	case got := <-read:
		if got.Servers[0].Name != "Service" {
			t.Fatal("uncommitted snapshot visible")
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("snapshot waited for writer")
	}
	close(release)
	if err := <-done; !errors.Is(err, want) {
		t.Fatal(err)
	}
	if service.ReadOnly() != published || service.Snapshot().Servers[0].Name != "Service" {
		t.Fatal("failed write was published")
	}
}

type countedJSON func() ([]byte, error)

func (f countedJSON) MarshalJSON() ([]byte, error) { return f() }

func TestPublishedValidatorsAreSharedAndVersioned(t *testing.T) {
	var compilations atomic.Int32
	initial := fixture()
	initial.Tools[0].InputSchema["title"] = countedJSON(func() ([]byte, error) {
		compilations.Add(1)
		return json.Marshal("Fixture schema")
	})
	service := New(initial, nil)
	old := service.ReadOnly()
	id := initial.Tools[0].ID
	stringArgs := map[string]any{"key": "value"}
	var readers sync.WaitGroup
	for range 32 {
		readers.Go(func() {
			validate, err := old.InputValidator(id)
			if err != nil {
				t.Error(err)
				return
			}
			if err := validate(stringArgs); err != nil {
				t.Error(err)
			}
		})
	}
	var changed, persisted registry.Registry
	err := service.UpdateWithCommit(func(r registry.Registry) (registry.Registry, error) {
		changed = r
		r.Tools[0].InputSchema["properties"] = map[string]any{"key": map[string]any{"type": "integer"}}
		return r, nil
	}, func(r registry.Registry) error {
		persisted = r
		r.Tools[0].Description = "Persisted description"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	readers.Wait()
	if got := compilations.Load(); got != 1 {
		t.Fatalf("old snapshot compiled %d times", got)
	}
	changed.Tools[0].InputSchema["properties"].(map[string]any)["key"] = nil
	persisted.Tools[0].InputSchema["required"].([]string)[0] = "changed"
	persisted.Tools[0].Description = "changed"

	current := service.ReadOnly()
	tool, ok := current.Tool(id)
	if !ok || current == old || tool.Description != "Persisted description" {
		t.Fatalf("snapshot did not publish the committed tool: %+v", tool)
	}
	validate, err := current.InputValidator(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := validate(map[string]any{"key": 3}); err != nil {
		t.Fatal(err)
	}
	if err := validate(stringArgs); err == nil {
		t.Fatal("new snapshot accepted arguments for the old schema")
	}
	oldValidator, err := old.InputValidator(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := oldValidator(stringArgs); err != nil {
		t.Fatalf("publishing changed the old validator: %v", err)
	}
	if got := compilations.Load(); got != 2 {
		t.Fatalf("two snapshots compiled %d times", got)
	}
}

func TestConcurrentWritersDoNotLoseUpdates(t *testing.T) {
	service := New(registry.Registry{}, nil)
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Go(func() {
			id := fmt.Sprintf("svc-%d", i)
			if err := service.SaveServer(registry.Server{ID: id, Name: id, Kind: "http", Endpoint: "https://example.com"}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(service.Snapshot().Servers) != 40 {
		t.Fatal("lost concurrent write")
	}
}

func TestRegistryValidationUsesDomainErrors(t *testing.T) {
	service := New(fixture(), nil)
	if err := service.SaveServer(registry.Server{}); !errors.Is(err, registry.ErrInvalid) {
		t.Fatalf("expected invalid error, got %v", err)
	}
	tool := fixture().Tools[0]
	tool.InputSchema = nil
	var invalid *registry.ValidationError
	if err := service.SaveTool(tool); !errors.As(err, &invalid) || invalid.Message != "input_schema 无效" {
		t.Fatalf("unexpected schema error: %v", err)
	}
	tool = fixture().Tools[0]
	tool.ServerID = "missing"
	if err := service.SaveTool(tool); !errors.Is(err, registry.ErrInvalid) || err.Error() != "server_id 不存在" {
		t.Fatal(err)
	}
}
