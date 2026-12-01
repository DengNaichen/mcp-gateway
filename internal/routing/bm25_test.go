package routing

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestTokenize(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"gitlab.get_job_trace/getRuntimeErrors:HTTPServer,PascalCase!kebab-case", "gitlab get job trace get runtime error getruntimeerror http server httpserver pascal case pascalcase kebab case"},
		{"GitHub PostgreSQL GraphQL OpenAPI macOS", "git hub github postgre sql postgresql graph ql graphql open api openapi mac os macos"},
		{"OAuth2 oauth2 V2 s3/v2API", "oauth2 oauth2 v2 s3 v2 api v2api"},
		{"issues repositories deployments logs searches batches wishes classes boxes buzzes", "issue repository deployment log search batch wish class box buzz"},
		{"meeting meetings setting settings alias aliases cache caches cookie cookies size sizes status statuses release releases schema schemas", "meeting meeting setting setting alias alias cache cache cookie cookie size size status status release release schema schema"},
		{"string thing bring ping red feed glass status analysis", "string thing bring ping red feed glass status analysis"},
		{"a an and are as at be by for from in is it of on or that the this to with into about your my our can please want need", ""},
		{"get list create delete update search log run read write set add remove find show check fetch send post put patch call exec start stop open close query describe inspect deploy build test sync cancel approve deny", "get list create delete update search log run read write set add remove find show check fetch send post put patch call exec start stop open close query describe inspect deploy build test sync cancel approve deny"},
		{"查日志HTTP エラー 오류 する", "查 查日 日 日志 志 http エ エラ ラ ラー ー 오 오류 류 す する る"},
	} {
		if got := strings.Join(tokenize(tc.input), " "); got != tc.want {
			t.Errorf("tokenize(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func recallIDs(req Request, tools []Tool, limit int) []string {
	var ids []string
	for _, t := range RecallBM25(req, tools, limit) {
		ids = append(ids, t.ID)
	}
	return ids
}

func TestBM25Fields(t *testing.T) {
	schema := map[string]any{"properties": map[string]any{"trace": map[string]any{}}}
	tools := []Tool{
		{ID: "schema", InputSchema: schema}, {ID: "desc", Description: "trace"},
		{ID: "server", ServerID: "trace"}, {ID: "tags", Tags: []string{"trace"}},
		{ID: "byname", Name: "view_trace"}, {ID: "id.trace"}, {ID: "unrelated"},
	}
	want := []string{"byname", "id.trace", "tags", "server", "desc", "schema"}
	// Hold length constant to isolate the field weights.
	for i := range tools {
		if tools[i].Description == "" {
			tools[i].Description = "inspect"
		}
	}
	req := Request{Intent: "trace"}
	if got := recallIDs(req, tools, 10); !slices.Equal(got, want) {
		t.Fatalf("field order %v, want %v", got, want)
	}
	slices.Reverse(tools)
	if got := recallIDs(req, tools, 3); !slices.Equal(got, want[:3]) {
		t.Fatalf("top 3 after reversal = %v", got)
	}
}

func TestBM25ExactAndLocalNames(t *testing.T) {
	tools := []Tool{
		{ID: "exact", Name: "get_logs"},
		{ID: "namespaced", Name: "mcp__app__get_logs", Tags: []string{"get logs"}},
		{ID: "also", Name: "get_logs_archive", Tags: []string{"get logs"}},
		{ID: "unrelated", Name: "list_users"},
	}
	for _, tc := range []struct{ intent, first string }{
		{"GET_LOGS", "exact"}, {"also", "also"}, {"please get logs", "namespaced"},
	} {
		if got := recallIDs(Request{Intent: tc.intent}, tools, 1); !slices.Equal(got, []string{tc.first}) {
			t.Errorf("top for %q = %v, want %s", tc.intent, got, tc.first)
		}
	}
}

func TestBM25PascalCaseProductNames(t *testing.T) {
	tools := []Tool{
		{ID: "github.list_issues", ServerID: "github", Name: "list_issues", Description: "List issues"},
		{ID: "linear.list_issues", ServerID: "linear", Name: "list_issues", Description: "List issues"},
		{ID: "postgres.query", ServerID: "postgresql", Name: "query", Description: "Run SQL query"},
	}
	if got := recallIDs(Request{Intent: "GitHub issues"}, tools, 1); !slices.Equal(got, []string{"github.list_issues"}) {
		t.Fatalf("GitHub query = %v, want [github.list_issues]", got)
	}
	if got := recallIDs(Request{Intent: "PostgreSQL query"}, tools, 1); !slices.Equal(got, []string{"postgres.query"}) {
		t.Fatalf("PostgreSQL query = %v, want [postgres.query]", got)
	}
}

func TestBM25DescriptionAndContext(t *testing.T) {
	tools := []Tool{
		{ID: "long", Description: "repositories " + strings.Repeat("filler ", 60)},
		{ID: "short", Description: "repository"},
		{ID: "chinese", Description: "查询运行日志"},
		{ID: "mixed", Description: "部署 runtime 错误"},
		{ID: "background", Description: "projects teams branches jobs status"},
	}
	for _, tc := range []struct{ intent, context, first string }{
		{"repository", "projects teams branches jobs status", "short"},
		{"查看日志", "", "chinese"},
		{"部署", "runtime", "mixed"},
		{"部署 runtime", "", "mixed"},
		// Context-only matches must not suppress fallback when the intent itself has no lexical hit.
		{"absent", "runtime", ""},
		{"删除用户账号", "projects teams branches jobs status", ""},
		{"absent", strings.Repeat("界", 512) + "runtime", ""},
	} {
		got := recallIDs(Request{Intent: tc.intent, Context: tc.context}, tools, 1)
		if tc.first == "" && len(got) == 0 {
			continue
		}
		if !slices.Equal(got, []string{tc.first}) {
			t.Errorf("top for %q, %q = %v, want %q", tc.intent, tc.context, got, tc.first)
		}
	}
	if got := RecallBM25(Request{Intent: "repository"}, tools, 0); len(got) != 0 {
		t.Fatalf("zero limit returned %d tools", len(got))
	}
}

func TestBM25UniformAndTieFallback(t *testing.T) {
	// Single-service pool where mixed Chinese + service name ("Vercel") only matches
	// the uniform ServerID/ID across all 151 tools: must return nil to trigger fallback.
	vercelTools := make([]Tool, 151)
	for i := range vercelTools {
		vercelTools[i] = Tool{
			ID:          fmt.Sprintf("vercel.add_item_%03d", i),
			ServerID:    "vercel",
			Name:        fmt.Sprintf("add_item_%03d", i),
			Description: "Manage a Vercel resource",
		}
	}
	vercelTools[150] = Tool{
		ID:          "vercel.list_projects",
		ServerID:    "vercel",
		Name:        "list_projects",
		Description: "List all Vercel projects for the team",
	}
	if got := RecallBM25(Request{Intent: "列出我所有的 Vercel 项目"}, vercelTools, 30); len(got) != 0 {
		t.Fatalf("single-service mixed CJK+service query returned %d hits instead of fallback nil", len(got))
	}
	if got := RecallBM25(Request{Intent: "列出我所有的 Vercel 项目", Context: "team is acme, project my-app"}, vercelTools, 30); len(got) != 0 {
		t.Fatalf("CJK intent with English context returned %d hits instead of fallback nil", len(got))
	}
	// Multi-service pool where all 151 Vercel tools tie at the top score:
	// cutting at 30 would arbitrarily truncate alphabetically, so must return nil.
	multiTools := append(slices.Clone(vercelTools), Tool{ID: "github.list_repos", ServerID: "github", Name: "list_repos", Description: "List GitHub repositories"})
	if got := RecallBM25(Request{Intent: "列出我所有的 Vercel 项目"}, multiTools, 30); len(got) != 0 {
		t.Fatalf("multi-service tied service-name query returned %d hits instead of fallback nil", len(got))
	}
	// English keyword query still discriminates and puts list_projects first.
	if got := recallIDs(Request{Intent: "list vercel projects"}, vercelTools, 30); len(got) == 0 || got[0] != "vercel.list_projects" {
		t.Fatalf("English query top = %v, want vercel.list_projects first", got[:min(3, len(got))])
	}
}

func TestSchemaPropertyNames(t *testing.T) {
	ref := func(path string) map[string]any { return map[string]any{"$ref": path} }
	schema := map[string]any{
		"$ref": "#/definitions/Root",
		"definitions": map[string]any{"Root": map[string]any{
			"$ref":       "#/definitions/Root",
			"properties": map[string]any{"node": ref("#/$defs/a~1b~0c"), "other": ref("#/definitions/missing")},
		}},
		"$defs": map[string]any{"a/b~c": map[string]any{
			"$ref":       "#/definitions/Root",
			"properties": map[string]any{"leaf": map[string]any{"properties": map[string]any{"tooDeep": nil}}},
		}},
	}
	if got := schemaPropertyNames(schema); !slices.Equal(got, []string{"node", "other", "leaf"}) {
		t.Fatalf("names = %v", got)
	}
	properties := map[string]any{}
	for i := range 90 {
		properties[fmt.Sprintf("param%02d", i)] = true
	}
	got := schemaPropertyNames(map[string]any{"properties": properties})
	if len(got) != 64 || got[0] != "param00" || got[63] != "param63" {
		t.Fatalf("capped names = %v", got)
	}
}
