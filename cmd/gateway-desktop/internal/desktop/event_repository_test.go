package desktop

import (
	"encoding/json"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestRepositoryBindingFromRecordedScope(t *testing.T) {
	scope := eventRepositoryScope(json.RawMessage(`{"scope":{"cwd":" /work/project ","remote_hint":"local"}}`))
	if scope == nil {
		t.Fatal("missing scope")
	}
	req := repositoryFromScope(nil, *scope)
	if req.Name != "project" || req.Path != "/work/project" || req.RemoteHint != "local" {
		t.Fatalf("recorded scope: %+v", req)
	}
	observed := []apitypes.ObservedRepo{{Root: "/work/project", GitCommonDir: "/work/main/.git", RemoteHint: "upstream"}}
	req = repositoryFromScope(observed, *scope)
	if req.Path != "" || len(req.GitCommonDirs) != 1 || req.GitCommonDirs[0] != "/work/main/.git" || req.RemoteHint != "upstream" {
		t.Fatalf("observed worktree: %+v", req)
	}
}
