package routing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestDiscoverPurePipeline(t *testing.T) {
	tools := []Tool{{ID: "a.one", ServerID: "a", Name: "one"}, {ID: "b.two", ServerID: "b", Name: "two"}, {ID: "c.three", ServerID: "c", Name: "three"}}
	servers := map[string]Server{"a": {ID: "a"}, "b": {ID: "b"}, "c": {ID: "c"}}
	calls := 0
	client := stubClient{decisions: func(_ context.Context, input string, instructions []string) (Answers, error) {
		calls++
		if calls == 1 {
			return Answers{Status: "selected", Relevance: []float64{0.1, 0.9, 0.2}, Usage: Usage{PromptTokens: 10, CompletionTokens: 2}}, nil
		}
		if len(instructions) != 1 || !strings.Contains(input, `"id":"b.two"`) || strings.Contains(input, `"id":"a.one"`) {
			t.Fatalf("hierarchy did not narrow candidate set: %s", input)
		}
		return Answers{Status: "no_match", Relevance: []float64{0.9}, Usage: Usage{PromptTokens: 20, CompletionTokens: 3}}, nil
	}}
	// A lexical search across the initial catalog would select a.one. The
	// service decision must narrow to b before the BM25 threshold is checked.
	result, err := Discover(context.Background(), client, Request{Intent: "one"}, servers, tools, 4,
		Options{Hierarchical: true, BM25: true, BM25Threshold: 1, BM25TopK: 1})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 || result.Status != "selected" || !result.Decided || result.Eligible != 3 || !reflect.DeepEqual(result.Servers, []string{"b"}) || len(result.Tools) != 1 || result.Tools[0].ID != "b.two" || result.Usage != (Usage{PromptTokens: 30, CompletionTokens: 5}) {
		t.Fatalf("result=%+v calls=%d", result, calls)
	}
}

func TestDiscoverNoToolsValidationAndErrors(t *testing.T) {
	client := stubClient{decisions: func(context.Context, string, []string) (Answers, error) {
		t.Fatal("unexpected model call")
		return Answers{}, nil
	}}
	result, err := Discover(context.Background(), client, Request{Intent: "x"}, nil, nil, 4, Options{})
	if err != nil || result.Tools == nil || result.Decided || result.Status != "no_match" || result.Summary != "当前身份下没有已启用的可用工具" {
		t.Fatalf("empty=%+v err=%v", result, err)
	}
	for _, req := range []Request{{}, {Intent: strings.Repeat("a", 24001)}} {
		if _, err := Discover(context.Background(), client, req, nil, nil, 4, Options{}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("validation: %v", err)
		}
	}
	sentinel := errors.New("model offline")
	client.decisions = func(context.Context, string, []string) (Answers, error) { return Answers{}, sentinel }
	result, err = Discover(context.Background(), client, Request{Intent: "x"}, nil, []Tool{{ID: "s.one"}}, 4, Options{})
	if !errors.Is(err, sentinel) || result.Decided || result.Status != "no_match" {
		t.Fatalf("model error: %+v %v", result, err)
	}
}

func TestFlatSelectionPolicy(t *testing.T) {
	tools := []Tool{{ID: "s.one"}, {ID: "s.two"}, {ID: "s.three"}}
	for _, tc := range []struct {
		status     string
		relevance  []float64
		max        int
		wantStatus string
		want       []string
		invalid    bool
	}{
		{"no_match", []float64{0.7, 0.9, 0.9}, 2, "selected", []string{"s.two", "s.three"}, false},
		{"selected", []float64{0.1, 0.49, 0.5}, 3, "selected", []string{"s.three"}, false},
		{"selected", []float64{0.1, 0.2, 0.3}, 3, "no_match", nil, false},
		{"needs_context", []float64{0.1, 0.2, 0.3}, 3, "needs_context", nil, false},
		{"unknown", []float64{0.1, 0.2, 0.3}, 3, "", nil, true},
	} {
		t.Run(tc.status+tc.wantStatus, func(t *testing.T) {
			client := stubClient{decisions: func(context.Context, string, []string) (Answers, error) {
				return Answers{Status: tc.status, Relevance: tc.relevance}, nil
			}}
			result, err := Discover(context.Background(), client, Request{Intent: "task", Services: []string{"s"}}, nil, tools, tc.max, Options{Hierarchical: true})
			if tc.invalid {
				if !errors.Is(err, ErrModelResponse) || err.Error() != "Decisions 返回了未知路由状态" {
					t.Fatalf("error=%v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, tool := range result.Tools {
				ids = append(ids, tool.ID)
			}
			if result.Status != tc.wantStatus || !reflect.DeepEqual(ids, tc.want) || (result.Status == "needs_context" && result.Question == "") {
				t.Fatalf("result=%+v", result)
			}
		})
	}
}

func TestDiscoverBM25(t *testing.T) {
	defaults, err := ParseOptions("hierarchical,bm25,refine")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name     string
		opts     Options
		total    int
		intent   string
		sent     int
		trace    bool
		k        int
		fallback bool
	}{
		{"below threshold", defaults, 28, "diagnose runtime errors", 28, false, 0, false},
		{"at threshold", defaults, 30, "diagnose runtime errors", 30, false, 0, false},
		{"large service", defaults, 151, "read runtime errors", 30, true, 30, false},
		{"cross-language fallback", defaults, 50, "查看运行时错误", 50, true, 30, true},
		{"custom threshold and K", Options{BM25: true, BM25Threshold: 2, BM25TopK: 1}, 5, "read runtime errors", 1, true, 1, false},
		{"negative uses defaults", Options{BM25: true, BM25Threshold: -1, BM25TopK: -1}, 31, "read runtime errors", 30, true, 30, false},
		{"disabled", Options{}, 50, "diagnose runtime errors", 50, false, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := tracetest.NewSpanRecorder()
			provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
			defer provider.Shutdown(context.Background())
			ctx, root := provider.Tracer("test").Start(t.Context(), "discover")
			defer root.End()
			tools := make([]Tool, tc.total)
			for i := range tools {
				tools[i] = Tool{ID: fmt.Sprintf("s.read_resource_%d", i), ServerID: "s", Description: "Read a resource"}
			}
			const target = "s.getRuntimeErrors"
			tools[len(tools)-1] = Tool{ID: target, ServerID: "s", Name: "getRuntimeErrors"}
			client := stubClient{
				decisions: func(_ context.Context, input string, instructions []string) (Answers, error) {
					var payload struct{ Candidates []Capability }
					if err := json.Unmarshal([]byte(input), &payload); err != nil {
						t.Fatal(err)
					}
					if len(payload.Candidates) != tc.sent || len(instructions) != tc.sent {
						t.Fatalf("candidates=%d questions=%d want %d", len(payload.Candidates), len(instructions), tc.sent)
					}
					index := slices.IndexFunc(payload.Candidates, func(c Capability) bool { return c.ID == target })
					if index < 0 {
						t.Fatalf("Decisions did not receive %s", target)
					}
					relevance := make([]float64, tc.sent)
					relevance[index] = 1
					return Answers{Status: "selected", Relevance: relevance}, nil
				},
				choose: func(context.Context, string, string, []Choice) (ChoiceAnswer, Usage, error) {
					return ChoiceAnswer{Choice: target, Probabilities: map[string]float64{target: 1}}, Usage{}, nil
				},
			}
			result, err := Discover(ctx, client, Request{Intent: tc.intent}, nil, tools, 1, tc.opts)
			if err != nil || result.Eligible != tc.total || result.Status != "selected" || len(result.Tools) != 1 || result.Tools[0].ID != target {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			var spans int
			for _, span := range recorder.Ended() {
				if span.Name() != "routing.bm25" {
					continue
				}
				spans++
				for _, want := range []attribute.KeyValue{
					attribute.Int("gateway.candidates", tc.total), attribute.Int("gateway.selected", tc.sent),
					attribute.Int("gateway.bm25_top_k", tc.k), attribute.Bool("gateway.bm25_fallback", tc.fallback),
				} {
					if !slices.Contains(span.Attributes(), want) {
						t.Errorf("missing %v in %v", want, span.Attributes())
					}
				}
			}
			if (tc.trace && spans != 1) || (!tc.trace && spans != 0) {
				t.Errorf("got %d BM25 spans, trace=%v", spans, tc.trace)
			}
		})
	}
}

func TestDiscoverBM25SchemaMatchStaysOutOfModelPrompts(t *testing.T) {
	const property = "correlationTokenPrivate"
	tools := []Tool{
		{ID: "s.one"},
		{ID: "s.two", InputSchema: map[string]any{"properties": map[string]any{property: map[string]any{}}}},
	}
	checkInput := func(input string) {
		t.Helper()
		if strings.Contains(input, property) || strings.Contains(input, `"params"`) || strings.Contains(input, `"input_schema"`) {
			t.Fatalf("schema leaked into model input: %s", input)
		}
		var payload struct{ Candidates []Capability }
		if err := json.Unmarshal([]byte(input), &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.Candidates) != 1 || payload.Candidates[0].ID != "s.two" {
			t.Fatalf("schema-only match missing: %s", input)
		}
	}
	var decisions, choices int
	client := stubClient{
		decisions: func(_ context.Context, input string, _ []string) (Answers, error) {
			decisions++
			checkInput(input)
			return Answers{Status: "selected", Relevance: []float64{1}}, nil
		},
		choose: func(_ context.Context, input, _ string, _ []Choice) (ChoiceAnswer, Usage, error) {
			choices++
			checkInput(input)
			return ChoiceAnswer{Choice: "s.two"}, Usage{}, nil
		},
	}
	result, err := Discover(t.Context(), client, Request{Intent: "correlation"}, nil, tools, 1, Options{BM25: true, BM25Threshold: 1, Refine: true})
	if err != nil || result.Status != "selected" || decisions != 1 || choices != 1 {
		t.Fatalf("result=%+v decisions=%d choices=%d err=%v", result, decisions, choices, err)
	}
}

func TestLocalDiscovery(t *testing.T) {
	tools := []Tool{{ID: "svc.delete"}, {ID: "svc.list_labels"}, {ID: "svc.create_issue"}}
	for _, tc := range []struct {
		intent string
		limit  int
		want   []string
	}{
		{"create_issue", 3, []string{"svc.create_issue", "svc.delete", "svc.list_labels"}},
		{"unrelated", 3, []string{"svc.delete", "svc.list_labels", "svc.create_issue"}},
		{"labels issue", 2, []string{"svc.create_issue", "svc.list_labels"}},
		{"unrelated", 2, nil},
	} {
		result, err := Discover(t.Context(), nil, Request{Intent: tc.intent}, nil, tools, tc.limit, Options{Local: true})
		if err != nil || result.Decided || result.Usage != (Usage{}) {
			t.Fatalf("local discovery: %+v, %v", result, err)
		}
		var ids []string
		for _, tool := range result.Tools {
			ids = append(ids, tool.ID)
		}
		if !slices.Equal(ids, tc.want) || (len(ids) > 0 && result.Status != "selected") || (len(ids) == 0 && (result.Status != "no_match" || !strings.Contains(result.Summary, "services"))) {
			t.Errorf("%s limit %d: %+v", tc.intent, tc.limit, result)
		}
	}
}
