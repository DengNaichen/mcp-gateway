package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"gatewaylab/internal/access"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/workspace"
)

func TestReferenceRESTAndMCP(t *testing.T) {
	t.Setenv("GATEWAY_EXECUTION_MODE", "docker")
	t.Setenv("OWNER_TOKEN", adminTestToken)
	t.Setenv("READER_TOKEN", readerTestToken)
	t.Setenv("OTHER_TOKEN", writerTestToken)
	data := t.TempDir()
	authFile := filepath.Join(data, "auth.json")
	principal := access.Principal{ID: "owner", Groups: []string{"developer"}, Servers: []string{"*"}, Admin: true, References: []string{"admin-bound"}}
	reader := access.Principal{ID: "reader", Groups: []string{"developer"}, Servers: []string{"*"}, References: []string{"*"}}
	other := access.Principal{ID: "other", Groups: []string{"developer"}, Servers: []string{"*"}}
	if err := writeJSON(authFile, map[string]any{"principals": []access.PrincipalConfig{
		{Principal: principal, TokenEnv: "OWNER_TOKEN"}, {Principal: reader, TokenEnv: "READER_TOKEN"}, {Principal: other, TokenEnv: "OTHER_TOKEN"},
	}}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GATEWAY_AUTH_FILE", authFile)
	g, svcs, err := gateway.New(data, "http://localhost")
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	h := Handler(g, svcs)
	call := func(token, method, route, body, signedDir string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://localhost"+route, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if signedDir != "" {
			argsHash, _, _, err := workspace.CanonicalArgsHashJSON([]byte(body), workspace.CurrentContextField())
			if err != nil {
				t.Fatal(err)
			}
			signed, err := workspace.SignToken(scopeKey(t, data), workspace.Claims{
				Agent: "gatewayctl", Cwd: signedDir, Op: "read_reference", ArgsHash: argsHash,
			})
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("X-Gateway-Scope", signed)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	const read = "/api/references/read"
	bound := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "bound"), "", false)
	unbound := initGitRepoForScopeTest(t, filepath.Join(t.TempDir(), "unbound"), "", false)
	info, err := workspace.Identify(t.Context(), bound)
	if err != nil {
		t.Fatal(err)
	}
	repo := decodeM1Response[apitypes.Repository](t, call(adminTestToken, "PUT", "/api/scopes/repositories",
		`{"name":"bound","git_common_dirs":["`+info.CommonDir+`"]}`, ""), 200)
	for _, pack := range []reference.Pack{
		{ID: "p", Name: "Pack", Description: "Workspace guidance", Enabled: true, Repos: []string{repo.ID, repo.ID}},
		{ID: "admin-bound", Name: "Admin-bound", Enabled: true, Repos: []string{repo.ID}},
		{ID: "disabled", Name: "Disabled", Enabled: false, Repos: []string{"*"}},
		{ID: "global", Name: "Global", Enabled: true, Repos: []string{"*"}},
	} {
		saved, err := g.SaveReferencePack(pack)
		if err != nil || !slices.Equal(saved.Repos, pack.Repos[:1]) {
			t.Fatalf("save %s: %+v %v", pack.ID, saved, err)
		}
	}
	for _, size := range []int{1024, 1025} {
		in := apitypes.SaveReferencePackRequest{ID: "description-limit", Name: "Limit", Description: strings.Repeat("界", size), Repos: []string{"*"}}
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		want := http.StatusOK
		if size > 1024 {
			want = http.StatusBadRequest
		}
		if rec := call(adminTestToken, "PUT", "/api/references", string(raw), ""); rec.Code != want {
			t.Fatalf("description size %d: %d %s", size, rec.Code, rec.Body)
		}
	}
	testBody := "# Body\n[related](other.md)\nthird\n"
	nfd, nfc := "topic/cafe\u0301.md", "topic/café.md"
	imported, err := g.ImportReferencePack("p", []reference.DocInput{
		{Path: "README.md", Content: "# README\n"}, {Path: "index.md", Content: "# Index\n"}, {Path: nfd, Content: testBody},
	})
	if err != nil || imported.Pack.DocCount != 3 {
		t.Fatalf("imported=%+v err=%v", imported, err)
	}
	repeated, err := g.ImportReferencePack("p", []reference.DocInput{
		{Path: nfc, Content: testBody}, {Path: "index.md", Content: "# Index\n"}, {Path: "README.md", Content: "# README\n"},
	})
	if err != nil || !repeated.Unchanged || repeated.Pack.Revision != imported.Pack.Revision {
		t.Fatalf("canonical import not idempotent: %+v %v", repeated, err)
	}
	for _, body := range []string{
		`{"files":[]}`,
		`{"files":[],"metadata":{"id":"p","name":"Wider","enabled":true,"repos":["*"]}}`,
	} {
		rec := call(adminTestToken, "POST", "/api/references/p/import", body, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "at least one Markdown file") {
			t.Fatalf("empty import = %d %s", rec.Code, rec.Body)
		}
	}
	managed := decodeM1Response[[]apitypes.ReferencePack](t, call(adminTestToken, "GET", "/api/references", "", ""), 200)
	original := imported.Pack
	idx := slices.IndexFunc(managed, func(pack apitypes.ReferencePack) bool { return pack.ID == original.ID })
	if idx < 0 || managed[idx].Revision != original.Revision || managed[idx].DocCount != 3 ||
		managed[idx].Name != original.Name || !slices.Equal(managed[idx].Repos, original.Repos) {
		t.Fatalf("empty import changed the pack: %+v", managed)
	}

	linkedDocs := []reference.DocInput{
		{Path: "guides/getting started.md", Content: "# Getting started\n"},
		{Path: nfc, Content: "# Café\n"},
		{Path: "topic/doc.md", Content: "# Install\n"},
		{Path: "topic/100% #done.md", Content: "# Status\n"},
		{Path: "topic/literal%20name.md", Content: "# Literal percent sequence\n"},
	}
	if _, err := g.ImportReferencePack("global", linkedDocs); err != nil {
		t.Fatal(err)
	}
	const generic404 = "{\"error\":\"Reference not found\",\"code\":\"reference_not_found\"}\n"
	for _, enforce := range []bool{false, true} {
		if err := svcs.Scope.SetScopeMode(enforce); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ token, body, dir string }{
			{readerTestToken, `{"pack":"missing"}`, bound},
			{readerTestToken, `{"pack":"disabled"}`, bound},
			{writerTestToken, `{"pack":"p"}`, bound},
			{adminTestToken, `{"pack":"p"}`, bound},
			{readerTestToken, `{"pack":"p"}`, unbound},
			{readerTestToken, `{"pack":"p","path":"missing.md"}`, bound},
			{readerTestToken, `{"pack":"p","path":"../secret.md"}`, bound},
			{readerTestToken, `{"pack":"p","path":"/%2e%2e/x.md"}`, bound},
			{readerTestToken, `{"pack":"p","path":"%2e%2e%2fx.md"}`, bound},
			{readerTestToken, `{"pack":"p","path":"topic%5Cdoc.md"}`, bound},
		} {
			rec := call(tc.token, "POST", read, tc.body, tc.dir)
			if rec.Code != 404 || rec.Body.String() != generic404 {
				t.Fatalf("enforce=%t body=%s => %d %s", enforce, tc.body, rec.Code, rec.Body)
			}
		}
		list := call(readerTestToken, "POST", read, `{}`, bound)
		if list.Code != http.StatusOK {
			t.Fatalf("REST list = %d %s", list.Code, list.Body)
		}
		assertReferencePackSummaries(t, list.Body.Bytes(), imported.Pack.Revision)
		entry := decodeM1Response[apitypes.ReadReferenceResult](t, call(readerTestToken, "POST", read, `{"pack":"p"}`, bound), 200)
		if entry.Path != "index.md" || entry.Markdown != "# Index\n" {
			t.Fatalf("entry = %+v", entry)
		}
		for _, rel := range []string{nfd, nfc} {
			page := decodeM1Response[apitypes.ReadReferenceResult](t, call(readerTestToken, "POST", read, `{"pack":"p","path":"`+rel+`","offset":2,"limit":1}`, bound), 200)
			if page.Path != nfc || page.Markdown != "[related](other.md)\n" || page.NextOffset != 3 || page.Revision != imported.Pack.Revision {
				t.Fatalf("page = %+v", page)
			}
		}
		unsigned := call(readerTestToken, "POST", read, `{"pack":"p"}`, "")
		if enforce {
			if unsigned.Code != 403 || !strings.Contains(unsigned.Body.String(), "scope_required") {
				t.Fatalf("enforced unsigned read = %d %s", unsigned.Code, unsigned.Body)
			}
		} else if unsigned.Code != 404 || unsigned.Body.String() != generic404 {
			t.Fatalf("compat unsigned read = %d %s", unsigned.Code, unsigned.Body)
		}
	}
	for _, tc := range []struct{ path, canonical string }{
		{"./topic/doc.md", "topic/doc.md"},
		{"topic/doc.md#install", "topic/doc.md"},
		{"guides/getting%20started.md", "guides/getting started.md"},
	} {
		raw, err := json.Marshal(apitypes.ReadReferenceRequest{Pack: "global", Path: tc.path})
		if err != nil {
			t.Fatal(err)
		}
		page := decodeM1Response[apitypes.ReadReferenceResult](t, call(readerTestToken, "POST", read, string(raw), bound), 200)
		if page.Path != tc.canonical {
			t.Errorf("read path %q = %q, want %q", tc.path, page.Path, tc.canonical)
		}
	}
	// Preserve the reference adapter's explicit-simulation boundary for administrators.
	if err := svcs.Scope.SetScopeMode(false); err != nil {
		t.Fatal(err)
	}
	if rec := call(adminTestToken, "POST", read, `{"pack":"admin-bound"}`, ""); rec.Code != 404 || rec.Body.String() != generic404 {
		t.Fatalf("unsigned admin bypassed repository scope: %d %s", rec.Code, rec.Body)
	}
	if rec := call(adminTestToken, "POST", read, `{"pack":"admin-bound","sim_scope":{}}`, ""); rec.Code != 200 {
		t.Fatalf("explicit admin bypass = %d %s", rec.Code, rec.Body)
	}
	if err := svcs.Scope.SetScopeMode(true); err != nil {
		t.Fatal(err)
	}
	if rec := call(readerTestToken, "POST", read+"?agent=foreign-identity", `{"pack":"p"}`, bound); rec.Code != 403 {
		t.Fatalf("signed read with unknown agent = %d %s", rec.Code, rec.Body)
	}
	if rec := call(readerTestToken, "POST", read+"?agent=foreign-identity", `{"pack":"p"`, ""); rec.Code != 400 {
		t.Fatalf("malformed read with unknown agent = %d %s", rec.Code, rec.Body)
	}
	if rec := call(readerTestToken, "GET", "/api/references", "", ""); rec.Code != 403 {
		t.Fatalf("reader reached control plane: %d %s", rec.Code, rec.Body)
	}
	if rec := call(readerTestToken, "POST", read, `{"pack":"p","sim_scope":{}}`, ""); rec.Code != 403 || !strings.Contains(rec.Body.String(), "scope_invalid") {
		t.Fatalf("non-admin simulation = %d %s", rec.Code, rec.Body)
	}
	if rec := call(adminTestToken, "POST", read, `{"pack":"p","sim_scope":{}}`, ""); rec.Code != 404 || rec.Body.String() != generic404 {
		t.Fatalf("admin simulation bypassed identity: %d %s", rec.Code, rec.Body)
	}

	host := httptest.NewServer(h)
	defer host.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "ref-test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint:   host.URL + "/mcp?agent=codex",
		HTTPClient: &http.Client{Transport: headerTransport{headers: map[string]string{"Authorization": "Bearer " + readerTestToken}, base: http.DefaultTransport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	readMCP := func(args map[string]any) (string, []byte) {
		t.Helper()
		signed := signMCPArgs(t, data, "codex", bound, false, "read_reference", args)
		result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_reference", Arguments: signed})
		if err != nil || result.IsError || len(result.Content) != 1 {
			t.Fatalf("MCP read %v = %+v %v", args, result, err)
		}
		body, ok := result.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("MCP result content = %T", result.Content[0])
		}
		structured, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		return body.Text, structured
	}
	body, structured := readMCP(map[string]any{"pack": "p", "path": nfd, "limit": 2})
	if !strings.HasSuffix(body, "# Body\n[related](other.md)\n") || !strings.Contains(body, "lines 1-2/3 · next_offset=3 -->") {
		t.Fatalf("MCP text = %q", body)
	}
	if !strings.Contains(string(structured), `"next_offset":3`) || strings.Contains(string(structured), "markdown") {
		t.Fatalf("MCP structured = %s", structured)
	}
	if err := toolCallErr(session.CallTool(t.Context(), &mcp.CallToolParams{Name: "read_reference", Arguments: map[string]any{"pack": "p"}})); err == nil || !strings.Contains(err.Error(), "scope_required") {
		t.Fatalf("unsigned MCP read: %v", err)
	}
	listText, structuredList := readMCP(map[string]any{})
	assertReferencePackSummaries(t, structuredList, imported.Pack.Revision)
	if !strings.Contains(listText, "- **p** — Pack: Workspace guidance (3 documents)") {
		t.Fatalf("MCP list lacks pack description: %q", listText)
	}
	index, _ := readMCP(map[string]any{"pack": "global"})
	links := regexp.MustCompile(`\(<([^>]+)>\)`).FindAllStringSubmatch(index, -1)
	if len(links) != len(linkedDocs) {
		t.Fatalf("generated index link count: %q", index)
	}
	wantLinked := map[string]string{}
	for _, doc := range linkedDocs {
		wantLinked[doc.Path] = doc.Content
	}
	for _, link := range links {
		body, fields := readMCP(map[string]any{"pack": "global", "path": link[1]})
		var page apitypes.ReadReferenceResult
		if err := json.Unmarshal(fields, &page); err != nil {
			t.Fatal(err)
		}
		want, ok := wantLinked[page.Path]
		if !ok || !strings.HasSuffix(body, "\n\n"+want) {
			t.Fatalf("following %q read path %q and body %q", link[1], page.Path, body)
		}
		delete(wantLinked, page.Path)
	}

	const audits = "/api/events/query?protocol=reference&limit=100"
	adminEvents := decodeM1Response[apitypes.EventPage](t, call(adminTestToken, "GET", audits, "", ""), 200)
	reasons := map[string]bool{}
	for _, event := range adminEvents.Items {
		reasons[event.RuleID] = true
		if event.Kind != "reference" || event.Protocol != "reference" || event.Action != "read" ||
			strings.Contains(string(event.Detail), "# Body") || strings.Contains(string(event.Detail), "markdown") || strings.Contains(string(event.Detail), "foreign-identity") {
			t.Fatalf("invalid reference audit: %+v", event)
		}
	}
	for _, reason := range []string{"scope:*", "scope:" + repo.ID, "identity", "pack_disabled", "not_found", "invalid_request"} {
		if !reasons[reason] {
			t.Errorf("missing audit reason %q", reason)
		}
	}
	readerEvents := decodeM1Response[apitypes.EventPage](t, call(readerTestToken, "GET", audits, "", ""), 200)
	for _, event := range readerEvents.Items {
		if event.Actor != "reader" || (event.Decision == "deny" && event.RuleID != "") {
			t.Fatalf("reader received privileged audit evidence: %+v", event)
		}
	}
}

func assertReferencePackSummaries(t *testing.T, data []byte, revision string) {
	t.Helper()
	var out struct {
		Packs []map[string]json.RawMessage `json:"packs"`
	}
	if err := json.Unmarshal(data, &out); err != nil || len(out.Packs) == 0 {
		t.Fatalf("missing pack summaries: %s (%v)", data, err)
	}
	sawPack := false
	for _, pack := range out.Packs {
		for key := range pack {
			switch key {
			case "id", "name", "description", "doc_count", "revision":
			default:
				t.Errorf("data plane exposed %q in %s", key, data)
			}
		}
		if string(pack["id"]) == `"p"` {
			sawPack = true
			if string(pack["description"]) != `"Workspace guidance"` || string(pack["doc_count"]) != "3" || string(pack["revision"]) != `"`+revision+`"` {
				t.Errorf("incomplete pack summary: %s", data)
			}
		}
	}
	if !sawPack {
		t.Fatalf("pack p missing from %s", data)
	}
}
