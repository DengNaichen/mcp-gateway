package desktop

import (
	"encoding/json"
	"path/filepath"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func eventRepositoryScope(raw json.RawMessage) *apitypes.EventScope {
	var detail struct {
		Scope *struct {
			apitypes.EventScope
			CWD string `json:"cwd"`
		} `json:"scope"`
	}
	if json.Unmarshal(raw, &detail) != nil || detail.Scope == nil {
		return nil
	}
	scope := detail.Scope.EventScope
	scope.Root = strings.TrimSpace(scope.Root)
	if scope.Root == "" {
		scope.Root = strings.TrimSpace(detail.Scope.CWD)
	}
	scope.GitCommonDir = strings.TrimSpace(scope.GitCommonDir)
	scope.RemoteHint = strings.TrimSpace(scope.RemoteHint)
	return &scope
}

func repositoryFromScope(observed []apitypes.ObservedRepo, sc apitypes.EventScope) apitypes.SaveRepositoryRequest {
	name := strings.TrimSpace(sc.RepoName)
	if name == "" && sc.Root != "" {
		name = filepath.Base(sc.Root)
	}
	in := apitypes.SaveRepositoryRequest{Name: name}
	for _, obs := range observed {
		if (sc.Root != "" && obs.Root == sc.Root) || (sc.GitCommonDir != "" && obs.GitCommonDir == sc.GitCommonDir) {
			if obs.GitCommonDir != "" {
				in.GitCommonDirs = []string{obs.GitCommonDir}
			}
			if obs.RemoteHint != "" {
				in.RemoteHint = obs.RemoteHint
			}
			break
		}
	}
	if len(in.GitCommonDirs) == 0 && sc.GitCommonDir != "" {
		in.GitCommonDirs = []string{sc.GitCommonDir}
	}
	if in.RemoteHint == "" && sc.RemoteHint != "" {
		in.RemoteHint = sc.RemoteHint
	}
	if len(in.GitCommonDirs) == 0 && sc.Root != "" {
		in.Path = sc.Root
	}
	return in
}
